// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"maps"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
)

// Host is a Settings view as a section sees it.
//
// It holds the settings, changes them at once on a write and records each write.
//
// It holds an open picker menu and a field being edited as a test sets them.
type Host struct {
	// Menu is the open picker menu, or nil.
	Menu *pane.PickerMenu
	// Edit is the text setting being edited in its field, or nil.
	Edit *pane.FieldEdit
	// Held are the settings, by key.
	Held settings.Values
	// writes records each write, as key=value with the values joined by commas.
	writes []string
}

// The fake hosts the sections.
var _ pane.Host = (*Host)(nil)

// NewHost returns a host that holds the settings the section boards show.
//
// Returns:
//   - *Host: the host, with no menu open and no field edited.
func NewHost() *Host {
	held := settings.DefaultValues()
	for _, value := range Values() {
		held[value.Def.Key] = value
	}

	return &Host{Menu: nil, Edit: nil, Held: held, writes: nil}
}

// EditWith edits a text setting in its field, with text in place of the setting's own.
//
// Parameters:
//   - key: the setting.
//   - text: the text the field starts with.
func (h *Host) EditWith(key, text string) {
	input := form.NewInput(h.Held.Text(key))
	input.Wipe()
	input.Insert(text)

	h.Edit = &pane.FieldEdit{Key: key, Input: input}
}

// Editing reports whether a text setting is edited in its field.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - bool: whether it is.
func (h *Host) Editing(key string) bool {
	return h.Edit != nil && h.Edit.Key == key
}

// FieldValue returns the field of a text setting, with the field being edited when it is the
// setting's.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - pane.Value: the field.
func (h *Host) FieldValue(key string) pane.Value {
	value := pane.NoValue()

	value.Text, value.Kind = h.Held.Text(key), pane.ValueField

	if h.Editing(key) {
		value.Input = &h.Edit.Input
	}

	return value
}

// MenuOf returns the open menu when it is the one of a setting's picker.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - *pane.PickerMenu: the menu, or nil.
func (h *Host) MenuOf(key string) *pane.PickerMenu {
	if h.Menu == nil || h.Menu.Key != key {
		return nil
	}

	return h.Menu
}

// Values returns the settings the host holds.
//
// Returns:
//   - settings.Values: a copy of the settings.
func (h *Host) Values() settings.Values {
	return maps.Clone(h.Held)
}

// Write records a write and holds the value the setting parses it to.
//
// A value the setting refuses is recorded and changes nothing.
//
// Parameters:
//   - key: the setting.
//   - args: the new value, as gofi config set takes it.
//
// Returns:
//   - tea.Cmd: nil, since the host stores nothing.
func (h *Host) Write(key string, args ...string) tea.Cmd {
	h.writes = append(h.writes, key+"="+strings.Join(args, ","))

	value := h.Held[key]

	text, err := value.Def.Parse(args)
	if err == nil {
		value.Text, value.Default = text, false
		h.Held[key] = value
	}

	return nil
}

// Writes returns the writes so far, in order, as key=value with the values joined by commas.
//
// Returns:
//   - []string: the writes.
func (h *Host) Writes() []string {
	return append([]string(nil), h.writes...)
}

// Labels returns the labels of the lines the cursor stops on, top down.
//
// Parameters:
//   - lines: a section's lines.
//
// Returns:
//   - []string: the labels.
func Labels(lines []pane.Line) []string {
	out := make([]string, 0, len(lines))
	for _, at := range pane.Stops(lines) {
		out = append(out, lines[at].Label)
	}

	return out
}
