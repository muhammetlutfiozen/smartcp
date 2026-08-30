// Package addon implements Smart CP addon modules, the counterparts of the
// WHMCS addon modules that extend the admin area with extra features.
//
// Each addon keeps its records through the host's AddonStore rather than in
// tables of its own, and reaches the platform only through AddonHost. That
// boundary is what lets an addon be exercised in a test with nothing but a
// map behind it.
package addon

import "github.com/smartcp/smartcp/internal/modules"

func init() {
	modules.RegisterAddon(&LicenseManager{})
	modules.RegisterAddon(&ProjectManagement{})
	modules.RegisterAddon(&ReportGenerator{})
}
