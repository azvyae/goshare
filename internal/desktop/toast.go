package desktop

import (
	"crypto/subtle"
	"fmt"
	"strings"
)

// Scheme is for links that only Windows' notifications have in them. A click
// on one starts GoShare again, which passes the link on to the copy that is
// already running.
const Scheme = "goshare"

// link names an action on a note. The token is new every time GoShare starts:
// web pages can have such links too, and must not be able to accept a file.
func link(token, action, key string) string {
	return Scheme + ":" + token + "/" + action + "/" + key
}

// IsLink reports whether an argument is such a link, valid or not.
func IsLink(arg string) bool {
	return len(arg) > len(Scheme) && strings.EqualFold(arg[:len(Scheme)+1], Scheme+":")
}

// parseLink is the way back.
func parseLink(token, arg string) (key, action string, ok bool) {
	if !IsLink(arg) {
		return "", "", false
	}
	parts := strings.Split(arg[len(Scheme)+1:], "/")
	if len(parts) != 3 || subtle.ConstantTimeCompare([]byte(parts[0]), []byte(token)) != 1 {
		return "", "", false
	}
	return parts[2], parts[1], true
}

// toast is a note the way Windows wants it.
func toast(token, key string, n Note) string {
	var b strings.Builder
	b.WriteString(`<toast activationType="protocol" launch="` + escape(link(token, "default", key)) + `"`)
	if n.Urgent && len(n.Buttons) > 0 { // only one with buttons may stay
		b.WriteString(` scenario="reminder"`)
	}
	b.WriteString(`><visual><binding template="ToastGeneric"><text>` + escape(n.Title) + `</text>`)
	if n.Body != "" {
		b.WriteString(`<text>` + escape(n.Body) + `</text>`)
	}
	b.WriteString(`</binding></visual>`)
	if len(n.Buttons) > 0 {
		b.WriteString(`<actions>`)
		for _, a := range n.Buttons {
			fmt.Fprintf(&b, `<action activationType="protocol" content="%s" arguments="%s"/>`, escape(a.Label), escape(link(token, a.Action, key)))
		}
		b.WriteString(`</actions>`)
	}
	if n.Urgent {
		b.WriteString(`<audio src="ms-winsoundevent:Notification.Default"/>`)
	} else {
		b.WriteString(`<audio silent="true"/>`)
	}
	b.WriteString(`</toast>`)
	return b.String()
}

// escape makes text safe inside XML. Characters beyond the first 65,536, such
// as emoji, become numbers: the bindings count them wrong and would cut off as
// many characters at the end.
func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n':
			b.WriteRune(r)
		case r < 0x20 || r == 0xFFFE || r == 0xFFFF: // not allowed in any form
			b.WriteRune(' ')
		case strings.ContainsRune(`<>&"'`, r) || r > 0xFFFF:
			fmt.Fprintf(&b, "&#%d;", r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
