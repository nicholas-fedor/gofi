// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// deps returns the dialogs' dependencies over editor, with their calls run at once. The editor
// adds, saves and removes stations.
func deps(t *testing.T, editor *radio.Stations) Deps {
	t.Helper()

	return Deps{Adder: editor, Editor: editor, Remover: editor, Run: designtest.Run(t)}
}

// ntsRadio returns NTS Radio 1, which the Radio board lists under the cursor.
func ntsRadio() Station {
	return Station{Name: "NTS Radio 1", URL: "https://radio.example/NTS-Radio-1", Genre: "Eclectic", Country: "UK"}
}

// typeInto types text into a dialog's control in focus, one key press per character.
func typeInto(d dialog.Dialog, text string) {
	for _, char := range text {
		d.Key(string(char), string(char))
	}
}

// zoneTags returns the tags of the zones marked on a canvas, in the order they were marked.
func zoneTags(cv *canvas.Canvas) []any {
	zones := cv.Zones()
	tags := make([]any, 0, len(zones))

	for _, zone := range zones {
		tags = append(tags, zone.Tag)
	}

	return tags
}

// TestDialogKeyAdd covers adding a station. It types the name and presses enter. It pastes the
// stream address in, then types the genre and the country. Enter in the last field adds the
// station through the setup with the genre and country it gave, which closes the dialog.
func TestDialogKeyAdd(t *testing.T) {
	t.Parallel()

	setup := radio.NewStations()
	d := New(deps(t, setup))

	typeInto(d, "FIP")
	d.Key(keymap.Enter, "")
	d.Paste("https://icecast.radiofrance.fr/fip-hifi.aac")
	d.Key(keymap.NextFocus, "")
	typeInto(d, "Jazz")
	d.Key(keymap.NextFocus, "")
	typeInto(d, "fr")

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	assert.Equal(t, form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}, d.Status())

	again, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, again, "an add in flight is not started twice")

	_, closed, ok := d.Land(cmd())
	require.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, []string{"FIP=https://icecast.radiofrance.fr/fip-hifi.aac"}, setup.Added)
	assert.Equal(t, "Jazz", setup.Details[0].Genre)
	assert.Equal(t, "fr", setup.Details[0].Country)
}

// TestDialogKeyURLEnter covers enter in the Stream URL field adding the station with no genre and
// no country, as in the first run.
func TestDialogKeyURLEnter(t *testing.T) {
	t.Parallel()

	setup := radio.NewStations()
	d := New(deps(t, setup))

	typeInto(d, "FIP")
	d.Key(keymap.Enter, "")
	typeInto(d, "https://fip.example/live")

	cmd, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)

	_, closed, _ := d.Land(cmd())
	assert.True(t, closed)
	assert.Equal(t, stations.Details{}, setup.Details[0])
}

// TestDialogKeyFailures covers the cases that add nothing:
//   - a field left empty.
//   - a station the setup refuses, which keeps the dialog open with the reason.
//   - an outcome the dialog no longer waits for.
//   - the keys that close the dialog.
func TestDialogKeyFailures(t *testing.T) {
	t.Parallel()

	setup := radio.NewStations()
	d := New(deps(t, setup))

	d.focus.At = Fields + 1
	cmd, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the station name", Tone: form.ToneFailed}, d.Status())

	d.name = form.NewInput("FIP")
	cmd, _ = d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the stream URL", Tone: form.ToneFailed}, d.Status())

	d.url = form.NewInput("ftp://fip")
	setup.AddErr = stations.ErrBadURL

	cmd, _ = d.Key(keymap.Enter, "")
	_, closed, _ := d.Land(cmd())
	assert.False(t, closed)
	assert.Equal(t, form.ToneFailed, d.Status().Tone)

	_, _, ok := d.Land(AddedMsg{Err: nil, Owner: d, Gen: d.gen - 1})
	assert.True(t, ok)

	_, _, ok = d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	d.focus.At = URLControl
	d.Key(keymap.Backspace, "")
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.Status())

	d.focus.At = Fields
	d.Paste("x")

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed)
	d.Release()
}

// TestEditKey covers the Edit station dialog:
//   - its fields are filled from the station.
//   - Save changes the station under its old name.
//   - a refusal is kept in the status line.
//   - Remove asks for the remove dialog.
func TestEditKey(t *testing.T) {
	t.Parallel()

	editor := radio.NewStations()
	station := ntsRadio()
	d := NewEdit(deps(t, editor), &station)

	assert.Equal(t, "NTS Radio 1", d.name.Text())
	assert.Equal(t, "Eclectic", d.genre.Text())
	assert.Equal(t, "UK", d.country.Text())
	assert.Equal(t, editStationCopy, d.Title())

	d.name = form.NewInput("NTS 1")
	d.focus.At = CountryControl
	d.country = form.NewInput("GB")

	cmd, _ := d.Key(keymap.Enter, "")
	assert.Equal(t, form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}, d.Status())

	editor.UpdateErr = stations.ErrExists

	_, closed, ok := d.Land(cmd())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.ToneFailed, d.Status().Tone)

	editor.UpdateErr = nil
	cmd, _ = d.Click(Fields + 2)

	_, closed, _ = d.Land(cmd())
	assert.True(t, closed)
	require.Len(t, editor.Updates, 2)
	assert.Equal(t, "NTS Radio 1", editor.Updates[1].Was, "the station is saved under its old name")
	assert.Equal(t, stations.Change{Name: "NTS 1", URL: station.URL, Genre: "Eclectic", Country: "GB"},
		editor.Updates[1].Change)

	cmd, closed = d.Click(Fields)
	assert.False(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, RemoveAskMsg{Station: station}, cmd())

	cmd, closed = d.Click(Fields + 1)
	assert.Nil(t, cmd)
	assert.True(t, closed, "Cancel closes the dialog")

	cmd, closed = d.Click(NameControl)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click on a field focuses it")
	assert.Equal(t, NameControl, d.Focus())

	cmd, closed = d.Click(Fields + 3)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click past the controls does nothing")
}
