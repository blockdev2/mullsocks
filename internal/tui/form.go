package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/blockdev2/mullsocks/internal/app"
	"github.com/blockdev2/mullsocks/internal/config"
)

// ---- add-program form ----

const (
	fPath = iota
	fName
	fExit
	fMethod
	fUDP
	fSave
	fCancel
	fCount
)

type form struct {
	inputs [3]textinput.Model // path, name, exit
	method int                // index into config.Methods
	udp    bool
	field  int
	err    string
}

func newInput(placeholder string, limit int) textinput.Model {
	t := textinput.New()
	t.Placeholder = placeholder
	t.CharLimit = limit
	t.Prompt = ""
	t.TextStyle, t.PlaceholderStyle, t.Cursor.Style = base, dim, sel
	return t
}

func newForm() form {
	f := form{}
	f.inputs[fPath] = newInput(`C:\path\program.exe  (accepts %LOCALAPPDATA% and one *)`, 400)
	f.inputs[fName] = newInput("automatic, from the file name", 32)
	f.inputs[fExit] = newInput("empty = connected relay (10.64.0.1) · Enter opens the list", 120)
	return f
}

func (f *form) focusCmd() tea.Cmd {
	for i := range f.inputs {
		f.inputs[i].Blur()
	}
	if f.field < len(f.inputs) {
		return f.inputs[f.field].Focus()
	}
	return nil
}

func (f form) flags() (string, app.AddFlags) {
	return strings.TrimSpace(f.inputs[fPath].Value()), app.AddFlags{
		Name:     strings.TrimSpace(f.inputs[fName].Value()),
		Exit:     strings.TrimSpace(f.inputs[fExit].Value()),
		Method:   config.Methods[f.method],
		AllowUDP: f.udp,
	}
}

func (m Model) updateForm(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := &m.form
	switch k.String() {
	case "esc":
		m.mode = modeMain
		return m, nil
	case "tab", "down":
		f.field = (f.field + 1) % fCount
		return m, f.focusCmd()
	case "shift+tab", "up":
		f.field = (f.field - 1 + fCount) % fCount
		return m, f.focusCmd()
	case "ctrl+s":
		return m.submitForm()
	}
	switch f.field {
	case fMethod:
		switch k.String() {
		case "left", "h":
			f.method = (f.method - 1 + len(config.Methods)) % len(config.Methods)
		case "right", "l", " ", "enter":
			f.method = (f.method + 1) % len(config.Methods)
		}
		return m, nil
	case fUDP:
		if s := k.String(); s == " " || s == "enter" || s == "left" || s == "right" {
			f.udp = !f.udp
		}
		return m, nil
	case fSave:
		if k.String() == "enter" || k.String() == " " {
			return m.submitForm()
		}
		return m, nil
	case fCancel:
		if k.String() == "enter" || k.String() == " " {
			m.mode = modeMain
		}
		return m, nil
	case fExit:
		if k.String() == "enter" {
			return m, m.openExits("", f.inputs[fExit].Value()) // "" = fill the form's exit field
		}
	default:
		if k.String() == "enter" {
			f.field++
			return m, f.focusCmd()
		}
	}
	var cmd tea.Cmd
	f.inputs[f.field], cmd = f.inputs[f.field].Update(k)
	return m, cmd
}

func (m Model) submitForm() (tea.Model, tea.Cmd) {
	path, fl := m.form.flags()
	if path == "" {
		m.form.err = "enter the program path (or just a name, with method none)"
		m.form.field = fPath
		return m, m.form.focusCmd()
	}
	m.mode = modeMain
	be := m.be
	label := fl.Name
	if label == "" {
		label = config.NameFromPath(path)
	}
	return m, m.start("Adding "+label, run("Add "+label, true, func() ([]string, error) { return be.Add(path, fl) }))
}
