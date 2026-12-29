package nearby

import "strings"

// windowsName replaces what Windows has a meaning of its own for: characters
// such as the colon, which writes into a hidden part of another file, dots and
// spaces at the end, which it drops, and names like CON and COM1, which are
// devices with or without an extension.
func windowsName(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimRight(name, ". ")
	stem, _, _ := strings.Cut(name, ".")
	stem = strings.ToUpper(strings.TrimRight(stem, " "))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return "_" + name
	}
	if port, ok := strings.CutPrefix(stem, "COM"); ok && isPortNumber(port) {
		return "_" + name
	}
	if port, ok := strings.CutPrefix(stem, "LPT"); ok && isPortNumber(port) {
		return "_" + name
	}
	return name
}

// isPortNumber includes the raised digits, which Windows takes for digits here.
func isPortNumber(s string) bool {
	return len(s) == 1 && s[0] >= '0' && s[0] <= '9' || s == "¹" || s == "²" || s == "³"
}
