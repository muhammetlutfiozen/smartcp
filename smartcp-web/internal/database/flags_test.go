package database

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// widget stands in for the many models whose user-facing flags default to true
// in the schema.
type widget struct {
	ID        uint
	Name      string
	Published bool `gorm:"default:true"`
	Taxed     bool `gorm:"default:true"`
	Featured  bool // no default: an ordinary flag
}

func newDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "flags.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("veritabanı açılamadı: %v", err)
	}
	if err := db.AutoMigrate(&widget{}); err != nil {
		t.Fatalf("şema oluşturulamadı: %v", err)
	}
	return db
}

// This is the bug the helper exists for: a plain Create silently ignores the
// cleared flags.
func TestPlainCreateLosesClearedFlags(t *testing.T) {
	db := newDB(t)
	row := widget{Name: "düz", Published: false, Taxed: false}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("kayıt oluşturulamadı: %v", err)
	}
	var stored widget
	db.First(&stored, row.ID)
	if !stored.Published {
		t.Skip("GORM artık varsayılanı bastırmıyor; yardımcı gereksiz olabilir")
	}
}

func TestCreateWithFlagsKeepsClearedFlags(t *testing.T) {
	db := newDB(t)
	row := widget{Name: "yardımcı", Published: false, Taxed: false, Featured: false}
	if err := CreateWithFlags(db, &row); err != nil {
		t.Fatalf("kayıt oluşturulamadı: %v", err)
	}

	var stored widget
	db.First(&stored, row.ID)
	if stored.Published || stored.Taxed {
		t.Fatalf("kapatılan bayraklar açık yazılmış: %+v", stored)
	}
	// The struct the caller holds must match the row it echoes back.
	if row.Published || row.Taxed {
		t.Fatalf("bellekteki kayıt satırla uyuşmuyor: %+v", row)
	}
}

func TestCreateWithFlagsLeavesSetFlagsAlone(t *testing.T) {
	db := newDB(t)
	row := widget{Name: "açık", Published: true, Taxed: true, Featured: true}
	if err := CreateWithFlags(db, &row); err != nil {
		t.Fatalf("kayıt oluşturulamadı: %v", err)
	}
	var stored widget
	db.First(&stored, row.ID)
	if !stored.Published || !stored.Taxed || !stored.Featured {
		t.Fatalf("açık bayraklar korunmadı: %+v", stored)
	}
}
