package desktop

import (
	"encoding/xml"
	"testing"
)

func TestToast(t *testing.T) {
	title := `Budi's "phone" <b> & 😀`
	text := toast("secret", "7", Note{Title: title, Body: "a.jpg · 2 MB\nPIN 1234", Urgent: true,
		Buttons: []Button{{"decline", "Decline"}, {"accept", "Accept"}}})
	var got struct {
		Launch   string   `xml:"launch,attr"`
		Scenario string   `xml:"scenario,attr"`
		Text     []string `xml:"visual>binding>text"`
		Actions  []struct {
			Content   string `xml:"content,attr"`
			Arguments string `xml:"arguments,attr"`
		} `xml:"actions>action"`
	}
	if err := xml.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("%v in %s", err, text)
	}
	if len(got.Text) != 2 || got.Text[0] != title || got.Scenario != "reminder" || len(got.Actions) != 2 {
		t.Fatalf("%+v", got)
	}
	for _, r := range text {
		if r > 0xFFFF {
			t.Error("the bindings would cut this off")
		}
	}
	if key, action, ok := parseLink("secret", got.Actions[1].Arguments); !ok || key != "7" || action != "accept" {
		t.Errorf("%q, %q, %v", key, action, ok)
	}
	if key, action, ok := parseLink("secret", got.Launch); !ok || key != "7" || action != "default" {
		t.Errorf("%q, %q, %v", key, action, ok)
	}
	for _, other := range []string{"goshare:guess/accept/7", "goshare:accept/7", "goshare:", "https://azvya.dev", "", "goshare:/accept/7"} {
		if _, _, ok := parseLink("secret", other); ok {
			t.Errorf("took %q", other)
		}
	}
}
