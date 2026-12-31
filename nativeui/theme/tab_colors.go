//go:build fluidui && !server && !android

package theme

// TabColors matches frontend/src/utils/tabColors.ts. These keys are persisted
// on individual connections, independently of the application accent.
var TabColors = []struct {
	ID, LabelKey string
	Hex          uint32
}{
	{"red", "conn.colorRed", 0xef4444},
	{"orange", "conn.colorOrange", 0xf97316},
	{"yellow", "conn.colorYellow", 0xeab308},
	{"green", "conn.colorGreen", 0x22c55e},
	{"cyan", "conn.colorCyan", 0x06b6d4},
	{"blue", "conn.colorBlue", 0x3b82f6},
	{"purple", "conn.colorPurple", 0xa855f7},
	{"pink", "conn.colorPink", 0xec4899},
	{"brown", "conn.colorBrown", 0xa16207},
}
