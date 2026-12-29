package ui

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/azvyae/goshare/internal/airdrop"
	"github.com/azvyae/goshare/internal/config"
	"github.com/azvyae/goshare/internal/desktop"
	"github.com/azvyae/goshare/internal/discovery"
	"github.com/azvyae/goshare/internal/engine"
	"github.com/azvyae/goshare/internal/nearby"
	"github.com/azvyae/goshare/internal/wificard"
	"github.com/azvyae/goshare/internal/win32"
	"golang.org/x/sys/windows"
)

const (
	website = "https://goshare.azvya.dev"

	// hostClass is how a second start finds the first.
	hostClass = desktop.AppID + ".host"

	// Messages to the host.
	messageWork   = win32.WMApp + 1
	messageTray   = win32.WMApp + 2
	messageRender = win32.WMApp + 3
)

func init() {
	// Windows belong to the thread that made them.
	runtime.LockOSThread()
}

// app is the running application. Everything in it belongs to the main thread;
// other goroutines go through do.
type app struct {
	log     *slog.Logger
	store   *config.Store
	engine  *engine.Engine
	host    *win32.Window // never shown, there for messages
	notes   *desktop.Notifier
	tray    *desktop.Tray
	win     *window // nil while closed
	opening bool    // the window is being made, during which Windows calls us

	status    engine.Status
	transfers map[int]engine.Transfer
	peers     []discovery.Peer
	payload   nearby.Payload // what the send page is about to send
	sending   bool           // the send page is open
	taskbar   uint32         // the message about a new taskbar

	mu        sync.Mutex
	queue     []func()
	rendering bool
}

// Run starts the app and returns its exit code. A second start hands its
// arguments to the first one and ends.
func Run(args []string, background bool, store *config.Store, log *slog.Logger) int {
	win32.Setup(desktop.AppID)
	first, err := onlyOne()
	if err != nil {
		log.Warn("cannot tell whether GoShare is already running", "err", err)
	}
	if !first {
		if background {
			return 0 // already running, and that is all --background asks for
		}
		return tellFirst(args[1:], log)
	}
	a := &app{log: log, store: store, transfers: make(map[int]engine.Transfer), taskbar: win32.Message("TaskbarCreated")}
	if a.host, err = win32.New(win32.Options{Class: hostClass, Title: "GoShare", On: a.message}); err != nil {
		log.Error("cannot start", "err", err)
		win32.Complain("GoShare cannot start", err.Error())
		return 1
	}
	stop := a.start()
	if !background {
		a.told(args[1:])
	}
	win32.Loop()
	if a.tray != nil {
		a.tray.Close()
	}
	stop()
	a.engine.Wait()
	return 0
}

