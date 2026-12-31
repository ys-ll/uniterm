//go:build fluidui && fluidpreview && darwin && !server

package preview

import "github.com/ys-ll/uniterm/backend/credentials"

var Demo func() (string, credentials.Keychain, error)
