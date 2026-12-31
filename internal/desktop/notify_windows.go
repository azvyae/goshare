package desktop

import (
	"crypto/rand"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/azvyae/goshare/internal/winrt/dom"
	"github.com/azvyae/goshare/internal/winrt/notifications"
	"golang.org/x/sys/windows/registry"
)

const notesGroup = "transfers"

// Notifier shows notifications. A note with the same key replaces the one
// before it. All of it belongs to the thread that made it.
type Notifier struct {
	log   *slog.Logger
	token string
	show  *notifications.ToastNotifier
	past  *notifications.ToastNotificationHistory
	shown map[string]bool
	// onAction gets the key and action of a clicked note; "default" is a click
	// on the note itself.
	onAction func(key, action string)
}

func NewNotifier(log *slog.Logger, onAction func(key, action string)) (*Notifier, error) {
	n := &Notifier{log: log, token: rand.Text(), shown: make(map[string]bool), onAction: onAction}
	if err := introduce(); err != nil {
		return nil, err
	}
	var err error
	if n.show, err = notifications.ToastNotificationManagerCreateToastNotifierWithId(AppID); err != nil {
		return nil, err
	}
	if n.past, err = notifications.ToastNotificationManagerGetHistory(); err != nil {
		return nil, err
	}
	_ = n.past.ClearWithId(AppID) // the last run's, whose buttons do nothing now
	return n, nil
}

// introduce tells Windows the name and icon to show, and what to start for our
// links.
func introduce() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	set := func(path string, values map[string]string) error {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+path, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		var errs []error
		for name, v := range values {
			errs = append(errs, k.SetStringValue(name, v))
		}
		return errors.Join(errs...)
	}
	about := map[string]string{"DisplayName": "GoShare"}
	if icon := filepath.Join(filepath.Dir(self), "goshare.png"); fileExists(icon) {
		about["IconUri"] = icon
	}
	return errors.Join(
		set(`AppUserModelId\`+AppID, about),
		set(Scheme, map[string]string{"": "URL:GoShare", "URL Protocol": ""}),
		set(Scheme+`\shell\open\command`, map[string]string{"": `"` + self + `" "%1"`}),
	)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (n *Notifier) Show(key string, note Note) {
	if err := n.try(key, note); err != nil {
		n.log.Warn("cannot show a notification", "err", err)
		return
	}
	n.shown[key] = true
}

func (n *Notifier) try(key string, note Note) error {
	doc, err := dom.NewXmlDocument()
	if err != nil {
		return err
	}
	defer doc.Release()
	if err := doc.LoadXml(toast(n.token, key, note)); err != nil {
		return err
	}
	t, err := notifications.ToastNotificationCreateToastNotification(doc)
	if err != nil {
		return err
	}
	defer t.Release()
	if err := errors.Join(t.SetTag(key), t.SetGroup(notesGroup)); err != nil {
		return err
	}
	return n.show.Show(t)
}

// Close takes a note away once it no longer applies.
func (n *Notifier) Close(key string) {
	if n.shown[key] {
		delete(n.shown, key)
		if err := n.past.RemoveGroupedTagWithId(key, notesGroup, AppID); err != nil {
			n.log.Debug("cannot take a notification away", "err", err)
		}
	}
}

// Clicked takes a link that GoShare was started with. It reports whether it
// was one of ours.
func (n *Notifier) Clicked(arg string) bool {
	key, action, ok := parseLink(n.token, arg)
	if ok {
		n.onAction(key, action)
	}
	return ok
}
