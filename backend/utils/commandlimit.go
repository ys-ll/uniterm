package utils

// CommandLimit bounds the MCP command-execution concurrency setting. The
// settings layer (backend/store) and the executors (backend/ai/mcp and
// backend/session) enforce the same bounds, so one definition serves all.
const (
	CommandLimitDefault = 8
	CommandLimitMaximum = 64
)

// NormalizeCommandLimit preserves the default for older configurations and
// bounds manually edited values. There is deliberately no unlimited mode.
func NormalizeCommandLimit(value int) int {
	if value <= 0 {
		return CommandLimitDefault
	}
	if value > CommandLimitMaximum {
		return CommandLimitMaximum
	}
	return value
}
