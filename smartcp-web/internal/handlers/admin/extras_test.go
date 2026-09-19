package admin

import (
	"strings"
	"testing"

	"github.com/smartcp/smartcp/internal/config"
)

// The database password must never appear in argv: every local user can read
// the process list, and the backup runs with the panel's own credentials.
func TestDumpCommandKeepsPasswordOutOfArgv(t *testing.T) {
	for _, driver := range []string{"mysql", "postgres"} {
		tool, args := dumpCommand(config.Database{
			Driver: driver, Host: "db", User: "scp", Password: "s3cret-pass", Name: "smartcp",
		})
		if tool == "" {
			t.Fatalf("%s: no tool", driver)
		}
		if strings.Contains(strings.Join(args, " "), "s3cret-pass") {
			t.Errorf("%s: password leaked into argv: %v", driver, args)
		}
	}
}
