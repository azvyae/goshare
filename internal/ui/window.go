package ui

import (
	"path/filepath"
	"slices"
	"strconv"
	"unsafe"

	"codeberg.org/puregotk/puregotk/v4/adw"
	"codeberg.org/puregotk/puregotk/v4/gdk"
	"codeberg.org/puregotk/puregotk/v4/gio"
	"codeberg.org/puregotk/puregotk/v4/glib"
	"codeberg.org/puregotk/puregotk/v4/gobject"
	"codeberg.org/puregotk/puregotk/v4/gtk"
	"codeberg.org/puregotk/puregotk/v4/pango"
	"github.com/azvyae/goshare/internal/airdrop"
	"github.com/azvyae/goshare/internal/ble"
	"github.com/azvyae/goshare/internal/config"
	"github.com/azvyae/goshare/internal/desktop"
	"github.com/azvyae/goshare/internal/engine"
	"github.com/azvyae/goshare/internal/nearby"
)

// The choices of the visibility row, in order.
const (
	choiceVisible = iota
	choiceAWhile
	choiceHidden
)

// guideAirDrop explains what AirDrop needs on this side.
const guideAirDrop = "https://goshare.azvya.dev/en/airdrop-for-linux"

// notified is the raw form of a "notify::property" callback, the only one the
// bindings take for a single property.
type notified = func(object, property, data uintptr)

type windowHandlers struct {
	visibility notified
	airDrop    notified
	active     notified
	drop       func(gtk.DropTarget, uintptr, float64, float64) bool
	popped     func(adw.NavigationView, uintptr)
	filesDone  gio.AsyncReadyCallback
	folderDone gio.AsyncReadyCallback
	textDone   func(adw.AlertDialog, string)
	renamed    func(adw.EntryRow)
	folder     func(gtk.Button)
	autostart  notified
}

type window struct {
	*adw.ApplicationWindow
	app    *app
	toasts *adw.ToastOverlay
	nav    *adw.NavigationView

	// Main page.
	banner     *adw.Banner
	visible    *adw.ComboRow
	updating   bool // these rows are being changed by us
	airDrop    *adw.SwitchRow
	noAirDrop  *adw.ActionRow // in its place without a radio service
	list       *gtk.ListBox
	listHeader *gtk.Box
	rows       map[int]*transferRow

	// Send page.
	sendBanner *adw.Banner
	content    *adw.ActionRow
	icon       *gtk.Image
	devices    *gtk.ListBox
	looking    *adw.ActionRow
	offer      *gtk.ListBox // to look for Apple devices as well
	offerRow   *adw.ActionRow

	// Open dialogs.
	files  *gtk.FileDialog
	text   *gtk.TextView
	folder *adw.ActionRow
	login  *adw.SwitchRow
}

func newWindow(a *app) *window {
	w := &window{
		ApplicationWindow: adw.NewApplicationWindow(&a.Application.Application),
		app:               a,
		rows:              make(map[int]*transferRow),
	}
	w.SetTitle("GoShare")
	w.SetDefaultSize(460, 640)
	w.SetSizeRequest(340, 420)
	w.SetHideOnClose(true) // receiving goes on in the background

	h := &a.h.window
	h.visibility = func(_, _, _ uintptr) { w.visibilityChosen() }
	h.airDrop = func(_, _, _ uintptr) {
		if !w.updating {
			a.engine.SetAirDrop(w.airDrop.GetActive())
		}
	}
	h.active = func(_, _, _ uintptr) { a.windowFocused() }
	h.drop = func(_ gtk.DropTarget, value uintptr, _, _ float64) bool {
		paths := droppedPaths(value)
		a.pick(paths)
		return len(paths) > 0
	}
	h.popped = func(adw.NavigationView, uintptr) { a.engine.Look(false) }
	h.filesDone = func(_, result, _ uintptr) { w.filesChosen(&gio.AsyncResultBase{Ptr: result}) }
	h.folderDone = func(_, result, _ uintptr) { w.folderChosen(&gio.AsyncResultBase{Ptr: result}) }
	h.textDone = func(_ adw.AlertDialog, response string) { w.textEntered(response) }
	h.renamed = func(row adw.EntryRow) {
		if err := a.engine.Rename(row.GetText()); err != nil {
			w.toast("Cannot save the name: " + err.Error())
		}
		w.showStatus()
	}
	h.folder = func(gtk.Button) { w.chooseFolder() }
	h.autostart = func(_, _, _ uintptr) {
		if err := desktop.SetStartAtLogin(w.login.GetActive()); err != nil {
			w.toast("Cannot change starting at login: " + err.Error())
		}
	}

	w.nav = adw.NewNavigationView()
	w.nav.Add(w.mainPage())
	w.nav.Add(w.sendPage())
	w.nav.ConnectPopped(&h.popped)
	w.toasts = adw.NewToastOverlay()
	w.toasts.SetChild(&w.nav.Widget)
	w.SetContent(&w.toasts.Widget)

	drop := gtk.NewDropTarget(gdk.FileListGLibType(), gdk.ActionCopyValue)
	drop.ConnectDrop(&h.drop)
	w.toasts.AddController(&drop.EventController)
	gobject.SignalConnect(w.GoPointer(), "notify::is-active", glib.NewCallback(&h.active))
	return w
}

