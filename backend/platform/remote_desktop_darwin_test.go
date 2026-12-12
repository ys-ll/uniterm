//go:build darwin

package platform

import "testing"

func TestDarwinModifierDown(t *testing.T) {
	const (
		shiftMask   = uint64(1 << 17)
		ctrlMask    = uint64(1 << 18)
		altMask     = uint64(1 << 19)
		cmdMask     = uint64(1 << 20)
		lCtrlDev    = uint64(0x0001)
		lShiftDev   = uint64(0x0002)
		rShiftDev   = uint64(0x0004)
		lCmdDev     = uint64(0x0008)
		rCmdDev     = uint64(0x0010)
		lAltDev     = uint64(0x0020)
		rAltDev     = uint64(0x0040)
		rCtrlDev    = uint64(0x2000)
	)

	cases := []struct {
		name  string
		code  int64
		flags uint64
		down  bool
		ok    bool
	}{
		{"LeftShiftDown", 56, shiftMask | lShiftDev, true, true},
		{"LeftShiftUp", 56, 0, false, true},
		{"RightShiftDownWhileLeftHeld", 60, shiftMask | lShiftDev | rShiftDev, true, true},
		{"LeftShiftUpWhileRightHeld", 56, shiftMask | rShiftDev, false, true},
		{"RightShiftUp", 60, 0, false, true},
		{"LeftCtrlDown", 59, ctrlMask | lCtrlDev, true, true},
		{"LeftCtrlUpWhileRightHeld", 59, ctrlMask | rCtrlDev, false, true},
		{"RightCtrlDown", 62, ctrlMask | rCtrlDev, true, true},
		{"LeftOptionDown", 58, altMask | lAltDev, true, true},
		{"RightOptionUpWhileLeftHeld", 61, altMask | lAltDev, false, true},
		{"LeftCmdDown", 55, cmdMask | lCmdDev, true, true},
		{"RightCmdDown", 54, cmdMask | rCmdDev, true, true},
		{"LeftCmdUpWhileRightHeld", 55, cmdMask | rCmdDev, false, true},
		{"SyntheticShiftDownNoDeviceBits", 56, shiftMask, true, true},
		{"SyntheticShiftUpNoDeviceBits", 56, 0, false, true},
		{"NonModifierKey", 0, shiftMask | lShiftDev, false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			down, ok := darwinModifierDown(tc.code, tc.flags)
			if down != tc.down || ok != tc.ok {
				t.Fatalf("darwinModifierDown(%d, 0x%x) = (%v, %v), want (%v, %v)",
					tc.code, tc.flags, down, ok, tc.down, tc.ok)
			}
		})
	}
}
