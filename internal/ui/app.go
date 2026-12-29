// Package ui is the GoShare window, written against GTK 4 and libadwaita.
package ui

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"unsafe"

	"codeberg.org/puregotk/puregotk/v4/adw"
	"codeberg.org/puregotk/puregotk/v4/gio"
	"codeberg.org/puregotk/puregotk/v4/glib"
	"codeberg.org/puregotk/puregotk/v4/gtk"
	"github.com/azvyae/goshare/internal/airdrop"
	"github.com/azvyae/goshare/internal/ble"
	"github.com/azvyae/goshare/internal/config"
	"github.com/azvyae/goshare/internal/desktop"
	"github.com/azvyae/goshare/internal/discovery"
	"github.com/azvyae/goshare/internal/engine"
	"github.com/azvyae/goshare/internal/nearby"
)

// Version is set at build time.
var Version = "dev"

// keep is how many ended transfers stay on the list.
const keep = 50

func init() {
	// GTK belongs to the thread that started it.
	runtime.LockOSThread()
}

// app is the running application. Everything in it belongs to the GTK thread;
// other goroutines go through do.
//
// The GTK bindings never free a callback, so all of them live in handlers for
// as long as the app runs, and buttons in lists use named actions instead of
// callbacks of their own.
type app struct {
	*adw.Application
	log    *slog.Logger
	store  *config.Store
	engine *engine.Engine
	stop   context.CancelFunc
	h      handlers

	notes *desktop.Notifier
	tray  *desktop.Tray

	background bool // started at login: no window until asked for
	win        *window
	status     engine.Status
	transfers  map[int]engine.Transfer
	peers      []discovery.Peer
	payload    nearby.Payload // what the send page is about to send
	copyLater  string         // for the clipboard once the window has focus

	queueMu sync.Mutex
	queue   []func()
}

type handlers struct {
	idle     glib.SourceFunc
	startup  func(gio.Application)
	activate func(gio.Application)
	open     func(gio.Application, uintptr, int32, string)
	actions  []*func(gio.SimpleAction, uintptr)
	window   windowHandlers
}

// Run starts the app and returns its exit code. A second start hands its files
// to the first one and ends.
func Run(args []string, background bool, store *config.Store, log *slog.Logger) int {
	return newApp(background, store, log).run(args)
}

func newApp(background bool, store *config.Store, log *slog.Logger) *app {
	a := &app{
		Application: adw.NewApplication(desktop.AppID, gio.GApplicationHandlesOpenValue),
		log:         log, store: store, background: background,
		transfers: make(map[int]engine.Transfer),
	}
	glib.SetApplicationName("GoShare")
	glib.SetPrgname(desktop.AppID)
	gtk.WindowSetDefaultIconName(desktop.AppID)

	a.h.idle = a.runQueue
	a.h.startup = func(gio.Application) { a.start() }
	a.h.activate = func(gio.Application) {
		if a.background {
			a.background = false // only the first start is silent
			return
		}
		a.show("")
	}
	a.h.open = func(_ gio.Application, files uintptr, n int32, _ string) {
		a.background = false
		var paths []string
		for _, ptr := range unsafe.Slice((*uintptr)(unsafe.Pointer(files)), n) {
			if p := (&gio.FileBase{Ptr: ptr}).GetPath(); p != "" {
				paths = append(paths, p)
			}
		}
		a.show("")
		a.pick(paths)
	}
	a.ConnectStartup(&a.h.startup)
	a.ConnectActivate(&a.h.activate)
	a.ConnectOpen(&a.h.open)
	return a
}

func (a *app) run(args []string) int {
	if ok, err := a.Register(nil); !ok {
		a.log.Error("cannot start", "err", err)
		return 1
	}
	if a.GetIsRemote() && a.background {
		return 0 // already running, and that is all --background asks for
	}
	code := a.Application.Run(int32(len(args)), args)
	if a.stop != nil {
		a.stop()
		a.engine.Wait()
	}
	return int(code)
}

// do runs f on the GTK thread.
func (a *app) do(f func()) {
	a.queueMu.Lock()
	defer a.queueMu.Unlock()
	a.queue = append(a.queue, f)
	if len(a.queue) == 1 {
		glib.IdleAdd(&a.h.idle, 0)
	}
}

func (a *app) runQueue(uintptr) bool {
	a.queueMu.Lock()
	work := a.queue
	a.queue = nil
	a.queueMu.Unlock()
	for _, f := range work {
		f()
	}
	return false
}

func (a *app) start() {
	a.Hold() // keep receiving with the window closed
	a.addActions()

	var err error
	a.notes, err = desktop.NewNotifier(a.log, func(key, action, token string) {
		a.do(func() { a.noteClicked(key, action, token) })
	})
	if err != nil {
		a.log.Warn("no notifications", "err", err)
	}
	a.tray, err = desktop.NewTray(a.log, func(token string) { a.do(func() { a.show(token) }) }, a.trayItems())
	if err != nil {
		a.log.Warn("no tray icon", "err", err)
	}

	ctx, stop := context.WithCancel(context.Background())
	a.stop = stop
	a.engine = engine.New(a.store, a.log, engine.Handlers{
		Transfer: func(t engine.Transfer) { a.do(func() { a.transferChanged(t) }) },
		Peers:    func(p []discovery.Peer) { a.do(func() { a.peersChanged(p) }) },
		Status:   func(s engine.Status) { a.do(func() { a.statusChanged(s) }) },
	})
	if err := a.engine.Start(ctx); err != nil {
		a.log.Error("cannot receive", "err", err)
		a.do(func() { a.toast("Cannot receive files: " + err.Error()) })
	}
}