// page wraps content in a header bar, a scroller and a readable width.
func page(tag, title string, banner *adw.Banner, content *gtk.Box) (*adw.NavigationPage, *adw.HeaderBar) {
	content.SetMarginTop(12)
	content.SetMarginBottom(24)
	content.SetMarginStart(12)
	content.SetMarginEnd(12)
	clamp := adw.NewClamp()
	clamp.SetMaximumSize(560)
	clamp.SetChild(&content.Widget)
	scroll := gtk.NewScrolledWindow()
	scroll.SetPolicy(gtk.PolicyNeverValue, gtk.PolicyAutomaticValue)
	scroll.SetChild(&clamp.Widget)
	header := adw.NewHeaderBar()
	view := adw.NewToolbarView()
	view.AddTopBar(&header.Widget)
	view.AddTopBar(&banner.Widget)
	view.SetContent(&scroll.Widget)
	p := adw.NewNavigationPage(&view.Widget, title)
	p.SetTag(tag)
	return p, header
}

func boxedList() *gtk.ListBox {
	l := gtk.NewListBox()
	l.SetSelectionMode(gtk.SelectionNoneValue)
	l.AddCssClass("boxed-list")
	return l
}

func heading(text string) *gtk.Label {
	l := gtk.NewLabel(text)
	l.AddCssClass("heading")
	l.SetXalign(0)
	l.SetHexpand(true)
	return l
}

func (w *window) mainPage() *adw.NavigationPage {
	box := gtk.NewBox(gtk.OrientationVerticalValue, 24)

	w.visible = adw.NewComboRow()
	w.visible.SetUseMarkup(false) // the title is a name the user chose
	w.visible.SetSubtitleLines(2)
	w.visible.SetModel(gtk.NewStringList([]string{"Visible", "For 10 minutes", "Hidden"}))
	device := gtk.NewImageFromIconName("computer-symbolic")
	w.visible.AddPrefix(&device.Widget)
	gobject.SignalConnect(w.visible.GoPointer(), "notify::selected", glib.NewCallback(&w.app.h.window.visibility))
	self := boxedList()
	self.Append(&w.visible.Widget)

	w.airDrop = adw.NewSwitchRow()
	w.airDrop.SetTitle("AirDrop")
	w.airDrop.SetUseMarkup(false) // the subtitle can be Owly's
	w.airDrop.SetSubtitleLines(4)
	w.airDrop.AddPrefix(&gtk.NewImageFromIconName("network-wireless-symbolic").Widget)
	gobject.SignalConnect(w.airDrop.GoPointer(), "notify::active", glib.NewCallback(&w.app.h.window.airDrop))
	self.Append(&w.airDrop.Widget)
	w.noAirDrop = adw.NewActionRow()
	w.noAirDrop.SetTitle("AirDrop")
	w.noAirDrop.SetSubtitleLines(2)
	w.noAirDrop.AddPrefix(&gtk.NewImageFromIconName("network-wireless-symbolic").Widget)
	w.noAirDrop.AddSuffix(&gtk.NewImageFromIconName("adw-external-link-symbolic").Widget)
	w.noAirDrop.SetActivatable(true)
	w.noAirDrop.SetActionName("app.airdrop-guide")
	self.Append(&w.noAirDrop.Widget)
	box.Append(&self.Widget)

	// The whole window takes dropped files; this says so.
	send := gtk.NewBox(gtk.OrientationVerticalValue, 12)
	send.AddCssClass("card")
	icon := gtk.NewImageFromIconName("document-send-symbolic")
	icon.SetPixelSize(32)
	icon.SetMarginTop(24)
	icon.AddCssClass("dim-label")
	send.Append(&icon.Widget)
	hint := gtk.NewLabel("Drop files here to send them")
	hint.SetWrap(true)
	send.Append(&hint.Widget)
	row := gtk.NewBox(gtk.OrientationHorizontalValue, 12)
	row.SetHalign(gtk.AlignCenterValue)
	row.SetMarginBottom(24)
	files := gtk.NewButtonWithLabel("Choose Files…")
	files.AddCssClass("suggested-action")
	files.AddCssClass("pill")
	files.SetActionName("app.choose-files")
	text := gtk.NewButtonWithLabel("Send Text…")
	text.AddCssClass("pill")
	text.SetActionName("app.send-text")
	row.Append(&files.Widget)
	row.Append(&text.Widget)
	send.Append(&row.Widget)
	box.Append(&send.Widget)

	w.listHeader = gtk.NewBox(gtk.OrientationVerticalValue, 12)
	top := gtk.NewBox(gtk.OrientationHorizontalValue, 6)
	top.Append(&heading("Transfers").Widget)
	clear := gtk.NewButtonWithLabel("Clear")
	clear.AddCssClass("flat")
	clear.SetActionName("app.clear")
	top.Append(&clear.Widget)
	w.listHeader.Append(&top.Widget)
	w.list = boxedList()
	w.listHeader.Append(&w.list.Widget)
	w.listHeader.SetVisible(false)
	box.Append(&w.listHeader.Widget)

	w.banner = adw.NewBanner("")
	w.banner.SetUseMarkup(false)
	p, header := page("main", "GoShare", w.banner, box)

	menu := gio.NewMenu()
	menu.Append("Preferences", "app.preferences")
	menu.Append("About GoShare", "app.about")
	menu.Append("Quit", "app.quit")
	button := gtk.NewMenuButton()
	button.SetIconName("open-menu-symbolic")
	button.SetTooltipText("Main Menu")
	button.SetMenuModel(&menu.MenuModel)
	header.PackEnd(&button.Widget)
	return p
}

