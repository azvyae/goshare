package desktop

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestTrayMenu(t *testing.T) {
	on, clicked := true, 0
	m := trayMenu{&Tray{revision: 7, items: []MenuItem{
		{Label: "Open", Do: func(string) { clicked++ }}, {}, {Label: "Visible", Checked: &on},
	}}}
	rev, root, err := m.GetLayout(0, -1, nil)
	if err != nil || rev != 7 || len(root.Children) != 3 {
		t.Fatalf("layout = %d, %+v, %v", rev, root, err)
	}
	if s := dbus.SignatureOf(root).String(); s != "(ia{sv}av)" {
		t.Errorf("signature %s", s)
	}
	last := root.Children[2].Value().(menuNode)
	if last.Props["toggle-state"].Value() != int32(1) {
		t.Errorf("props = %v", last.Props)
	}
	trayItem{m.t}.ProvideXdgActivationToken("abc")
	m.Event(1, "clicked", dbus.Variant{}, 0)
	if m.t.takeToken() != "" {
		t.Error("a token was kept for a second click")
	}
	m.Event(1, "hovered", dbus.Variant{}, 0)
	m.Event(99, "clicked", dbus.Variant{}, 0)
	if clicked != 1 {
		t.Errorf("clicked %d times", clicked)
	}
}

func TestStartAtLogin(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if StartsAtLogin() || SetStartAtLogin(false) != nil {
		t.Error("starts at login by default")
	}
	if err := SetStartAtLogin(true); err != nil || !StartsAtLogin() {
		t.Error("not turned on", err)
	}
	if err := SetStartAtLogin(false); err != nil || StartsAtLogin() {
		t.Error("not turned off", err)
	}
}