// onlyOne reports whether this is the first GoShare of this user. Windows
// forgets the name when the program ends in any way.
func onlyOne() (bool, error) {
	name, err := windows.UTF16PtrFromString(`Local\` + desktop.AppID)
	if err != nil {
		return true, err
	}
	_, err = windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		return false, nil
	}
	return true, err
}

// tellFirst passes files on with their full path: the first GoShare was started
// in another folder.
func tellFirst(args []string, log *slog.Logger) int {
	for i, arg := range args {
		if !desktop.IsLink(arg) {
			if full, err := filepath.Abs(arg); err == nil {
				args[i] = full
			}
		}
	}
	b, err := json.Marshal(args)
	if err != nil {
		return 1
	}
	for range 50 { // it may still be starting
		if win32.Tell(hostClass, b) {
			return 0
		}
		time.Sleep(100 * time.Millisecond)
	}
	log.Error("GoShare is running, but does not answer")
	win32.Complain("GoShare", "GoShare is already running, but does not answer. End it in Task Manager and start it again.")
	return 1
}

// told is what to do with the arguments of a start, this one or a later one.
func (a *app) told(args []string) {
	var paths []string
	for _, arg := range args {
		if desktop.IsLink(arg) {
			if a.notes != nil && a.notes.Clicked(arg) {
				return
			}
			continue // from a note of an earlier run, or from a web page
		}
		paths = append(paths, arg)
	}
	a.show()
	a.pick(paths)
}

func (a *app) start() (stop context.CancelFunc) {
	var err error
	if a.notes, err = desktop.NewNotifier(a.log, a.noteClicked); err != nil {
		a.log.Warn("no notifications", "err", err)
	}
	if a.tray, err = desktop.NewTray(a.host, messageTray, a.show, a.trayItems()); err != nil {
		a.log.Warn("no tray icon", "err", err)
	}
	ctx, stop := context.WithCancel(context.Background())
	a.engine = engine.New(a.store, a.log, engine.Handlers{
		Transfer: func(t engine.Transfer) { a.do(func() { a.transferChanged(t) }) },
		Peers:    func(p []discovery.Peer) { a.do(func() { a.peers = p; a.render() }) },
		Status:   func(s engine.Status) { a.do(func() { a.statusChanged(s) }) },
	})
	if err := a.engine.Start(ctx); err != nil {
		a.log.Error("cannot receive", "err", err)
		a.do(func() { a.toast("Cannot receive files: " + err.Error()) })
	}
	return stop
}

// message is what Windows tells the host.
func (a *app) message(message uint32, _, l uintptr) (uintptr, bool) {
	switch message {
	case messageWork:
		a.work()
	case messageRender:
		a.rendering = false
		if a.win != nil {
			a.win.render(a.view())
		}
	case messageTray:
		if a.tray != nil {
			a.tray.Clicked(l)
		}
	case win32.WMCopyData:
		var args []string
		if json.Unmarshal(win32.Told(l), &args) == nil {
			// The other GoShare waits for the answer, so this comes after it.
			a.do(func() { a.told(args) })
			return 1, true
		}
	case win32.WMEndSession:
		return 0, true
	case a.taskbar:
		if a.tray != nil {
			if err := a.tray.Restore(); err != nil {
				a.log.Warn("no tray icon", "err", err)
			}
		}
	default:
		return 0, false
	}
	return 0, true
}

// do runs f on the main thread.
func (a *app) do(f func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.queue = append(a.queue, f)
	if len(a.queue) == 1 {
		a.host.Post(messageWork)
	}
}

func (a *app) work() {
	a.mu.Lock()
	work := a.queue
	a.queue = nil
	a.mu.Unlock()
	for _, f := range work {
		f()
	}
}

// render shows the page anew, once for all changes that are waiting: progress
// comes in faster than anyone can see.
func (a *app) render() {
	if a.win != nil && !a.rendering {
		a.rendering = true
		a.host.Post(messageRender)
	}
}

func (a *app) view() view {
	s, settings := a.status, a.store.Get()
	v := view{Page: "main", Name: settings.DeviceName(), Visible: visibleOf(s), Visibility: visibility(s), Problem: problem(s),
		AirDrop: airDropOf(s.AirDrop), Transfers: rowsOf(a.transfers), Send: sendOf(a.payload, a.peers, s), Version: Version,
		Settings: settingsView{Folder: settings.DownloadDir(), Login: desktop.StartsAtLogin()}}
	if a.sending {
		v.Page = "send"
	}
	return v
}

func (a *app) show() {
	if a.opening {
		return
	}
	if a.win == nil {
		a.opening = true
		w, err := newWindow(a)
		a.opening = false
		if err != nil {
			a.log.Error("cannot open the window", "err", err)
			win32.Complain("GoShare cannot open its window", err.Error())
			return
		}
		a.win = w
	}
	a.win.show()
}

// closed is for the window's own close button. GoShare keeps receiving.
func (a *app) closed() {
	a.win = nil
	a.leaveSending()
}

func (a *app) toast(text string) {
	if a.win != nil {
		a.win.toast(text)
	}
}

func (a *app) trayItems() []desktop.MenuItem {
	visible := a.status.Visible
	items := []desktop.MenuItem{
		{Label: "Open GoShare", Do: func(string) { a.show() }},
		{Label: "Send Files…", Do: func(string) { a.show(); a.chooseFiles() }},
		{},
		{Label: "Visible to Phones Nearby", Checked: &visible, Do: func(string) { a.saved(a.engine.SetVisible(!visible)) }},
	}
	if state := a.status.AirDrop.State; state >= airdrop.Off {
		on := state == airdrop.Starting || state == airdrop.On
		items = append(items, desktop.MenuItem{Label: "AirDrop", Checked: &on, Do: func(string) { a.engine.SetAirDrop(!on) }})
	}
	return append(items, desktop.MenuItem{}, desktop.MenuItem{Label: "Quit", Do: func(string) { win32.Quit() }})
}

// saved complains when the settings could not be.
func (a *app) saved(err error) {
	if err != nil {
		a.toast("Cannot save the settings: " + err.Error())
	}
	a.render()
}

func (a *app) statusChanged(s engine.Status) {
	if p := s.AirDrop.Problem; p != "" && p != a.status.AirDrop.Problem && s.AirDrop.State == airdrop.Off {
		a.toast("AirDrop: " + p)
	}
	a.status = s
	if a.tray != nil {
		a.tray.SetItems(a.trayItems())
	}
	a.render()
}

func (a *app) transferChanged(t engine.Transfer) {
	old, known := a.transfers[t.ID]
	a.transfers[t.ID] = t
	a.render()
	if known && old.State == t.State {
		return
	}
	if a.notes != nil {
		key := strconv.Itoa(t.ID)
		if note, ok := noteFor(t, a.win != nil && a.win.InFront()); ok {
			a.notes.Show(key, note)
		} else {
			a.notes.Close(key)
		}
	}
	a.forgetOld(keep)
}

// forgetOld drops the oldest ended transfers when there are more than n.
func (a *app) forgetOld(n int) {
	var over []int
	for id, t := range a.transfers {
		if t.State.Over() {
			over = append(over, id)
		}
	}
	slices.Sort(over)
	for len(over) > n {
		delete(a.transfers, over[0])
		over = over[1:]
	}
}

func (a *app) noteClicked(key, action string) {
	id, _ := strconv.Atoi(key)
	if action == "default" || !a.act(action, id) {
		a.show()
	}
}

// act does one of the things there are buttons for on a transfer.
func (a *app) act(action string, id int) bool {
	t, ok := a.transfers[id]
	if !ok {
		return false
	}
	switch action {
	case "accept":
		a.engine.Accept(id)
	case "decline":
		a.engine.Reject(id)
	case "cancel":
		a.engine.Cancel(id)
	case "open":
		a.open(t)
	case "show-file":
		a.showFile(t)
	case "copy":
		a.copy(copyText(t.Items))
	default:
		return false
	}
	return true
}

func (a *app) copy(text string) {
	if err := a.host.Copy(text); err != nil {
		a.log.Warn("cannot copy", "err", err)
		a.toast("Cannot copy: another program is using the clipboard")
		return
	}
	a.toast("Copied")
}

func (a *app) open(t engine.Transfer) {
	for _, it := range t.Items {
		target := it.Path
		if target == "" && it.Kind == nearby.KindURL && nearby.IsURL(it.Text) {
			target = it.Text
		}
		if target == "" {
			continue
		}
		if err := win32.Open(target); err != nil {
			a.log.Warn("cannot open", "err", err)
			a.toast("Windows has no program to open this with")
		}
		return
	}
}

func (a *app) showFile(t engine.Transfer) {
	for _, it := range t.Items {
		if it.Path == "" {
			continue
		}
		if err := win32.ShowInFolder(it.Path); err != nil {
			a.log.Warn("cannot show the file", "err", err)
			a.toast("The file is not there any more")
		}
		return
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
			a.send(nearby.Payload{Files: files})
		})
	}()
}

// send shows what is about to be sent and starts looking for devices.
func (a *app) send(p nearby.Payload) {
	a.payload, a.peers, a.sending = p, nil, true
	a.show()
	a.engine.Look(true)
	a.render()
}

func (a *app) leaveSending() {
	if a.sending {
		a.sending = false
		a.engine.Look(false)
		a.render()
	}
}

func (a *app) sendTo(addr string) {
	for _, p := range a.peers {
		if p.Addr == addr {
			a.engine.Send(p, a.payload)
			a.leaveSending()
			return
		}
	}
}

func (a *app) chooseFiles() {
	if a.win == nil {
		return
	}
	paths, err := a.win.ChooseFiles("Choose Files to Send")
	if err != nil {
		a.log.Warn("cannot choose files", "err", err)
		a.toast("Cannot open the file dialog. Drop the files here instead")
	}
	a.pick(paths)
}

func (a *app) chooseFolder() {
	if a.win == nil {
		return
	}
	dir, err := a.win.ChooseFolder("Choose Where to Save Files", a.store.Get().DownloadDir())
	if err != nil {
		a.log.Warn("cannot choose a folder", "err", err)
		a.toast("Cannot open the folder dialog")
	}
	if dir != "" {
		a.saved(a.store.Update(func(s *config.Settings) { s.Dir = dir }))
	}
}

// request is what the page asks for.
type request struct {
	Do string `json:"do"`
	ID int    `json:"id"`
	To string `json:"to"`
}

// asked does what the page asks for.
func (a *app) asked(r request, dropped []string) {
	switch r.Do {
	case "ready":
		a.win.loaded = true
		a.win.render(a.view())
		a.win.ready()
	case "choose":
		a.chooseFiles()
	case "drop":
		a.pick(dropped)
	case "text":
		a.send(nearby.Payload{Text: r.To})
	case "back":
		a.leaveSending()
	case "send-to":
		a.sendTo(r.To)
	case "clear":
		a.forgetOld(0)
		a.render()
	case "airdrop-on":
		a.engine.SetAirDrop(true)
	case "airdrop-off":
		a.engine.SetAirDrop(false)
	case "visible":
		switch r.To {
		case "yes":
			a.saved(a.engine.SetVisible(true))
		case "while":
			a.saved(a.engine.SetVisibleForAWhile())
		case "no":
			a.saved(a.engine.SetVisible(false))
		}
	case "rename":
		a.saved(a.engine.Rename(r.To))
	case "folder":
		a.chooseFolder()
	case "login":
		a.saved(desktop.SetStartAtLogin(r.To == "yes"))
	case "site":
		if err := win32.Open(website); err != nil {
			a.log.Warn("cannot open the website", "err", err)
		}
	case "card":
		a.copy("GoShare " + Version + "\n" + wificard.Details())
	default:
		if !a.act(r.Do, r.ID) {
			a.log.Warn("the page asked for something unknown", "what", r.Do)
		}
	}
}

// dataDir is where the browser part keeps its files.
func dataDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "GoShare", "WebView2")
}