func (w *window) sendPage() *adw.NavigationPage {
	box := gtk.NewBox(gtk.OrientationVerticalValue, 24)

	w.content = adw.NewActionRow()
	w.content.SetUseMarkup(false)
	w.content.SetTitleLines(1)
	w.content.SetSubtitleLines(2)
	w.icon = gtk.NewImageFromIconName("text-x-generic-symbolic")
	w.content.AddPrefix(&w.icon.Widget)
	sending := boxedList()
	sending.Append(&w.content.Widget)
	box.Append(&sending.Widget)

	near := gtk.NewBox(gtk.OrientationVerticalValue, 12)
	near.Append(&heading("Send to").Widget)
	w.devices = boxedList()
	near.Append(&w.devices.Widget)
	w.offer = boxedList()
	w.offerRow = adw.NewActionRow()
	w.offerRow.SetTitle("Look for iPhone, iPad and Mac Too")
	w.offerRow.SetSubtitleLines(2)
	w.offerRow.AddPrefix(&gtk.NewImageFromIconName("network-wireless-symbolic").Widget)
	w.offerRow.SetActivatable(true)
	w.offerRow.SetActionName("app.airdrop-on")
	w.offer.Append(&w.offerRow.Widget)
	near.Append(&w.offer.Widget)
	box.Append(&near.Widget)

	w.looking = adw.NewActionRow()
	w.looking.SetTitle("Looking for devices…")
	w.looking.SetSubtitleLines(4)
	spinner := adw.NewSpinner()
	w.looking.AddPrefix(&spinner.Widget)

	w.sendBanner = adw.NewBanner("Bluetooth is off, so some phones may not show up")
	p, _ := page("send", "Send", w.sendBanner, box)
	return p
}

// refresh fills a new window with what the app already knows.
func (w *window) refresh() {
	w.showStatus()
	ids := make([]int, 0, len(w.app.transfers))
	for id := range w.app.transfers {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		w.showTransfer(w.app.transfers[id])
	}
}

func (w *window) toast(text string) {
	t := adw.NewToast(text)
	t.SetUseMarkup(false)
	w.toasts.AddToast(t)
}

