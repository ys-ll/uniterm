//go:build fluidui && fluidpreview && fluiddemo && fluiduitest && darwin && !server

package app

import (
	"os"
	"testing"
)

func CheckDemo(t *testing.T, host *Host) {
	n := newAuditUI(t, host)
	if !n.credentialsReady() {
		t.Fatal("unlock dialog would open")
	}
	data, err := n.App.LoadConnections()
	if err != nil || len(data.Connections) != 1 || data.Connections[0].Name != "Test Files" {
		t.Fatal("fixture", err)
	}
	n.bootstrapStores()
	n.UI.Flush()
	auditLayout(t, n, 1400, 900)
	if len(n.Connections) != 1 || n.Connections[0].ID != "demo-local" {
		t.Fatal("sidebar did not hydrate from fresh demo profile")
	}
	if n.companion != nil {
		t.Fatal("unexpected window")
	}
	if _, err = os.Stat(data.Connections[0].LocalDir + "/preview.txt"); err != nil {
		t.Fatal(err)
	}
}
