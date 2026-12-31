package desktop

import "github.com/azvyae/goshare/internal/win32"

// Tray is the icon next to the clock. It belongs to the thread that made it.
type Tray struct {
	host    *win32.Window
	message uint32
	click   func()
	items   []MenuItem
}

// NewTray adds the icon. Clicks come to host as message, for Clicked.
func NewTray(host *win32.Window, message uint32, click func(), items []MenuItem) (*Tray, error) {
	t := &Tray{host: host, message: message, click: click, items: items}
	return t, t.Restore()
}

// Restore adds the icon again after the taskbar has started anew.
func (t *Tray) Restore() error { return t.host.AddIcon(t.message, "GoShare") }

func (t *Tray) SetItems(items []MenuItem) { t.items = items }

func (t *Tray) Close() { t.host.RemoveIcon() }

// Clicked answers the message, whose last word says what the mouse did.
func (t *Tray) Clicked(l uintptr) {
	switch uint32(l) & 0xffff {
	case win32.WMLButtonUp:
		t.click()
	case win32.WMRButtonUp:
		items := t.items
		entries := make([]win32.MenuEntry, len(items))
		for i, it := range items {
			entries[i] = win32.MenuEntry{Label: it.Label, Checked: it.Checked != nil && *it.Checked}
		}
		if i := t.host.Menu(entries); i >= 0 && i < len(items) && items[i].Do != nil {
			items[i].Do("")
		}
	}
}