func (w *window) showStatus() {
	s := w.app.status
	w.visible.SetTitle(w.app.store.Get().DeviceName())
	w.visible.SetSubtitle(visibility(s))
	choice := uint32(choiceHidden)
	switch {
	case s.Visible && s.Until.IsZero():
		choice = choiceVisible
	case s.Visible:
		choice = choiceAWhile
	}
	air := s.AirDrop
	w.updating = true
	w.visible.SetSelected(choice)
	w.airDrop.SetActive(air.State == airdrop.Starting || air.State == airdrop.On)
	w.updating = false
	w.airDrop.SetSubtitle(airDrop(air))
	w.airDrop.SetSensitive(air.State >= airdrop.Off && air.State != airdrop.Stopping)
	w.airDrop.SetVisible(air.State >= airdrop.Unsupported)
	w.noAirDrop.SetSubtitle(airDrop(air))
	w.noAirDrop.SetVisible(air.State == airdrop.Missing)
	w.offer.SetVisible(air.State == airdrop.Off || air.State == airdrop.Starting)
	w.offerRow.SetSensitive(air.State == airdrop.Off)
	w.offerRow.SetSubtitle(offerAirDrop(air))
	w.looking.SetSubtitle(howToAppear(air))
	problem := w.app.problem()
	if problem != "" {
		w.banner.SetTitle(problem)
	}
	w.banner.SetRevealed(problem != "")
	if air.State == airdrop.On {
		w.sendBanner.SetTitle("Bluetooth is off, so an iPhone will not show up")
	} else {
		w.sendBanner.SetTitle("Bluetooth is off, so some phones may not show up")
	}
	w.sendBanner.SetRevealed(s.Bluetooth == ble.StatusOff)
}

func (w *window) visibilityChosen() {
	if w.updating {
		return
	}
	var err error
	switch w.visible.GetSelected() {
	case choiceVisible:
		err = w.app.engine.SetVisible(true)
	case choiceAWhile:
		err = w.app.engine.SetVisibleForAWhile()
	case choiceHidden:
		err = w.app.engine.SetVisible(false)
	}
	if err != nil {
		w.toast("Cannot save the settings: " + err.Error())
	}
}

// transferRow is one transfer on the list. Its widgets are made once and then
// only changed: progress comes in ten times a second.
type transferRow struct {
	row      *gtk.ListBoxRow
	icon     *gtk.Image
	title    *gtk.Label
	detail   *gtk.Label
	progress *gtk.ProgressBar
	buttons  [2]*gtk.Button
	state    nearby.State
}

func (w *window) newTransferRow(t engine.Transfer) *transferRow {
	r := &transferRow{row: gtk.NewListBoxRow(), state: -1}
	r.row.SetActivatable(false)

	line := gtk.NewBox(gtk.OrientationHorizontalValue, 12)
	r.icon = gtk.NewImageFromIconName(iconFor(t.Items))
	line.Append(&r.icon.Widget)
	texts := gtk.NewBox(gtk.OrientationVerticalValue, 3)
	texts.SetHexpand(true)
	texts.SetValign(gtk.AlignCenterValue)
	r.title = gtk.NewLabel("")
	r.title.SetXalign(0)
	r.title.SetEllipsize(pango.EllipsizeMiddleValue)
	r.detail = gtk.NewLabel("")
	r.detail.SetXalign(0)
	r.detail.SetWrap(true)
	r.detail.AddCssClass("caption")
	r.detail.AddCssClass("dim-label")
	texts.Append(&r.title.Widget)
	texts.Append(&r.detail.Widget)
	line.Append(&texts.Widget)
	target := glib.NewVariantString(strconv.Itoa(t.ID))
	for i := range r.buttons {
		b := gtk.NewButton()
		b.SetValign(gtk.AlignCenterValue)
		b.SetVisible(false)
		b.SetActionTargetValue(target)
		line.Append(&b.Widget)
		r.buttons[i] = b
	}

	box := gtk.NewBox(gtk.OrientationVerticalValue, 9)
	box.SetMarginTop(12)
	box.SetMarginBottom(12)
	box.SetMarginStart(12)
	box.SetMarginEnd(12)
	box.Append(&line.Widget)
	r.progress = gtk.NewProgressBar()
	r.progress.SetVisible(false)
	box.Append(&r.progress.Widget)
	r.row.SetChild(&box.Widget)
	return r
}

