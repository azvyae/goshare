// Package desktop connects to the rest of the desktop: notifications, the tray
// icon and starting at login. It uses only D-Bus and files, so it works on any
// Linux desktop that follows the freedesktop.org standards.
package desktop

import (
	"html"
	"log/slog"
	"sync"

	"github.com/godbus/dbus/v5"
)

// AppID names the app everywhere: the bus, the .desktop file and the icons.
const AppID = "dev.azvya.GoShare"

const (
	notifyName = "org.freedesktop.Notifications"
	notifyPath = "/org/freedesktop/Notifications"
)

// Button is an action on a notification.
type Button struct{ Action, Label string }

// Note is a notification.
type Note struct {
	Title   string
	Body    string
	Buttons []Button
	Urgent  bool // stays until answered
}

// Notifier shows notifications. A note with the same key replaces the one
// before it.
type Notifier struct {
	log  *slog.Logger
	conn *dbus.Conn
	// onAction gets the key and action of a clicked note; "default" is a click
	// on the note itself. The token lets a window come to the front.
	onAction func(key, action, token string)

	mu     sync.Mutex
	ids    map[string]uint32
	tokens map[uint32]string
}

func NewNotifier(log *slog.Logger, onAction func(key, action, token string)) (*Notifier, error) {
	conn, err := dbus.ConnectSessionBus(dbus.WithSignalHandler(dbus.NewSequentialSignalHandler()))
	if err != nil {
		return nil, err
	}
	if err := conn.AddMatchSignal(dbus.WithMatchInterface(notifyName), dbus.WithMatchObjectPath(notifyPath)); err != nil {
		conn.Close()
		return nil, err
	}
	n := &Notifier{log: log, conn: conn, onAction: onAction, ids: make(map[string]uint32), tokens: make(map[uint32]string)}
	signals := make(chan *dbus.Signal, 16)
	conn.Signal(signals)
	go n.listen(signals)
	return n, nil
}

func (n *Notifier) Show(key string, note Note) {
	n.mu.Lock()
	defer n.mu.Unlock()
	actions := []string{"default", "Open"}
	for _, b := range note.Buttons {
		actions = append(actions, b.Action, b.Label)
	}
	hints := map[string]dbus.Variant{
		"desktop-entry": dbus.MakeVariant(AppID),
		"category":      dbus.MakeVariant("transfer"),
	}
	if note.Urgent {
		hints["urgency"] = dbus.MakeVariant(byte(2))
	}
	var id uint32
	err := n.conn.Object(notifyName, notifyPath).Call(notifyName+".Notify", 0,
		"GoShare", n.ids[key], AppID, note.Title, html.EscapeString(note.Body), actions, hints, int32(-1)).Store(&id)
	if err != nil {
		n.log.Warn("cannot show a notification", "err", err)
		return
	}
	n.ids[key] = id
}

// Close takes a note away once it no longer applies.
func (n *Notifier) Close(key string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if id, ok := n.ids[key]; ok {
		delete(n.ids, key)
		n.conn.Object(notifyName, notifyPath).Go(notifyName+".CloseNotification", dbus.FlagNoReplyExpected, nil, id)
	}
}

func (n *Notifier) listen(signals <-chan *dbus.Signal) {
	for s := range signals {
		if len(s.Body) < 2 {
			continue
		}
		id, _ := s.Body[0].(uint32)
		n.mu.Lock()
		key, ours := "", false
		for k, v := range n.ids {
			if v == id {
				key, ours = k, true
			}
		}
		if !ours { // every app's notifications come by here
			n.mu.Unlock()
			continue
		}
		switch s.Name {
		case notifyName + ".ActivationToken":
			n.tokens[id], _ = s.Body[1].(string)
			n.mu.Unlock()
		case notifyName + ".ActionInvoked":
			action, _ := s.Body[1].(string)
			token := n.tokens[id]
			delete(n.tokens, id)
			n.mu.Unlock()
			n.onAction(key, action, token)
		case notifyName + ".NotificationClosed":
			delete(n.ids, key)
			delete(n.tokens, id)
			n.mu.Unlock()
		default:
			n.mu.Unlock()
		}
	}
}
