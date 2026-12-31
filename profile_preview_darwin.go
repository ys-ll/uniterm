//go:build fluidui && fluidpreview && !server

package main

import "github.com/ys-ll/uniterm/nativeui/preview"

func init() {
	previewBuild = true
	singleInstanceID = "net.uniterm.fluidui.preview"
	if preview.Demo != nil {
		prepareDemo = func() error {
			dir, keys, err := preview.Demo()
			if err == nil {
				previewSource, previewDir, demoKeychain = dir, dir, keys
			}
			return err
		}
	}
}
