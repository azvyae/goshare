package config

import "golang.org/x/sys/windows"

// prettyName is empty: Windows has only the one name.
func prettyName() string { return "" }

// downloads is the folder Windows has for them, which the user can move.
func downloads() string {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return ""
	}
	return dir
}
