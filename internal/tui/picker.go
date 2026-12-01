package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/blockdev2/mullsocks/internal/app"
	"github.com/blockdev2/mullsocks/internal/config"
)

// picker chooses an exit in two steps: a country on the left, then "any
// server", a city or one server on the right. Typing filters both columns.
type picker struct {
	target string // app name, sysTarget, or "" for the add form
	input  textinput.Model
	all    []app.Choice
	loaded bool
	col    int // 0 = countries, 1 = options of the selected country
	ci, ri int // cursor in each column
}

// country is one left-column entry.
type country struct {
	Code, Name string
	Count      int
}

const relayCode = "relay" // pseudo-country: the relay Mullvad is connected to

func newPicker(target string, all []app.Choice, current string) picker {
	p := picker{target: target, input: newInput("type a country, city or server", 40)}
	if len(all) > 0 {
		p.setItems(all)
		p.focusOn(current)
	}
	return p
}

func (p *picker) setItems(l []app.Choice) {
	p.all, p.loaded = l, true
	p.ci, p.ri = 0, 0
}

// focusOn moves the cursors to the current exit, so the picker opens where
// the program already is.
func (p *picker) focusOn(exit string) {
	code := relayCode
	if exit != "" && exit != config.DefaultServer {
		code, _, _ = strings.Cut(exit, "-")
	}
	for i, c := range p.countries() {
		if c.Code == code {
			p.ci = i
		}
	}
	for i, o := range p.options() {
		if o.Value == exit {
			p.ri = i
		}
	}
}

func countryName(c app.Choice) string {
	name, _, _ := strings.Cut(c.Label, " · ")
	return name
}

func (p picker) query() string { return strings.ToLower(strings.TrimSpace(p.input.Value())) }

// children are the cities and servers of a country code.
func (p picker) children(code string) []app.Choice {
	var out []app.Choice
	for _, c := range p.all {
		if c.Kind != config.ExitCountry && strings.HasPrefix(c.Value, code+"-") {
			out = append(out, c)
		}
	}
	return out
}

func (p picker) countries() []country {
	q := p.query()
	var out []country
	if q == "" || strings.Contains("connected relay", q) {
		out = append(out, country{relayCode, "Connected relay", 1})
	}
	for _, c := range p.all {
		if c.Kind != config.ExitCountry {
			continue
		}
		hit := q == "" || c.Matches(q)
		if !hit {
			for _, ch := range p.children(c.Value) {
				if ch.Matches(q) {
					hit = true
					break
				}
			}
		}
		if hit {
			out = append(out, country{c.Value, countryName(c), len(p.children(c.Value)) - countCities(p.children(c.Value))})
		}
	}
	return out
}

func countCities(l []app.Choice) (n int) {
	for _, c := range l {
		if c.Kind == config.ExitCity {
			n++
		}
	}
	return
}

func (p picker) selected() (country, bool) {
	cs := p.countries()
	if p.ci >= 0 && p.ci < len(cs) {
		return cs[p.ci], true
	}
	return country{}, false
}

// options are the right column for the selected country: any server in the
// country first, then each city, then single servers.
func (p picker) options() []app.Choice {
	c, ok := p.selected()
	if !ok {
		return nil
	}
	if c.Code == relayCode {
		return []app.Choice{{Value: config.DefaultServer, Label: "Whichever relay Mullvad is connected to (changes when it switches)", Kind: config.ExitServer}}
	}
	out := []app.Choice{{Value: c.Code, Label: "Any server in " + c.Name, Kind: config.ExitCountry}}
	q := p.query()
	countryHit := false
	for _, x := range p.all {
		if x.Value == c.Code && x.Matches(q) {
			countryHit = true
		}
	}
	var cities, servers []app.Choice
	for _, ch := range p.children(c.Code) {
		if q != "" && !countryHit && !ch.Matches(q) {
			continue
		}
		if ch.Kind == config.ExitCity {
			cities = append(cities, ch)
		} else {
			servers = append(servers, ch)
		}
	}
	return append(append(out, cities...), servers...)
}

func (m Model) pickerBack() Model {
	if m.picker.target == "" {
		m.mode = modeAdd
	} else {
		m.mode = modeMain
	}
	return m
}

// choose applies option i of the right column.
func (m Model) choose(i int) (tea.Model, tea.Cmd) {
	opts := m.picker.options()
	if i < 0 || i >= len(opts) {
		return m, nil
	}
	value, target := opts[i].Value, m.picker.target
	m = m.pickerBack()
	if target == "" {
		m.form.inputs[fExit].SetValue(value)
		m.form.field = fMethod
		return m, m.form.focusCmd()
	}
	return m, m.setExit(target, value)
}

func (m Model) updatePicker(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := &m.picker
	switch k.String() {
	case "esc":
		if p.col == 1 {
			p.col = 0
			return m, nil
		}
		return m.pickerBack(), nil
	case "up":
		if p.col == 0 && p.ci > 0 {
			p.ci, p.ri = p.ci-1, 0
		} else if p.col == 1 && p.ri > 0 {
			p.ri--
		}
		return m, nil
	case "down":
		if p.col == 0 && p.ci < len(p.countries())-1 {
			p.ci, p.ri = p.ci+1, 0
		} else if p.col == 1 && p.ri < len(p.options())-1 {
			p.ri++
		}
		return m, nil
	case "right", "tab":
		p.col = 1
		return m, nil
	case "left", "shift+tab":
		p.col = 0
		return m, nil
	case "enter":
		if p.col == 0 {
			p.col, p.ri = 1, 0
			return m, nil
		}
		return m.choose(p.ri)
	}
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(k)
	p.ci, p.ri, p.col = 0, 0, 0
	if len(p.countries()) > 1 && p.query() != "" && p.countries()[0].Code == relayCode {
		p.ci = 1 // skip the pseudo entry when the user is searching for a place
	}
	return m, cmd
}
