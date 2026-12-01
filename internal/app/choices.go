package app

import (
	"fmt"
	"strings"

	"github.com/blockdev2/mullsocks/internal/config"
	"github.com/blockdev2/mullsocks/internal/mullvad"
	"github.com/blockdev2/mullsocks/internal/ui"
)

// Choice is one selectable exit: a country, a city or a single server.
type Choice struct {
	Value string // what goes into the config ("de", "de-fra", "de-fra-wg-socks5-001")
	Label string // human description, also searched by filters
	Kind  string // config.ExitCountry / ExitCity / ExitServer
	// Lat, Lon locate a server (zero for countries, cities and the relay).
	Lat, Lon float64
}

// BuildChoices groups relays: countries first, then cities, then servers.
func BuildChoices(relays []mullvad.Relay) []Choice {
	type group struct {
		name  string
		count int
	}
	var countries, cities []string
	cc, ci := map[string]*group{}, map[string]*group{}
	for _, r := range relays {
		if cc[r.Country] == nil {
			cc[r.Country] = &group{name: r.CountryName}
			countries = append(countries, r.Country)
		}
		cc[r.Country].count++
		key := r.Country + "-" + r.City
		if ci[key] == nil {
			ci[key] = &group{name: r.CityName + ", " + r.CountryName}
			cities = append(cities, key)
		}
		ci[key].count++
	}
	out := []Choice{{Value: config.DefaultServer, Label: "connected relay (changes when Mullvad switches)", Kind: config.ExitServer}}
	for _, k := range countries {
		out = append(out, Choice{Value: k, Label: fmt.Sprintf("%s · any server (%d)", cc[k].name, cc[k].count), Kind: config.ExitCountry})
	}
	for _, k := range cities {
		out = append(out, Choice{Value: k, Label: fmt.Sprintf("%s · any server (%d)", ci[k].name, ci[k].count), Kind: config.ExitCity})
	}
	for _, r := range relays {
		out = append(out, Choice{Value: r.Socks, Label: r.CityName + ", " + r.CountryName, Kind: config.ExitServer, Lat: r.Lat, Lon: r.Lon})
	}
	return out
}

func ExitChoices() ([]Choice, error) {
	rs, err := mullvad.Relays()
	if err != nil {
		return nil, err
	}
	return BuildChoices(rs), nil
}

// Matches reports whether a filter query matches a choice (value or label).
func (c Choice) Matches(q string) bool {
	q = strings.ToLower(strings.TrimSpace(q))
	return q == "" || strings.Contains(c.Value, q) || strings.Contains(strings.ToLower(c.Label), q)
}

// Countries is the `countries` command: countries and cities usable as --exit.
func Countries(filter string) error {
	cs, err := ExitChoices()
	if err != nil {
		return err
	}
	n := 0
	for _, c := range cs {
		if c.Kind == config.ExitServer || !c.Matches(filter) {
			continue
		}
		indent := ""
		if c.Kind == config.ExitCity {
			indent = "  "
		}
		ui.Plain("%-10s %s", indent+c.Value, c.Label)
		n++
	}
	ui.Info("%s", ui.Dim(fmt.Sprintf("%d match(es). Use: mullsocks app add <exe> --exit de   (or de-fra, or a server)", n)))
	return nil
}
