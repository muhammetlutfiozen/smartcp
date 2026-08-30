// Package all imports every bundled module so that their init functions run
// and register them with the default registry. The application imports this
// package once, at startup.
package all

import (
	_ "github.com/smartcp/smartcp/internal/modules/addon"
	_ "github.com/smartcp/smartcp/internal/modules/fraud"
	_ "github.com/smartcp/smartcp/internal/modules/gateway"
	_ "github.com/smartcp/smartcp/internal/modules/notification"
	_ "github.com/smartcp/smartcp/internal/modules/provisioning"
	_ "github.com/smartcp/smartcp/internal/modules/registrar"
)
