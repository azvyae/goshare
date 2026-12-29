package ui

import (
	"cmp"
	"slices"

	"github.com/azvyae/goshare/internal/airdrop"
	"github.com/azvyae/goshare/internal/ble"
	"github.com/azvyae/goshare/internal/discovery"
	"github.com/azvyae/goshare/internal/engine"
	"github.com/azvyae/goshare/internal/nearby"
)

// view is everything the page shows, as the page gets it. The page decides how
// it looks and nothing else.
type view struct {
	Page       string       `json:"page"` // main or send
	Name       string       `json:"name"`
	Visible    string       `json:"visible"` // yes, while or no
	Visibility string       `json:"visibility"`
	Problem    string       `json:"problem"`
	AirDrop    airDropView  `json:"airdrop"`
	Transfers  []rowView    `json:"transfers"`
	Send       sendView     `json:"send"`
	Settings   settingsView `json:"settings"`
	Version    string       `json:"version"`
}

type airDropView struct {
	Text    string `json:"text"`
	Known   bool   `json:"known"` // whether there is anything to say yet
	On      bool   `json:"on"`
	Can     bool   `json:"can"`     // be switched right now
	Details bool   `json:"details"` // about the Wi-Fi card, to copy
}

type rowView struct {
	ID       int          `json:"id"`
	Icon     string       `json:"icon"`
	Title    string       `json:"title"`
	Detail   string       `json:"detail"`
	Progress float64      `json:"progress"` // 0 to 1, or -1 for none
	Buttons  []buttonView `json:"buttons"`
}

type buttonView struct {
	Label  string `json:"label"`
	Action string `json:"action"`
	Main   bool   `json:"main"`
}

type sendView struct {
	Icon     string     `json:"icon"`
	Title    string     `json:"title"`
	Subtitle string     `json:"subtitle"`
	Problem  string     `json:"problem"`
	Offer    string     `json:"offer"` // of AirDrop, when it is off
	Hint     string     `json:"hint"`
	Peers    []peerView `json:"peers"`
}

type peerView struct {
	Addr   string `json:"addr"`
	Icon   string `json:"icon"`
	Name   string `json:"name"`
	Detail string `json:"detail"`
}

type settingsView struct {
	Folder string `json:"folder"`
	Login  bool   `json:"login"`
}

func airDropOf(s airdrop.Status) airDropView {
	return airDropView{
		Text:    airDrop(s),
		Known:   s.State >= airdrop.Unsupported,
		On:      s.State == airdrop.Starting || s.State == airdrop.On,
		Can:     s.State >= airdrop.Off && s.State != airdrop.Stopping,
		Details: s.State == airdrop.Unsupported,
	}
}

func visibleOf(s engine.Status) string {
	switch {
	case !s.Visible:
		return "no"
	case !s.Until.IsZero():
		return "while"
	}
	return "yes"
}

// rowsOf lists transfers, the newest first.
func rowsOf(transfers map[int]engine.Transfer) []rowView {
	rows := make([]rowView, 0, len(transfers))
	for id, t := range transfers {
		r := rowView{ID: id, Icon: kindOf(t.Items), Title: what(t.Items), Detail: detail(t), Progress: -1, Buttons: []buttonView{}}
		if t.State == nearby.Transferring {
			r.Progress = 0
			if t.Total > 0 {
				r.Progress = min(float64(t.Done)/float64(t.Total), 1)
			}
		}
		for _, b := range buttons(t) {
			r.Buttons = append(r.Buttons, buttonView{b.label, b.action, b.suggested})
		}
		rows = append(rows, r)
	}
	slices.SortFunc(rows, func(a, b rowView) int { return cmp.Compare(b.ID, a.ID) })
	return rows
}

func sendOf(p nearby.Payload, peers []discovery.Peer, s engine.Status) sendView {
	title, subtitle, items := about(p)
	v := sendView{Icon: kindOf(items), Title: title, Subtitle: subtitle, Hint: howToAppear(s.AirDrop), Peers: []peerView{}}
	if s.Bluetooth == ble.StatusOff {
		v.Problem = bluetoothOff(s.AirDrop)
	}
	if s.AirDrop.State == airdrop.Off || s.AirDrop.State == airdrop.Starting {
		v.Offer = offerAirDrop(s.AirDrop)
	}
	for _, p := range peers {
		pv := peerView{Addr: p.Addr, Name: p.Device.DisplayName(), Icon: "phone"}
		switch p.Device.Type {
		case nearby.DeviceTablet:
			pv.Icon = "tablet"
		case nearby.DeviceLaptop:
			pv.Icon = "laptop"
		}
		if p.Device.Name == "" {
			pv.Detail = p.Addr // something to tell unnamed ones apart
		}
		if p.AirDrop {
			pv.Detail = "AirDrop"
		}
		v.Peers = append(v.Peers, pv)
	}
	return v
}

// kindOf picks the picture for what is being shared.
func kindOf(items []nearby.Item) string {
	if len(items) == 0 {
		return "text"
	}
	switch items[0].Kind {
	case nearby.KindWifi:
		return "wifi"
	case nearby.KindURL:
		return "link"
	case nearby.KindFile:
		if len(items) > 1 {
			return "files"
		}
		return "file"
	}
	return "text"
}
