package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

// Zone ids for clickable regions; marked in view.go, resolved here.
func rowZone(i int) string   { return fmt.Sprintf("row:%d", i) }   // list rows
func ctlZone(i int) string   { return fmt.Sprintf("ctl:%d", i) }   // inspector fields/buttons
func pcZone(i int) string    { return fmt.Sprintf("pc:%d", i) }    // picker countries
func prZone(i int) string    { return fmt.Sprintf("pr:%d", i) }    // picker options
func fieldZone(i int) string { return fmt.Sprintf("field:%d", i) } // add-form fields

func (m Model) hit(id string, msg tea.MouseMsg) bool {
	return m.zones.Get(id).InBounds(msg)
}

// updateMouse maps clicks and the wheel to the same actions as the keyboard.
func (m Model) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		key := tea.KeyMsg{Type: tea.KeyDown}
		if msg.Button == tea.MouseButtonWheelUp {
			key = tea.KeyMsg{Type: tea.KeyUp}
		}
		switch m.mode {
		case modeMain:
			return m.updateMain(key)
		case modeExits:
			return m.updatePicker(key)
		case modePick:
			return m.updatePick(key)
		}
		return m, nil
	}
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return m, nil
	}
	enter := tea.KeyMsg{Type: tea.KeyEnter}

	switch m.mode {
	case modeHelp:
		m.mode = modeMain
		return m, nil

	case modeConfirm:
		switch {
		case m.hit("yes", msg):
			m.confirm.OnNo = false
			return m.updateConfirm(enter)
		case m.hit("no", msg):
			m.confirm.OnNo = true
			return m.updateConfirm(enter)
		}
		return m, nil

	case modeExits:
		for i := range m.picker.countries() {
			if m.hit(pcZone(i), msg) {
				m.picker.ci, m.picker.ri, m.picker.col = i, 0, 1
				return m, nil
			}
		}
		for i := range m.picker.options() {
			if m.hit(prZone(i), msg) {
				return m.choose(i)
			}
		}
		return m, nil

	case modePick:
		for i := 0; i < m.pickCount(); i++ {
			if m.hit(pickZone(i), msg) {
				m.pick.i = i
				return m.choosePick(i)
			}
		}
		return m, nil

	case modeAdd:
		for i := 0; i < fCount; i++ {
			if !m.hit(fieldZone(i), msg) {
				continue
			}
			m.form.field = i
			cmd := m.form.focusCmd()
			switch i {
			case fExit, fMethod, fUDP, fSave, fCancel: // clicking acts, like Enter
				return m.updateForm(enter)
			}
			return m, cmd
		}
		return m, nil
	}

	// main screen
	if m.hit("engine", msg) {
		return m.updateMain(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	}
	for i := 0; i < m.rows(); i++ {
		if m.hit(rowZone(i), msg) {
			if i == m.sel && i == m.addRowIndex() {
				return m.updateMain(enter) // a second click on "Add program" opens the form
			}
			m.selectRow(i)
			return m, nil
		}
	}
	for i, c := range m.controls() {
		if m.hit(ctlZone(i), msg) {
			m.focus = i
			return m.press(c)
		}
	}
	return m, nil
}
