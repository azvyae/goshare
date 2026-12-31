package wificard

import (
	"strings"
	"testing"
)

func TestCards(t *testing.T) {
	for in, want := range map[string]struct {
		id     string
		chance Chance
		say    string
	}{
		`PCI\VEN_10EC&DEV_C852&SUBSYS_17AA88F1&REV_01\4&2C1F4BD3&0&00E0`: {"10ec:c852", Proven, "can do it"},
		`PCI\VEN_14C3&DEV_0616&SUBSYS_00000000&REV_00\3`:                 {"14c3:0616", Maybe, "may be able to"},
		`PCI\VEN_8086&DEV_51F1&SUBSYS_00948086&REV_01\3&11583659&0&A3`:   {"8086:51f1", NoWay, "needs a driver"},
		`PCI\VEN_168C&DEV_003E&SUBSYS_00000000&REV_32\4`:                 {"168c:003e", None, "not one that is known"},
	} {
		vendor, device, ok := parseInstance(in)
		c := Card{Name: "Card", Vendor: vendor, Device: device}
		if !ok || c.ID() != want.id || c.Chance() != want.chance {
			t.Errorf("%s: %s, chance %d", in, c.ID(), c.Chance())
		}
		if say := Say([]Card{{Name: "Other"}, c}); want.chance > None && !strings.Contains(say, want.say) {
			t.Errorf("%s: %s", in, say)
		}
	}
	for _, junk := range []string{"", `PCI\VEN_10EC`, `USB\VID_0BDA&PID_8812\1`, `PCI\VEN_10EC&XXX_C852`} {
		if _, _, ok := parseInstance(junk); ok {
			t.Errorf("read %q", junk)
		}
	}
	if !strings.Contains(Say(nil), "this computer has none") {
		t.Error(Say(nil))
	}
}
