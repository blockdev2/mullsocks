package mullvad

import (
	"encoding/json"
	"slices"
	"testing"
)

// Real output captured from mullvad 2026.5.
const statusJSON = `{"state":"connected","details":{"endpoint":{"address":"185.213.154.69:51820","protocol":"udp","entry_endpoint":{"address":"146.70.197.2:14763","protocol":"udp"},"tunnel_interface":"Mullvad","daita":true},"location":{"ipv4":"185.213.154.251","hostname":"se-got-wg-004"}}}
{"state":"connected"}`

func TestStatusParse(t *testing.T) {
	var s Status
	if err := json.Unmarshal(firstLine([]byte(statusJSON)), &s); err != nil {
		t.Fatal(err)
	}
	if !s.Connected() || s.Details.Location.Hostname != "se-got-wg-004" {
		t.Fatalf("%+v", s)
	}
	var got []string
	for _, ip := range s.RelayIPs() {
		got = append(got, ip.String())
	}
	if !slices.Equal(got, []string{"185.213.154.69", "146.70.197.2"}) {
		t.Fatalf("relays %v", got)
	}
}

func TestSplitTunnel(t *testing.T) {
	on, apps, _ := parseSplitTunnel("Split tunneling state: on\nExcluded applications:\n    C:\\a\\b.exe\n")
	if !on || len(apps) != 1 || apps[0] != `C:\a\b.exe` {
		t.Fatalf("%v %v", on, apps)
	}
	on, apps, _ = parseSplitTunnel("Split tunneling state: off\nExcluded applications:\n")
	if on || len(apps) != 0 {
		t.Fatal("off")
	}
}

// Layout of `mullvad relay list` (tabs, CRLF on some builds, OpenVPN rows).
const relayList = "Albania (al)\n" +
	"\tTirana (tia) @ 41.3°N, 19.8°W\n" +
	"\t\tal-tia-wg-001 (45.142.26.2, 2a04::1) - hosted by X (rented)\n" +
	"\t\tal-tia-ovpn-001 (1.2.3.4) - OpenVPN\n" +
	"\n" +
	"UK (gb)\r\n" +
	"\tLondon (lon) @ 51.5°N, 0.1°W\r\n" +
	"\t\tgb-lon-wg-301 (1.1.1.1, ::1) - hosted by Y\r\n" +
	"USA (us)\n" +
	"\tNew York, NY (nyc) @ 40.7°N\n" +
	"\t\tus-nyc-wg-601 (2.2.2.2) - z\n"

func TestRelays(t *testing.T) {
	got := parseRelays(relayList)
	want := []Relay{
		{"al-tia-wg-socks5-001", "al", "Albania", "tia", "Tirana", 41.3, 19.8},
		{"gb-lon-wg-socks5-301", "gb", "UK", "lon", "London", 51.5, 0.1},
		{"us-nyc-wg-socks5-601", "us", "USA", "nyc", "New York, NY", 0, 0}, // malformed coordinates are ignored,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
}
