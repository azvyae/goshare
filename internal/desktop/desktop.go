// Package desktop connects to the rest of the desktop: notifications, the tray
// icon and starting at login. On Linux it uses only D-Bus and files, so it
// works on any desktop that follows the freedesktop.org standards.
package desktop

// AppID names the app everywhere: on Linux the bus, the .desktop file and the
// icons, on Windows the notifications and the taskbar.
const AppID = "dev.azvya.GoShare"

// Button is an action on a notification.
type Button struct{ Action, Label string }

// Note is a notification.
type Note struct {
	Title   string
	Body    string
	Buttons []Button
	Urgent  bool // stays until answered
}

// MenuItem is an entry of the tray menu. One without a label is a separator.
// The token lets a window come to the front.
type MenuItem struct {
	Label   string
	Checked *bool // set for an entry with a check mark
	Do      func(token string)
}