func (a *app) addActions() {
	add := func(name string, withTarget bool, f func(target string)) {
		var kind *glib.VariantType
		if withTarget {
			kind = glib.NewVariantType("s")
		}
		action := gio.NewSimpleAction(name, kind)
		cb := func(_ gio.SimpleAction, param uintptr) {
			target := ""
			if param != 0 {
				target = (*glib.Variant)(unsafe.Pointer(param)).GetString(nil)
			}
			f(target)
		}
		a.h.actions = append(a.h.actions, &cb)
		action.ConnectActivate(&cb)
		a.AddAction(action)
	}
	onTransfer := func(name string, f func(engine.Transfer)) {
		add(name, true, func(target string) {
			id, _ := strconv.Atoi(target)
			if t, ok := a.transfers[id]; ok {
				f(t)
			}
		})
	}
	onTransfer("accept", func(t engine.Transfer) { a.engine.Accept(t.ID) })
	onTransfer("decline", func(t engine.Transfer) { a.engine.Reject(t.ID) })
	onTransfer("cancel", func(t engine.Transfer) { a.engine.Cancel(t.ID) })
	onTransfer("open", a.open)
	onTransfer("show-file", a.showFile)
	onTransfer("copy", func(t engine.Transfer) { a.copy(copyText(t.Items)) })
	add("send-to", true, a.sendTo)
	add("choose-files", false, func(string) { a.win.chooseFiles() })
	add("send-text", false, func(string) { a.win.askText() })
	add("airdrop-on", false, func(string) { a.engine.SetAirDrop(true) })
	add("airdrop-guide", false, func(string) { gtk.NewUriLauncher(guideAirDrop).Launch(a.parent(), nil, nil, 0) })
	add("clear", false, func(string) { a.clear() })
	add("preferences", false, func(string) { a.win.preferences() })
	add("about", false, func(string) { a.win.about() })
	add("quit", false, func(string) { a.Quit() })
	a.SetAccelsForAction("app.choose-files", []string{"<Control>o"})
	a.SetAccelsForAction("app.preferences", []string{"<Control>comma"})
	a.SetAccelsForAction("app.quit", []string{"<Control>q"})
	a.SetAccelsForAction("window.close", []string{"<Control>w"})
}

// show brings the window up. The token, when there is one, comes from the
// notification that was clicked and lets the desktop give us the focus.
func (a *app) show(token string) {
	if a.win == nil {
		a.win = newWindow(a)
		a.win.refresh()
	}
	if token != "" {
		a.win.SetStartupId(token)
	}
	a.win.Present()
}

func (a *app) toast(text string) {
	if a.win != nil {
		a.win.toast(text)
	}
}

func (a *app) trayItems() []desktop.MenuItem {
	visible := a.status.Visible
	items := []desktop.MenuItem{
		{Label: "Open GoShare", Do: func(token string) { a.do(func() { a.show(token) }) }},
		{Label: "Send Files…", Do: func(token string) {
			a.do(func() {
				a.show(token)
				a.win.chooseFiles()
			})
		}},
		{},
		{Label: "Visible to Phones Nearby", Checked: &visible, Do: func(string) { a.do(func() { a.setVisible(!visible) }) }},
	}
	if state := a.status.AirDrop.State; state >= airdrop.Off {
		on := state == airdrop.Starting || state == airdrop.On
		items = append(items, desktop.MenuItem{Label: "AirDrop", Checked: &on, Do: func(string) { a.do(func() { a.engine.SetAirDrop(!on) }) }})
	}
	return append(items, desktop.MenuItem{}, desktop.MenuItem{Label: "Quit", Do: func(string) { a.do(a.Quit) }})
}

func (a *app) setVisible(on bool) {
	if err := a.engine.SetVisible(on); err != nil {
		a.toast("Cannot save the settings: " + err.Error())
	}
}

func (a *app) statusChanged(s engine.Status) {
	if p := s.AirDrop.Problem; p != "" && p != a.status.AirDrop.Problem && s.AirDrop.State == airdrop.Off {
		a.toast("AirDrop: " + p)
	}
	a.status = s
	if a.tray != nil {
		a.tray.SetItems(a.trayItems())
	}
	if a.win != nil {
		a.win.showStatus()
	}
}

func (a *app) peersChanged(p []discovery.Peer) {
	a.peers = p
	if a.win != nil {
		a.win.showPeers()
	}
}

func (a *app) transferChanged(t engine.Transfer) {
	old, known := a.transfers[t.ID]
	a.transfers[t.ID] = t
	if a.win != nil {
		a.win.showTransfer(t)
	}
	if !known || old.State != t.State {
		a.notify(t)
		a.forgetOld()
	}
}

