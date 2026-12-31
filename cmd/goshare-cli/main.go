// Command goshare-cli shares files from a terminal or a script, for machines
// without a desktop.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/azvyae/goshare/internal/airdrop"
	"github.com/azvyae/goshare/internal/config"
	"github.com/azvyae/goshare/internal/discovery"
	"github.com/azvyae/goshare/internal/engine"
	"github.com/azvyae/goshare/internal/nearby"
)

const usage = `Usage:
  goshare-cli list                         show devices nearby
  goshare-cli send [-to NAME] FILE...      send files or folders
  goshare-cli send [-to NAME] -text TEXT   send text or a link
  goshare-cli receive [-yes] [-dir DIR]    receive until stopped

Add -airdrop for iPhone, iPad and Mac, which pauses Wi-Fi on some computers.
Add -v to see what happens underneath.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage+specialUsage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "list":
		err = list(ctx, args)
	case "send":
		err = send(ctx, args)
	case "receive":
		err = receive(ctx, args)
	default:
		if special(cmd) {
			return
		}
		fmt.Fprint(os.Stderr, usage+specialUsage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "goshare-cli:", err)
		os.Exit(1)
	}
}

// flags are the ones every command has.
type flags struct{ verbose, airDrop *bool }

func commonFlags(fs *flag.FlagSet) flags {
	return flags{
		verbose: fs.Bool("v", false, "show details"),
		airDrop: fs.Bool("airdrop", false, "also share with iPhone, iPad and Mac"),
	}
}

func start(ctx context.Context, common flags, visible bool, dir string, on engine.Handlers) (*engine.Engine, error) {
	level := slog.LevelWarn
	if *common.verbose {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	user, err := config.Open()
	if err != nil {
		return nil, err
	}
	// The app's settings are read, never changed, from here.
	tmp, err := os.MkdirTemp("", "goshare-cli-")
	if err != nil {
		return nil, err
	}
	context.AfterFunc(ctx, func() { os.RemoveAll(tmp) })
	store, err := config.OpenAt(tmp + "/config.json")
	if err != nil {
		return nil, err
	}
	err = store.Update(func(s *config.Settings) {
		*s = user.Get()
		s.Port, s.Visibility = 0, config.Hidden
		if visible {
			s.Visibility = config.Visible
		}
		if dir != "" {
			s.Dir = dir
		}
	})
	if err != nil {
		return nil, err
	}
	states := make(chan airdrop.Status, 64)
	report := on.Status
	on.Status = func(s engine.Status) {
		select {
		case states <- s.AirDrop:
		default:
		}
		if report != nil {
			report(s)
		}
	}
	e := engine.New(store, log, on)
	if err := e.Start(ctx); err != nil || !*common.airDrop {
		return e, err
	}
	return e, airDrop(ctx, e, states)
}

// finish ends the engine and waits for it: Wi-Fi may have to come back.
func finish(stop func(), e *engine.Engine) {
	stop()
	if e != nil {
		e.Wait()
	}
}

// airDrop turns AirDrop on and waits until it is.
func airDrop(ctx context.Context, e *engine.Engine, states <-chan airdrop.Status) error {
	asked := false
	for {
		select {
		case s := <-states:
			switch {
			case s.State == airdrop.Missing:
				return errors.New("this copy of GoShare came without the radio service for AirDrop: https://goshare.azvya.dev/en/airdrop-for-linux")
			case s.State == airdrop.Unsupported, s.State == airdrop.Off && s.Problem != "":
				return errors.New(s.Problem)
			case s.State == airdrop.Off && !asked:
				asked = true
				if s.PausesWiFi {
					fmt.Fprintln(os.Stderr, "Wi-Fi is paused while AirDrop is on.")
				}
				e.SetAirDrop(true)
			case s.State == airdrop.On:
				return nil
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func list(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	wait := fs.Duration("wait", 8*time.Second, "how long to look")
	common := commonFlags(fs)
	fs.Parse(args)
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	seen := make(map[string]bool)
	e, err := start(ctx, common, false, "", engine.Handlers{
		Transfer: func(engine.Transfer) {},
		Peers: func(ps []discovery.Peer) {
			for _, p := range ps {
				if line := p.Device.DisplayName() + "\t" + p.Addr; !seen[line] {
					seen[line] = true
					fmt.Println(line)
				}
			}
		},
	})
	defer finish(stop, e)
	if err != nil {
		return err
	}
	e.Look(true)
	select {
	case <-time.After(*wait):
	case <-ctx.Done():
	}
	return nil
}

func send(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("send", flag.ExitOnError)
	to := fs.String("to", "", "device name, or address:port")
	text := fs.String("text", "", "text or link to send instead of files")
	wait := fs.Duration("wait", 60*time.Second, "how long to look for the device")
	common := commonFlags(fs)
	fs.Parse(args)
	payload := nearby.Payload{Text: *text}
	if *text == "" {
		files, err := nearby.CollectFiles(fs.Args())
		if err != nil {
			return err
		}
		payload.Files = files
	}

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	peers := make(chan []discovery.Peer, 16)
	updates := make(chan engine.Transfer, 256)
	e, err := start(ctx, common, false, "", engine.Handlers{
		Transfer: func(t engine.Transfer) { updates <- t },
		Peers:    func(p []discovery.Peer) { peers <- p },
	})
	defer finish(stop, e)
	if err != nil {
		return err
	}

	peer := discovery.Peer{Addr: *to, Device: nearby.Device{Name: *to}}
	if !strings.Contains(*to, ":") {
		e.Look(true)
		late := time.After(*wait)
	search:
		for {
			select {
			case ps := <-peers:
				for _, p := range ps {
					if *to == "" && len(ps) == 1 || strings.EqualFold(p.Device.Name, *to) {
						peer = p
						break search
					}
				}
				if *to == "" {
					return errors.New("several devices are nearby; choose one with -to")
				}
			case <-late:
				return errors.New("no such device nearby")
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	id := e.Send(peer, payload)
	e.Look(false)
	for t := range updates {
		if t.ID != id {
			continue
		}
		show(t)
		if t.State.Over() {
			return outcome(t)
		}
	}
	return nil
}

func receive(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("receive", flag.ExitOnError)
	yes := fs.Bool("yes", false, "accept everything without asking")
	dir := fs.String("dir", "", "where to save files")
	common := commonFlags(fs)
	fs.Parse(args)
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var e *engine.Engine
	answers := make(chan int, 16)
	e, err := start(ctx, common, true, *dir, engine.Handlers{
		Peers: func([]discovery.Peer) {},
		Status: func(s engine.Status) {
			if s.Network != nil {
				fmt.Fprintln(os.Stderr, "Devices on the network cannot find this computer:", s.Network)
			}
		},
		Transfer: func(t engine.Transfer) {
			show(t)
			if t.State == nearby.AwaitingConsent {
				answers <- t.ID
			}
			if t.State.Over() {
				if err := outcome(t); err != nil {
					fmt.Fprintln(os.Stderr, err)
				}
			}
		},
	})
	defer finish(stop, e)
	if err != nil {
		return err
	}
	fmt.Println("Ready to receive. Press Ctrl+C to stop.")
	for {
		select {
		case <-ctx.Done():
			return nil
		case id := <-answers:
			if *yes || ask() {
				e.Accept(id)
			} else {
				e.Reject(id)
			}
		}
	}
}

func ask() bool {
	fmt.Print("Accept? [y/N] ")
	var s string
	fmt.Scanln(&s)
	return strings.EqualFold(s, "y") || strings.EqualFold(s, "yes")
}

func show(t engine.Transfer) {
	who := t.Peer.DisplayName()
	switch t.State {
	case nearby.AwaitingConsent:
		if t.Direction == engine.Sending {
			fmt.Printf("Waiting for %s to accept.%s\n", who, pin(" PIN %s", t))
			return
		}
		fmt.Printf("%s wants to share%s:\n", who, pin(" (PIN %s)", t))
		for _, it := range t.Items {
			fmt.Printf("  %s (%d bytes)\n", it.Name, it.Size)
		}
	case nearby.Transferring:
		if t.Total > 0 {
			fmt.Printf("\r%3d%%", t.Done*100/t.Total)
		}
	case nearby.Finished:
		fmt.Print("\r")
		for _, it := range t.Items {
			switch {
			case t.Direction == engine.Sending:
				fmt.Println("Sent", it.Name)
			case it.Path != "":
				fmt.Println("Saved", it.Path)
			case it.Kind == nearby.KindWifi:
				fmt.Printf("Wi-Fi %s, password %s\n", it.Name, it.Password)
			default:
				fmt.Println(it.Text)
			}
		}
	}
}

// pin is empty for AirDrop, which has none.
func pin(format string, t engine.Transfer) string {
	if t.PIN == "" {
		return ""
	}
	return fmt.Sprintf(format, t.PIN)
}

func outcome(t engine.Transfer) error {
	switch t.State {
	case nearby.Finished:
		return nil
	case nearby.Failed:
		return t.Err
	}
	return fmt.Errorf("%s", t.State)
}
