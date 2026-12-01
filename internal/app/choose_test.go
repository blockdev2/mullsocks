package app

import (
	"strings"
	"testing"

	"github.com/blockdev2/mullsocks/internal/mullvad"
)

func relay(socks, country, city string) mullvad.Relay {
	return mullvad.Relay{Socks: socks, Country: country, City: city}
}

func relays() []mullvad.Relay {
	return []mullvad.Relay{
		relay("de-fra-wg-socks5-001", "de", "fra"),
		relay("de-fra-wg-socks5-002", "de", "fra"),
		relay("de-ber-wg-socks5-001", "de", "ber"),
		relay("se-got-wg-socks5-004", "se", "got"),
	}
}

func TestCandidatesByCountryAndCity(t *testing.T) {
	c := Candidates("de", "firefox", relays())
	if len(c) != 3 {
		t.Fatalf("country de: %v", c)
	}
	for _, s := range c {
		if s[:3] != "de-" {
			t.Fatalf("non-German server %s", s)
		}
	}
	if c := Candidates("de-ber", "x", relays()); len(c) != 1 || c[0] != "de-ber-wg-socks5-001" {
		t.Fatalf("city: %v", c)
	}
	if c := Candidates("jp", "x", relays()); c != nil {
		t.Fatal("unknown country must give nothing")
	}
}

func TestCandidatesStableAndSpread(t *testing.T) {
	a1, a2 := Candidates("de", "firefox", relays()), Candidates("de", "firefox", relays())
	if a1[0] != a2[0] {
		t.Fatal("same app must get the same first choice")
	}
	firsts := map[string]bool{}
	for _, app := range []string{"firefox", "discord", "docker", "chrome", "steam", "spotify"} {
		firsts[Candidates("de", app, relays())[0]] = true
	}
	if len(firsts) < 2 {
		t.Fatal("different apps should usually land on different servers")
	}
}

func TestExpectedHost(t *testing.T) {
	var st mullvad.Status
	st.Details.Location.Hostname = "se-got-wg-004"
	if h := expectedHost("de", "de-fra-wg-socks5-002", st); h != "de-fra-wg-socks5-002" {
		t.Fatal(h)
	}
	if h := expectedHost("10.64.0.1:1080", "10.64.0.1", st); h != "se-got-wg-socks5-004" {
		t.Fatal(h)
	}
	if h := expectedHost("de-fra-wg-socks5-001", "", st); h != "de-fra-wg-socks5-001" {
		t.Fatal(h)
	}
}

func TestBuildChoices(t *testing.T) {
	rs := []mullvad.Relay{
		{Socks: "de-fra-wg-socks5-001", Country: "de", CountryName: "Germany", City: "fra", CityName: "Frankfurt"},
		{Socks: "de-ber-wg-socks5-001", Country: "de", CountryName: "Germany", City: "ber", CityName: "Berlin"},
	}
	cs := BuildChoices(rs)
	var vals []string
	for _, c := range cs {
		vals = append(vals, c.Value)
	}
	want := []string{"10.64.0.1:1080", "de", "de-fra", "de-ber", "de-fra-wg-socks5-001", "de-ber-wg-socks5-001"}
	if strings.Join(vals, ",") != strings.Join(want, ",") {
		t.Fatalf("%v", vals)
	}
	if !strings.Contains(cs[1].Label, "Germany") || !strings.Contains(cs[1].Label, "(2)") {
		t.Fatalf("country label %q", cs[1].Label)
	}
	if !cs[1].Matches("germ") || cs[1].Matches("japan") {
		t.Fatal("filter on label")
	}
}