func (w *window) showTransfer(t engine.Transfer) {
	r := w.rows[t.ID]
	if r == nil {
		r = w.newTransferRow(t)
		w.rows[t.ID] = r
		w.list.Prepend(&r.row.Widget)
		w.listHeader.SetVisible(true)
	}
	r.detail.SetText(detail(t))
	if t.Total > 0 {
		r.progress.SetFraction(float64(t.Done) / float64(t.Total))
	}
	if r.state == t.State {
		return
	}
	r.state = t.State
	r.title.SetText(what(t.Items))
	r.title.SetTooltipText(what(t.Items))
	r.icon.SetFromIconName(iconFor(t.Items))
	r.progress.SetVisible(t.State == nearby.Transferring)
	now := buttons(t)
	for i, b := range r.buttons {
		// Right-aligned: with one button, it is the last slot.
		j := i - (len(r.buttons) - len(now))
		b.SetVisible(j >= 0)
		if j < 0 {
			continue
		}
		b.SetLabel(now[j].label)
		b.SetActionName("app." + now[j].action)
		if now[j].suggested {
			b.AddCssClass("suggested-action")
		} else {
			b.RemoveCssClass("suggested-action")
		}
	}
}

func (w *window) removeTransfer(id int) {
	if r := w.rows[id]; r != nil {
		w.list.Remove(&r.row.Widget)
		delete(w.rows, id)
	}
	w.listHeader.SetVisible(len(w.rows) > 0)
}

// showSendPage shows what is about to be sent and starts looking for devices.
func (w *window) showSendPage() {
	p := w.app.payload
	if len(p.Files) == 0 {
		w.content.SetTitle(orElse(firstLine(p.Text), "Text"))
		w.content.SetSubtitle("")
		w.icon.SetFromIconName(iconFor([]nearby.Item{{Kind: textKind(p.Text)}}))
	} else {
		var total int64
		items := make([]nearby.Item, len(p.Files))
		for i, f := range p.Files {
			items[i] = nearby.Item{Kind: nearby.KindFile, Name: filepath.Base(f.Path)}
			total += f.Size
		}
		w.content.SetTitle(what(items))
		w.content.SetSubtitle(size(total))
		w.icon.SetFromIconName(iconFor(items))
	}
	w.app.peers = nil
	w.showPeers()
	w.app.engine.Look(true)
	if w.nav.GetVisiblePageTag() != "send" {
		w.nav.PushByTag("send")
	}
}

func (w *window) showPeers() {
	w.devices.RemoveAll()
	for _, p := range w.app.peers {
		row := adw.NewActionRow()
		row.SetUseMarkup(false) // the name comes from the other device
		row.SetTitle(p.Device.DisplayName())
		if p.Device.Name == "" {
			row.SetSubtitle(p.Addr) // something to tell unnamed ones apart
		}
		if p.AirDrop {
			row.SetSubtitle("AirDrop")
		}
		icon := gtk.NewImageFromIconName(deviceIcon(p.Device.Type))
		row.AddPrefix(&icon.Widget)
		next := gtk.NewImageFromIconName("go-next-symbolic")
		row.AddSuffix(&next.Widget)
		row.SetActivatable(true)
		row.SetActionName("app.send-to")
		row.SetActionTargetValue(glib.NewVariantString(p.Addr))
		w.devices.Append(&row.Widget)
	}
	if len(w.app.peers) == 0 {
		w.devices.Append(&w.looking.Widget)
	}
}

func (w *window) chooseFiles() {
	w.files = gtk.NewFileDialog()
	w.files.SetTitle("Choose Files to Send")
	w.files.OpenMultiple(&w.Window, nil, &w.app.h.window.filesDone, 0)
}

func (w *window) filesChosen(result gio.AsyncResult) {
	list, err := w.files.OpenMultipleFinish(result)
	if err != nil || list == nil {
		return // closed without choosing
	}
	var paths []string
	for i := range list.GetNItems() {
		if p := (&gio.FileBase{Ptr: list.GetItem(i)}).GetPath(); p != "" {
			paths = append(paths, p)
		}
	}
	w.app.pick(paths)
}

func (w *window) askText() {
	d := adw.NewAlertDialog("Send Text", "")
	d.AddResponse("cancel", "Cancel")
	d.AddResponse("next", "Next")
	d.SetResponseAppearance("next", adw.ResponseSuggestedValue)
	d.SetCloseResponse("cancel")
	w.text = gtk.NewTextView()
	w.text.SetWrapMode(gtk.WrapWordCharValue)
	w.text.SetTopMargin(9)
	w.text.SetBottomMargin(9)
	w.text.SetLeftMargin(9)
	w.text.SetRightMargin(9)
	scroll := gtk.NewScrolledWindow()
	scroll.AddCssClass("card")
	scroll.SetMinContentHeight(120)
	scroll.SetChild(&w.text.Widget)
	d.SetExtraChild(&scroll.Widget)
	d.ConnectResponse(&w.app.h.window.textDone)
	d.Present(&w.Widget)
	w.text.GrabFocus()
}

