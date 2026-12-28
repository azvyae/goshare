package desktop

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

const (
	watcherName = "org.kde.StatusNotifierWatcher"
	ifItem      = "org.kde.StatusNotifierItem"
	ifMenu      = "com.canonical.dbusmenu"
	itemPath    = dbus.ObjectPath("/StatusNotifierItem")
	menuPath    = dbus.ObjectPath("/MenuBar")
)

// MenuItem is an entry of the tray menu. One without a label is a separator.
// The token lets a window come to the front.
type MenuItem struct {
	Label   string
	Checked *bool // set for an entry with a check mark
	Do      func(token string)
}

// Tray is the icon in the panel. Desktops without a tray simply do not show
// it; the app works the same.
type Tray struct {
	log   *slog.Logger
	conn  *dbus.Conn
	name  string
	click func(token string)

	mu       sync.Mutex
	items    []MenuItem
	revision uint32
	token    string // from the panel, for the click that follows
}

func NewTray(log *slog.Logger, click func(token string), items []MenuItem) (*Tray, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	t := &Tray{log: log, conn: conn, click: click, items: items, revision: 1,
		name: fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())}
	if err := t.start(); err != nil {
		conn.Close()
		return nil, err
	}
	return t, nil
}

func (t *Tray) start() error {
	constant := func(v any) *prop.Prop { return &prop.Prop{Value: v, Emit: prop.EmitConst} }
	type pixmap struct {
		W, H int32
		Data []byte
	}
	type toolTip struct {
		Icon        string
		Pixmaps     []pixmap
		Title, Text string
	}
	_, err1 := prop.Export(t.conn, itemPath, prop.Map{ifItem: {
		"Category": constant("Communications"),
		"Id":       constant("goshare"),
		"Title":    constant("GoShare"),
		"Status":   constant("Active"),
		// A symbolic icon takes the colour of the panel, light or dark.
		"IconName":   constant(AppID + "-symbolic"),
		"ToolTip":    constant(toolTip{Title: "GoShare"}),
		"ItemIsMenu": constant(false),
		"Menu":       constant(menuPath),
	}})
	_, err2 := prop.Export(t.conn, menuPath, prop.Map{ifMenu: {
		"Version": constant(uint32(3)), "Status": constant("normal"),
		"TextDirection": constant("ltr"), "IconThemePath": constant([]string{}),
	}})
	err := errors.Join(err1, err2,
		t.conn.Export(trayItem{t}, itemPath, ifItem),
		t.conn.Export(trayMenu{t}, menuPath, ifMenu),
		t.conn.AddMatchSignal(dbus.WithMatchInterface("org.freedesktop.DBus"), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, watcherName)),
	)
	if err != nil {
		return err
	}
	if _, err := t.conn.RequestName(t.name, dbus.NameFlagDoNotQueue); err != nil {
		return err
	}
	signals := make(chan *dbus.Signal, 8)
	t.conn.Signal(signals)
	go func() {
		for s := range signals {
			// The panel restarted and has forgotten us.
			if s.Name == "org.freedesktop.DBus.NameOwnerChanged" && len(s.Body) == 3 && s.Body[2] != "" {
				t.register()
			}
		}
	}()
	go t.register()
	return nil
}

// register puts the icon in the panel. A panel that has only just started may
// have its name on the bus before it answers, so this tries a few times.
func (t *Tray) register() {
	var err error
	for wait := time.Second; wait < 20*time.Second; wait *= 2 {
		err = t.conn.Object(watcherName, "/StatusNotifierWatcher").Call(watcherName+".RegisterStatusNotifierItem", 0, t.name).Err
		var e dbus.Error
		if err == nil || errors.As(err, &e) && e.Name == "org.freedesktop.DBus.Error.ServiceUnknown" {
			break // done, or no panel to ask; NameOwnerChanged tells when one comes
		}
		time.Sleep(wait)
	}
	if err != nil {
		t.log.Info("no tray icon", "err", err)
	}
}

// SetItems replaces the menu.
func (t *Tray) SetItems(items []MenuItem) {
	t.mu.Lock()
	t.items = items
	t.revision++
	r := t.revision
	t.mu.Unlock()
	t.conn.Emit(menuPath, ifMenu+".LayoutUpdated", r, int32(0))
}

