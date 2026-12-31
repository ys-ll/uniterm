//go:build fluidui && fluidpreview && darwin && !server

package main

func init() { previewBuild = true; singleInstanceID = "net.uniterm.fluidui.preview" }
