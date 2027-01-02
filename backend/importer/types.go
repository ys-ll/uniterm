package importer

import (
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

// Format names match the frontend import-type dropdown values verbatim.
const (
	FormatUniterm    = "uniterm"
	FormatXshell     = "xshell"
	FormatMobaXterm  = "mobaxterm"
	FormatMRemoteNG  = "mremoteng"
	FormatWindTerm   = "windterm"
	FormatSecureCRT  = "securecrt"
	FormatOpenSSH    = "openssh"
	FormatVirtViewer = "virtviewer"
)

// ParseOptions carries per-parse inputs. Password is the import password for the
// uniterm own-format (encrypted=true) path, the WindTerm master password, or the
// mRemoteNG configuration password. Empty selects mRemoteNG's default password;
// for the other formats it means "no password".
type ParseOptions struct {
	Password string
}

// ImportResult is the normalized output of every provider. IDs are already
// regenerated; Warnings records non-fatal issues (e.g. "password not imported").
type ImportResult struct {
	JumpChains  []session.JumpChain        `json:"jumpChains,omitempty"`
	Proxies     *session.ProxyStoreData    `json:"proxies,omitempty"`
	Identities  *session.IdentityStoreData `json:"identities,omitempty"`
	Tunnels     *session.TunnelStoreData   `json:"tunnels,omitempty"`
	Groups      []session.ConnectionGroup  `json:"groups"`
	Connections []session.ConnectionConfig `json:"connections"`
	Warnings    []string                   `json:"warnings"`
	// QuickCommands is non-nil only for own-format .utm files that carry the
	// plaintext quick-command block. Other providers leave it nil.
	QuickCommands *store.QuickCommandData `json:"quickCommands,omitempty"`
}

// connTarget is the direct mapping from an external tool's connection kind
// onto uniterm's model: the final config type, the dbType discriminator
// (matching the field name on session.ConnectionConfig; empty for standalone
// types like redis/mongodb/elasticsearch, which carry their kind in Type)
// and the default port for sources that omit one.
type connTarget struct {
	Type   string
	DBType string
	Port   int
}
