//go:build fluidui && fluidpreview && !server && !android

package app

import (
	"encoding/base64"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

// The caller supplies an isolated host backed by temporary stores.
type reporter interface {
	Helper()
	Fatal(...any)
}

func newAuditUI(t reporter, app *Host) *NativeUI {
	t.Helper()

	n := newNativeUI(nil, app, store.AppSettings{Theme: "dark", Language: "zh-CN", StartPage: &store.StartPageSettings{Order: []string{"groups", "recent", "favorites"}}}, true)
	gid := "g"
	n.Connections = []session.ConnectionConfig{{ID: "x", Name: "demo", Type: "ssh", GroupId: &gid}}
	n.Groups = []session.ConnectionGroup{{ID: gid, Name: "group"}}
	n.panels.Favorites = map[string]bool{"x": true}
	n.panels.Recents = []string{"x"}
	if _, err := n.buildView(); err != nil {
		t.Fatal(err)
	}
	return n
}

func auditLayout(t reporter, n *NativeUI, w, h float64) map[string]fluidui.Rect {
	t.Helper()
	if err := n.UI.Layout(fluidui.Rect{W: w, H: h}); err != nil {
		t.Fatal(err)
	}
	r := map[string]fluidui.Rect{}
	for _, v := range n.UI.Inspect() {
		r[v.ID] = v.Bounds
	}
	return r
}

func auditClick(t reporter, n *NativeUI, r fluidui.Rect) {
	t.Helper()
	if r.W <= 0 || r.H <= 0 {
		t.Fatal("zero-size target", r)
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	n.UI.PointerDown(x, y)
	n.UI.PointerUp(x, y)
}

type auditCodec struct{}

func (auditCodec) Encrypt(v string) (string, error) {
	return "enc:v1:" + base64.StdEncoding.EncodeToString([]byte(v)), nil
}

func (auditCodec) Decrypt(v string) (string, error) {
	b, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(v, "enc:v1:"))
	return string(b), e
}
