// Package database opens and migrates the Smart CP datastore.
package database

import (
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/smartcp/smartcp/internal/config"
)

// DB wraps the GORM handle with the driver name so callers can branch on
// dialect specific behaviour where it is unavoidable.
type DB struct {
	*gorm.DB
	Driver string
}

// Open connects to the configured database and verifies the connection.
func Open(cfg config.Database, log *slog.Logger) (*DB, error) {
	gcfg := &gorm.Config{
		Logger:                                   newGormLogger(cfg.LogSQL),
		DisableForeignKeyConstraintWhenMigrating: true,
		NowFunc:                                  func() time.Time { return time.Now().UTC() },
		PrepareStmt:                              true,
		// Driver errors are normalised to gorm's own sentinels so a duplicate
		// key can be reported to the operator instead of a generic 500.
		TranslateError: true,
	}

	var dialector gorm.Dialector
	switch cfg.Driver {
	case "postgres":
		dialector = postgres.Open(cfg.DSN())
	case "mysql":
		dialector = mysql.Open(cfg.DSN())
	case "sqlite":
		dialector = sqlite.Open(cfg.DSN() + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	default:
		return nil, fmt.Errorf("database: unsupported driver %q", cfg.Driver)
	}

	gdb, err := gorm.Open(dialector, gcfg)
	if err != nil {
		return nil, fmt.Errorf("database: open: %w", err)
	}

	sqlDB, err := gdb.DB()
	if err != nil {
		return nil, fmt.Errorf("database: handle: %w", err)
	}
	tunedPool(sqlDB, cfg)
	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("database: ping: %w", err)
	}

	log.Info("database connected", slog.String("driver", cfg.Driver), slog.String("name", cfg.Name))
	return &DB{DB: gdb, Driver: cfg.Driver}, nil
}

func tunedPool(sqlDB *sql.DB, cfg config.Database) {
	if cfg.Driver == "sqlite" {
		// A single writer avoids "database is locked" under concurrent writes.
		sqlDB.SetMaxOpenConns(1)
		sqlDB.SetMaxIdleConns(1)
		return
	}
	sqlDB.SetMaxOpenConns(cfg.MaxOpen)
	sqlDB.SetMaxIdleConns(cfg.MaxIdle)
	sqlDB.SetConnMaxLifetime(time.Hour)
	sqlDB.SetConnMaxIdleTime(10 * time.Minute)
}

func newGormLogger(verbose bool) gormlogger.Interface {
	level := gormlogger.Warn
	if verbose {
		level = gormlogger.Info
	}
	return gormlogger.New(
		newStdLogger(),
		gormlogger.Config{
			SlowThreshold:             400 * time.Millisecond,
			LogLevel:                  level,
			IgnoreRecordNotFoundError: true,
			Colorful:                  false,
		},
	)
}

// Close releases the underlying connection pool.
func (d *DB) Close() error {
	sqlDB, err := d.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// Health runs a cheap round trip to verify the datastore is reachable.
func (d *DB) Health() error {
	sqlDB, err := d.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Ping()
}

// stdLogger adapts the standard library logger interface GORM expects.
type stdLogger struct{}

func newStdLogger() stdLogger { return stdLogger{} }

func (stdLogger) Printf(format string, args ...any) {
	fmt.Fprintf(os.Stdout, format+"\n", args...)
}
