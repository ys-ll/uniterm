package main

import "testing"

func TestCopilotPlatformAvailabilityIsDesktopOnly(t *testing.T) {
	for _, test := range []struct {
		platform string
		want     bool
	}{
		{platform: "windows", want: true},
		{platform: "darwin", want: true},
		{platform: "linux", want: true},
		{platform: "android", want: false},
		{platform: "ios", want: false},
		{platform: "freebsd", want: false},
	} {
		t.Run(test.platform, func(t *testing.T) {
			if got := copilotPlatformSupported(test.platform); got != test.want {
				t.Fatalf("copilotPlatformSupported(%q) = %v, want %v", test.platform, got, test.want)
			}
		})
	}
}
