package ui

import (
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"unsafe"

	"github.com/azvyae/goshare/internal/desktop"
	"github.com/azvyae/goshare/internal/win32"
	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows/registry"
)

//go:embed page.html
var page string

// window is a frame of ours around a page in WebView2. It goes away when it is
// closed, and takes the memory of the browser part with it.
type window struct {
	*win32.Window
	app     *app
	browser *edge.Chromium
	loaded  bool // the page can be talked to
	shown   bool
	later   string // a toast from before that
}

// old keeps browsers that have been closed: Windows may still hold on to parts
// of one for a moment.
var old []*edge.Chromium

var errNoWebView = errors.New("GoShare shows its window with Microsoft Edge WebView2, which is missing on this computer. " +
	"Install the Evergreen Runtime from https://developer.microsoft.com/microsoft-edge/webview2 and try again")

func newWindow(a *app) (*window, error) {
	if v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString(""); err != nil || v == "" {
		a.log.Warn("no WebView2", "err", err)
		return nil, errNoWebView
	} else {
		a.log.Debug("WebView2", "version", v)
	}
	w := &window{app: a}
	dark := isDark()
	background := uint32(0xf3f5f4)
	if dark {
		background = 0x1b1f1e
	}
	var err error
	w.Window, err = win32.New(win32.Options{Class: desktop.AppID, Title: "GoShare", Width: 480, Height: 700, Background: background, On: w.message})
	if err != nil {
		return nil, err
	}
	w.Dark(dark)

	b := edge.NewChromium()
	b.DataPath = dataDir()
	// The default prints to a console that is not there. After it, the library
	// ends the program.
	b.SetErrorCallback(func(err error) {
		a.log.Error("WebView2", "err", err)
		win32.Complain("GoShare", "The window stopped working: "+err.Error())
	})
	b.MessageCallback = w.received
	b.MessageWithAdditionalObjectsCallback = w.received
	b.ProcessFailedCallback = func(*edge.ICoreWebView2, *edge.ICoreWebView2ProcessFailedEventArgs) {
		a.log.Error("the page has crashed")
		a.do(func() {
			if a.win == w {
				w.Destroy() // it opens again with a fresh one
			}
		})
	}
	b.Embed(w.Handle)
	w.browser = b
	b.SetBackgroundColour(uint8(background>>16), uint8(background>>8), uint8(background), 255)
	if s, err := b.GetSettings(); err == nil {
		dev := os.Getenv("GOSHARE_DEVTOOLS") != ""
		s.PutAreDevToolsEnabled(dev)
		s.PutAreDefaultContextMenusEnabled(dev)
		s.PutAreHostObjectsAllowed(false)
		s.PutIsStatusBarEnabled(false)
		s.PutIsZoomControlEnabled(false)
	}
	if c := b.GetController().GetICoreWebView2Controller3(); c != nil {
		c.PutShouldDetectMonitorScaleChanges(true) // the library turns it off
	}
	b.Resize()
	b.NavigateToString(page)
	return w, nil
}

func isDark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	light, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && light == 0
}

// message is what Windows tells the frame.
func (w *window) message(message uint32, _, l uintptr) (uintptr, bool) {
	if w.browser == nil {
		return 0, false // still being made
	}
	switch message {
	case win32.WMSize:
		w.browser.Resize()
	case win32.WMMove:
		w.browser.NotifyParentWindowPositionChanged()
	case win32.WMSetFocus:
		if w.shown {
			// Not the library's own: that ends the program when it cannot.
			w.browser.GetController().MoveFocus(edge.COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC)
		}
	case win32.WMGetMinMaxInfo:
		w.MinSize(l, 380, 420)
	case win32.WMDPIChanged:
		w.FitDPI(l)
	case win32.WMSettingChange:
		w.Dark(isDark())
		return 0, false
	case win32.WMDestroy:
		w.browser.ShuttingDown()
		closeController(w.browser.GetController())
		old = append(old, w.browser)
		w.browser = nil
		w.app.closed()
		return 0, false // the frame has to forget it too
	default:
		return 0, false
	}
	return 0, true
}

// closeController ends the browser part. The library has no name for it.
func closeController(c *edge.ICoreWebView2Controller) {
	if c == nil {
		return
	}
	const closeIt = 24 // its place in the table of functions
	win32.CallMethod(unsafe.Pointer(c), closeIt)
	c.Release()
}

// show brings the window to the front, once there is something to see.
func (w *window) show() {
	if !w.loaded {
		return
	}
	first := !w.shown
	w.shown = true
	w.Show()
	if first {
		// WebView2 stays blank when it was made in a window that was not shown
		// yet, until it has been hidden and shown itself:
		// https://github.com/MicrosoftEdge/WebView2Feedback/issues/1077
		if err := errors.Join(w.browser.Hide(), w.browser.Show()); err != nil {
			w.app.log.Warn("the page may not be visible", "err", err)
		}
	}
}

// ready is when the page has been drawn for the first time.
func (w *window) ready() {
	w.show()
	if w.later != "" {
		w.toast(w.later)
		w.later = ""
	}
}

func (w *window) render(v view) { w.run("render", v) }

func (w *window) toast(text string) {
	if !w.loaded {
		w.later = text
		return
	}
	w.run("toast", text)
}

// run calls a function of the page. Names and texts from other devices can be
// in the data, which is why it goes there as JSON, and Go's cannot end a script.
func (w *window) run(name string, data any) {
	b, err := json.Marshal(data)
	if err != nil || w.browser == nil || !w.loaded {
		return
	}
	w.browser.Eval("window.GoShare?." + name + "(" + string(b) + ")")
}

// received is a message from the page. Windows must not be kept waiting in
// here, least of all by a dialog, so the work comes after.
func (w *window) received(message string, _ *edge.ICoreWebView2, args *edge.ICoreWebView2WebMessageReceivedEventArgs) {
	var r request
	if err := json.Unmarshal([]byte(message), &r); err != nil {
		return
	}
	var paths []string
	if r.Do == "drop" {
		paths = droppedPaths(args)
	}
	w.app.do(func() {
		if w.app.win == w {
			w.app.asked(r, paths)
		}
	})
}

// droppedPaths reads where the files are that were dropped on the page.
func droppedPaths(args *edge.ICoreWebView2WebMessageReceivedEventArgs) []string {
	list, err := args.GetAdditionalObjects()
	if err != nil || list == nil {
		return nil
	}
	defer list.Release()
	n, err := list.GetCount()
	if err != nil {
		return nil
	}
	var paths []string
	for i := range n {
		item, err := list.GetValueAtIndex(i)
		if err != nil || item == nil {
			continue
		}
		f := (*edge.ICoreWebView2File)(unsafe.Pointer(item))
		if p, err := f.GetPath(); err == nil && p != "" {
			paths = append(paths, p)
		}
		f.Release()
	}
	return paths
}
