//go:build !windows

package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
)

func logTo(level slog.Level) (io.Writer, slog.Level) { return os.Stderr, level }

func say(text string) { fmt.Println(strings.TrimSpace(text)) }
