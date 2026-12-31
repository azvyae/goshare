package airdrop

import (
	"context"

	"github.com/azvyae/goshare/internal/wificard"
)

// Service will turn AirDrop on and off. For now it only says how likely that
// is to work with this computer's Wi-Fi card.
type Service struct{ cfg Config }

func New(cfg Config) *Service { return &Service{cfg} }

// Set, Look and Check have nothing to do while the state is Unsupported.
func (s *Service) Set(bool)  {}
func (s *Service) Look(bool) {}
func (s *Service) Check()    {}

// Run reports about the card, and then waits until ctx ends.
func (s *Service) Run(ctx context.Context) error {
	cards, err := wificard.List()
	if err != nil {
		s.cfg.Log.Warn("cannot look for a Wi-Fi card", "err", err)
	}
	s.cfg.Log.Info("Wi-Fi card", "details", wificard.Details())
	s.cfg.OnStatus(Status{State: Unsupported, Problem: wificard.Say(cards)})
	<-ctx.Done()
	return nil
}