func (w *window) textEntered(response string) {
	if response != "next" || w.text == nil {
		return
	}
	var start, end gtk.TextIter
	buffer := w.text.GetBuffer()
	buffer.GetBounds(&start, &end)
	if text := buffer.GetText(&start, &end, false); text != "" {
		w.app.payload = nearby.Payload{Text: text}
		w.showSendPage()
	}
}

func (w *window) preferences() {
	settings := w.app.store.Get()
	group := adw.NewPreferencesGroup()

	name := adw.NewEntryRow()
	name.SetTitle("Name Shown to Other Devices")
	name.SetText(settings.DeviceName())
	name.SetShowApplyButton(true)
	name.ConnectApply(&w.app.h.window.renamed)
	group.Add(&name.Widget)

	w.folder = adw.NewActionRow()
	w.folder.SetUseMarkup(false)
	w.folder.SetTitle("Save Files In")
	w.folder.SetSubtitle(settings.DownloadDir())
	choose := gtk.NewButtonFromIconName("folder-open-symbolic")
	choose.SetTooltipText("Choose Folder")
	choose.SetValign(gtk.AlignCenterValue)
	choose.AddCssClass("flat")
	choose.ConnectClicked(&w.app.h.window.folder)
	w.folder.AddSuffix(&choose.Widget)
	w.folder.SetActivatableWidget(&choose.Widget)
	group.Add(&w.folder.Widget)

	w.login = adw.NewSwitchRow()
	w.login.SetTitle("Start at Login")
	w.login.SetSubtitle("Receive files without opening GoShare first")
	w.login.SetActive(desktop.StartsAtLogin())
	gobject.SignalConnect(w.login.GoPointer(), "notify::active", glib.NewCallback(&w.app.h.window.autostart))
	group.Add(&w.login.Widget)

	p := adw.NewPreferencesPage()
	p.Add(group)
	d := adw.NewPreferencesDialog()
	d.Add(p)
	d.Present(&w.Widget)
}

func (w *window) chooseFolder() {
	w.files = gtk.NewFileDialog()
	w.files.SetTitle("Choose Where to Save Files")
	w.files.SetInitialFolder(gio.FileNewForPath(w.app.store.Get().DownloadDir()))
	w.files.SelectFolder(&w.Window, nil, &w.app.h.window.folderDone, 0)
}

func (w *window) folderChosen(result gio.AsyncResult) {
	f, err := w.files.SelectFolderFinish(result)
	if err != nil || f == nil {
		return
	}
	dir := f.GetPath()
	if dir == "" {
		w.toast("Files can only be saved in a folder on this computer")
		return
	}
	if err := w.app.store.Update(func(s *config.Settings) { s.Dir = dir }); err != nil {
		w.toast("Cannot save the settings: " + err.Error())
		return
	}
	w.folder.SetSubtitle(dir)
}

func (w *window) about() {
	d := adw.NewAboutDialog()
	d.SetApplicationName("GoShare")
	d.SetApplicationIcon(desktop.AppID)
	d.SetDeveloperName("Azvya Erstevan")
	d.SetVersion(Version)
	d.SetComments("Share files with phones nearby, over Quick Share and AirDrop.")
	d.SetWebsite("https://goshare.azvya.dev")
	d.SetLicenseType(gtk.LicenseGpl30OnlyValue)
	d.AddAcknowledgementSection("Built on the work of", []string{
		"rquickshare https://github.com/Martichou/rquickshare",
		"rquickshare fork by asulwer https://github.com/asulwer/rquickshare",
		"rquickshare fork by martinalderson https://github.com/martinalderson/rquickshare",
		"NearDrop https://github.com/grishka/NearDrop",
		"Nearby Connections https://github.com/google/nearby",
		"Owly https://github.com/t4t5/owly",
	})
	d.Present(&w.Widget)
}

// droppedPaths reads the files out of a drop.
func droppedPaths(value uintptr) []string {
	list := (*gdk.FileList)(unsafe.Pointer((*gobject.Value)(unsafe.Pointer(value)).GetBoxed()))
	if list == nil {
		return nil
	}
	var paths []string
	for n := list.GetFiles(); n != nil; n = n.Next {
		if p := (&gio.FileBase{Ptr: n.Data}).GetPath(); p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}
