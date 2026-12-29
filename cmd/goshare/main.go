// Command goshare shares files with phones and computers nearby, over the same
// protocol as Android's Quick Share.
package main

import (
	"log/slog"
	"os"

	"github.com/azvyae/goshare/internal/config"
	"github.com/azvyae/goshare/internal/ui"
)

const usage = `Usage: goshare [--background] [FILE...]

Without files, GoShare opens its window. With files or folders, it goes
straight to choosing the device to send them to.

  --background  start without a window, ready to receive
  --verbose     log what happens underneath
  --version     print the version
`

func main() {
	level := slog.LevelInfo
	background := false
	args := os.Args[:1]
	for i, a := range os.Args[1:] {
		switch a {
		case "--background":
			background = true
			continue
		case "--verbose":
			level = slog.LevelDebug
			continue
		case "--version":
			say("GoShare " + ui.Version)
			return
		case "--help", "-h":
			say(usage)
			return
		case "--":
			args = append(args, os.Args[i+1:]...)
		default:
			args = append(args, a)
			continue
		}
		break
	}
	out, level := logTo(level)
	log := slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: level}))
	store, err := config.Open()
	if store == nil {
		log.Error("cannot find the settings folder", "err", err)
		os.Exit(1)
	}
	if err != nil {
		log.Warn("the settings file is damaged, using the defaults", "err", err)
	}
	os.Exit(ui.Run(args, background, store, log))
}