func (t *Tray) Close() { t.conn.Close() }

type trayItem struct{ t *Tray }

func (i trayItem) Activate(x, y int32) *dbus.Error {
	i.t.click(i.t.takeToken())
	return nil
}

func (i trayItem) SecondaryActivate(x, y int32) *dbus.Error { return i.Activate(x, y) }
func (i trayItem) ContextMenu(x, y int32) *dbus.Error       { return nil }
func (i trayItem) Scroll(delta int32, o string) *dbus.Error { return nil }

func (i trayItem) ProvideXdgActivationToken(token string) *dbus.Error {
	i.t.mu.Lock()
	defer i.t.mu.Unlock()
	i.t.token = token
	return nil
}

func (t *Tray) takeToken() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	token := t.token
	t.token = ""
	return token
}

type menuNode struct {
	ID       int32
	Props    map[string]dbus.Variant
	Children []dbus.Variant
}

type menuProps struct {
	ID    int32
	Props map[string]dbus.Variant
}

type menuEvent struct {
	ID   int32
	Type string
	Data dbus.Variant
	Time uint32
}

type trayMenu struct{ t *Tray }

func (m trayMenu) props(id int32) map[string]dbus.Variant {
	p := make(map[string]dbus.Variant)
	if id == 0 {
		p["children-display"] = dbus.MakeVariant("submenu")
		return p
	}
	it := m.t.items[id-1]
	if it.Label == "" {
		p["type"] = dbus.MakeVariant("separator")
		return p
	}
	p["label"] = dbus.MakeVariant(it.Label)
	if it.Checked != nil {
		state := int32(0)
		if *it.Checked {
			state = 1
		}
		p["toggle-type"] = dbus.MakeVariant("checkmark")
		p["toggle-state"] = dbus.MakeVariant(state)
	}
	return p
}

func (m trayMenu) GetLayout(parent, depth int32, names []string) (uint32, menuNode, *dbus.Error) {
	m.t.mu.Lock()
	defer m.t.mu.Unlock()
	if parent < 0 || int(parent) > len(m.t.items) {
		return 0, menuNode{}, dbus.MakeFailedError(errors.New("no such item"))
	}
	root := menuNode{ID: parent, Props: m.props(parent), Children: []dbus.Variant{}}
	if parent == 0 && depth != 0 {
		for i := range m.t.items {
			id := int32(i + 1)
			root.Children = append(root.Children, dbus.MakeVariant(menuNode{ID: id, Props: m.props(id), Children: []dbus.Variant{}}))
		}
	}
	return m.t.revision, root, nil
}

func (m trayMenu) GetGroupProperties(ids []int32, names []string) ([]menuProps, *dbus.Error) {
	m.t.mu.Lock()
	defer m.t.mu.Unlock()
	out := []menuProps{}
	for _, id := range ids {
		if id >= 0 && int(id) <= len(m.t.items) {
			out = append(out, menuProps{id, m.props(id)})
		}
	}
	return out, nil
}

func (m trayMenu) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	m.t.mu.Lock()
	defer m.t.mu.Unlock()
	if id >= 0 && int(id) <= len(m.t.items) {
		if v, ok := m.props(id)[name]; ok {
			return v, nil
		}
	}
	return dbus.Variant{}, dbus.MakeFailedError(errors.New("no such property"))
}

func (m trayMenu) Event(id int32, kind string, data dbus.Variant, at uint32) *dbus.Error {
	if kind != "clicked" {
		return nil
	}
	m.t.mu.Lock()
	var do func(string)
	if id > 0 && int(id) <= len(m.t.items) {
		do = m.t.items[id-1].Do
	}
	m.t.mu.Unlock()
	if do != nil {
		do(m.t.takeToken())
	}
	return nil
}

func (m trayMenu) EventGroup(events []menuEvent) ([]int32, *dbus.Error) {
	for _, e := range events {
		m.Event(e.ID, e.Type, e.Data, e.Time)
	}
	return []int32{}, nil
}

func (m trayMenu) AboutToShow(id int32) (bool, *dbus.Error) { return false, nil }

func (m trayMenu) AboutToShowGroup(ids []int32) ([]int32, []int32, *dbus.Error) {
	return []int32{}, []int32{}, nil
}