// forgetOld drops the oldest ended transfers when the list gets long.
func (a *app) forgetOld() {
	var over []int
	for id, t := range a.transfers {
		if t.State.Over() {
			over = append(over, id)
		}
	}
	slices.Sort(over)
	for len(over) > keep {
		a.forget(over[0])
		over = over[1:]
	}
}

func (a *app) clear() {
	for id, t := range a.transfers {
		if t.State.Over() {
			a.forget(id)
		}
	}
}

func (a *app) forget(id int) {
	delete(a.transfers, id)
	if a.win != nil {
		a.win.removeTransfer(id)
	}
}

// notify tells about a transfer when its window is not in front.
func (a *app) notify(t engine.Transfer) {
	if a.notes == nil {
		return
	}
	key := strconv.Itoa(t.ID)
	receiving := t.Direction == engine.Receiving
	looking := a.win != nil && a.win.IsActive()
	note := desktop.Note{}
	switch {
	case t.State == nearby.AwaitingConsent && receiving:
		// Always, even with the window open: this one needs an answer.
		note.Title = fmt.Sprintf("%s wants to share", t.Peer.DisplayName())
		note.Body = what(t.Items)
		if isFiles(t.Items) {
			note.Body += " · " + size(t.Total)
		}
		note.Body += pin("\n", t)
		note.Urgent = true
	case !t.State.Over() || looking:
		a.notes.Close(key)
		return
	case t.State == nearby.Finished:
		note.Title = detail(t)
		note.Body = what(t.Items)
	case t.State == nearby.Failed:
		note.Title = "Transfer failed"
		note.Body = what(t.Items) + "\n" + detail(t)
	case t.State == nearby.Rejected && !receiving:
		note.Title = detail(t)
		note.Body = what(t.Items)
	default:
		a.notes.Close(key)
		return
	}
	for _, b := range buttons(t) {
		note.Buttons = append(note.Buttons, desktop.Button{Action: b.action, Label: b.label})
	}
	a.notes.Show(key, note)
}

func (a *app) noteClicked(key, action, token string) {
	id, _ := strconv.Atoi(key)
	t, ok := a.transfers[id]
	if !ok {
		return
	}
	switch action {
	case "accept":
		a.engine.Accept(id)
	case "decline":
		a.engine.Reject(id)
	case "open":
		a.open(t)
	case "show-file":
		a.showFile(t)
	case "copy":
		// Only the window in front may set the clipboard.
		a.copyLater = copyText(t.Items)
		a.show(token)
		a.windowFocused()
	default:
		a.show(token)
	}
}

func (a *app) windowFocused() {
	if state := a.status.AirDrop.State; a.win != nil && a.win.IsActive() && state < airdrop.Off {
		a.engine.CheckAirDrop() // the package may have been installed since
	}
	if a.copyLater != "" && a.win != nil && a.win.IsActive() {
		text := a.copyLater
		a.copyLater = ""
		a.copy(text)
	}
}

func (a *app) copy(text string) {
	a.win.GetClipboard().SetText(text)
	a.toast("Copied")
}

func (a *app) parent() *gtk.Window {
	if a.win == nil {
		return nil
	}
	return &a.win.Window
}

func (a *app) open(t engine.Transfer) {
	for _, it := range t.Items {
		switch {
		case it.Path != "":
			gtk.NewFileLauncher(gio.FileNewForPath(it.Path)).Launch(a.parent(), nil, nil, 0)
		case it.Kind == nearby.KindURL && nearby.IsURL(it.Text):
			gtk.NewUriLauncher(it.Text).Launch(a.parent(), nil, nil, 0)
		default:
			continue
		}
		return
	}
}

func (a *app) showFile(t engine.Transfer) {
	for _, it := range t.Items {
		if it.Path != "" {
			gtk.NewFileLauncher(gio.FileNewForPath(it.Path)).OpenContainingFolder(a.parent(), nil, nil, 0)
			return
		}
	}
}

// pick goes on to choosing a device for these files.
func (a *app) pick(paths []string) {
	if len(paths) == 0 {
		return
	}
	// A large folder takes a moment to walk.
	go func() {
		files, err := nearby.CollectFiles(paths)
		a.do(func() {
			if err != nil {
				a.toast(sentence(err.Error()))
				return
			}
			a.payload = nearby.Payload{Files: files}
			a.win.showSendPage()
		})
	}()
}

func (a *app) sendTo(addr string) {
	for _, p := range a.peers {
		if p.Addr == addr {
			a.engine.Send(p, a.payload)
			a.win.nav.PopToTag("main")
			return
		}
	}
}

// problem is what keeps this computer from being found, in one sentence.
func (a *app) problem() string {
	switch {
	case !a.status.Visible:
		return ""
	case a.status.Network != nil:
		return "Phones cannot find this computer: " + a.status.Network.Error()
	case a.status.Bluetooth == ble.StatusOff:
		return "Bluetooth is off, so some phones may not find this computer"
	}
	return ""
}
