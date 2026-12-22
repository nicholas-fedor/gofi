// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/refusal"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// errRefusedURL is a refusal like the one the stations library gives for a stream URL it does
// not take.
var errRefusedURL = refusal.New("stream URL must start with http:// or https://")

// deps returns the dialogs' dependencies over editor, which adds, saves, and removes stations, with
// their calls run at once.
//
// Parameters:
//   - t: the test.
//   - editor: the editor.
//
// Returns:
//   - keepers: the dependencies.
func deps(t *testing.T, editor *radio.Stations) keepers {
	t.Helper()

	return keepers{Adder: editor, Editor: editor, Remover: editor, Run: designtest.Run(t)}
}

// ntsRadio returns NTS Radio 1, which the Radio board lists under the cursor.
//
// Returns:
//   - listedStation: the station.
func ntsRadio() listedStation {
	return listedStation{
		Name: "NTS Radio 1", URL: "https://radio.example/NTS-Radio-1", Genre: "Eclectic", Country: "UK",
		Logo: "https://radio.example/nts.png",
	}
}

// typeInto types text into a dialog's control in focus, one key press per character.
//
// Parameters:
//   - d: the dialog.
//   - text: the text.
func typeInto(d dialog.Dialog, text string) {
	for _, char := range text {
		d.Key(string(char), string(char))
	}
}

// zoneTags returns the tags of the zones marked on a canvas, in the order they were marked.
//
// Parameters:
//   - cv: the canvas.
//
// Returns:
//   - []any: the tags.
func zoneTags(cv *canvas.Canvas) []any {
	zones := cv.Zones()
	tags := make([]any, 0, len(zones))

	for _, zone := range zones {
		tags = append(tags, zone.Tag)
	}

	return tags
}

// drawnStation draws a station dialog alone in the 120x30 area above the 120x36 board's player.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - *canvas.Canvas: the canvas.
//   - []string: its plain rows.
func drawnStation(t *testing.T, d *stationDialog) (*canvas.Canvas, []string) {
	t.Helper()

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	d.Draw(cv, &area, pal)

	return cv, strings.Split(designtest.CaretPlain(cv), "\n")
}

// TestNew covers the station dialogs as they open, both with the focus on the name and no status
// line:
//   - Add station, with empty fields and two buttons.
//   - Edit station, with the station's fields and three buttons.
func TestNew(t *testing.T) {
	t.Parallel()

	add := newAdd(deps(t, radio.NewStations()))
	_, rows := drawnStation(t, add)
	assert.Contains(t, strings.Join(rows, "\n"), "╭─ "+addStationCopy)
	assert.Equal(t, designtest.Control(t, add, form.NameCopy), designtest.Focused(t, add))
	assert.Equal(t, 6, designtest.Control(t, add, addStationCopy), "five fields, Cancel and Add station")
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, designtest.StatusLine(t, add))

	station := ntsRadio()
	edit := newEdit(deps(t, radio.NewStations()), &station)
	_, rows = drawnStation(t, edit)
	assert.Contains(t, strings.Join(rows, "\n"), "╭─ "+editStationCopy)
	assert.Contains(t, strings.Join(rows, "\n"), "NTS Radio 1")
	assert.Equal(t, 5, designtest.Control(t, edit, box.RemoveCopy), "Remove, Cancel and Save follow the fields")
	assert.Equal(t, 7, designtest.Control(t, edit, box.SaveCopy))
	assert.Contains(t, strings.Join(rows, "\n"), "https://radio.example/nts.png", "the logo field holds the station's logo")

	_, _, ok := edit.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	edit.Release()
}

// TestDialogKeyAdd covers adding a station.
//
// It types the name and presses enter. It pastes the stream address in and then types the genre and
// the country. Enter in the last field adds the station through the setup with the genre and
// country it gave, which closes the dialog.
func TestDialogKeyAdd(t *testing.T) {
	t.Parallel()

	setup := radio.NewStations()
	d := newAdd(deps(t, setup))

	typeInto(d, "FIP")
	d.Key(keymap.Enter, "")
	d.Paste("https://icecast.radiofrance.fr/fip-hifi.aac")
	d.Key(keymap.NextFocus, "")
	typeInto(d, "Jazz")
	d.Key(keymap.NextFocus, "")
	typeInto(d, "fr")

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	assert.Equal(t, form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}, designtest.StatusLine(t, d))

	again, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, again, "an add in flight is not started twice")

	_, closed, ok := d.Land(cmd())
	require.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, []string{"FIP=https://icecast.radiofrance.fr/fip-hifi.aac"}, setup.Added)
	assert.Equal(t, "Jazz", setup.Details[0].Genre)
	assert.Equal(t, "fr", setup.Details[0].Country)
}

// TestDialogKeyURLEnter covers enter in the Stream URL field adding the station with its genre and
// its country empty.
func TestDialogKeyURLEnter(t *testing.T) {
	t.Parallel()

	setup := radio.NewStations()
	d := newAdd(deps(t, setup))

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
	d := newAdd(deps(t, setup))

	cmd, _ := d.Click(designtest.Control(t, d, addStationCopy))
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the station name", Tone: form.ToneFailed}, designtest.StatusLine(t, d))

	d.Click(designtest.Control(t, d, form.NameCopy))
	typeInto(d, "FIP")

	cmd, _ = d.Click(designtest.Control(t, d, addStationCopy))
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the stream URL", Tone: form.ToneFailed}, designtest.StatusLine(t, d))

	d.Click(designtest.Control(t, d, streamURLCopy))
	typeInto(d, "ftp://fip")

	setup.AddErr = errRefusedURL

	first, _ := d.Key(keymap.Enter, "")
	old := first()

	_, closed, _ := d.Land(old)
	assert.False(t, closed)
	assert.Equal(t, form.ToneFailed, designtest.StatusLine(t, d).Tone)

	setup.AddErr = nil

	second, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, second)

	_, closed, ok := d.Land(old)
	assert.True(t, ok)
	assert.False(t, closed, "an outcome the dialog no longer waits for is dropped")

	_, _, ok = d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	d.Land(second())

	d = newAdd(deps(t, setup))
	d.Click(designtest.Control(t, d, addStationCopy))
	d.Click(designtest.Control(t, d, streamURLCopy))
	typeInto(d, "x")
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, designtest.StatusLine(t, d))

	d.Click(designtest.Control(t, d, box.CancelCopy) - 1)
	d.Key(keymap.NextFocus, "")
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
	d := newEdit(deps(t, editor), &station)

	text := strings.Join(func() []string { _, rows := drawnStation(t, d); return rows }(), "\n")
	for _, want := range []string{"NTS Radio 1", "Eclectic", "UK", editStationCopy} {
		assert.Contains(t, text, want)
	}

	d.Key(keymap.End, "")
	typeInto(d, "!")
	d.Click(designtest.Control(t, d, countryCopy))

	for range len("UK") {
		d.Key(keymap.Backspace, "")
	}

	typeInto(d, "GB")

	cmd, _ := d.Key(keymap.Enter, "")
	assert.Equal(t, form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}, designtest.StatusLine(t, d))

	editor.UpdateErr = stations.ErrExists

	_, closed, ok := d.Land(cmd())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.ToneFailed, designtest.StatusLine(t, d).Tone)

	editor.UpdateErr = nil
	cmd, _ = d.Click(designtest.Control(t, d, box.SaveCopy))

	_, closed, _ = d.Land(cmd())
	assert.True(t, closed)
	require.Len(t, editor.Updates, 2)
	assert.Equal(t, "NTS Radio 1", editor.Updates[1].Was, "the station is saved under its old name")
	assert.Equal(t, stations.Change{
		Name: "NTS Radio 1!", URL: station.URL, Genre: "Eclectic", Country: "GB", Logo: station.Logo,
	}, editor.Updates[1].Change)

	cmd, closed = d.Click(designtest.Control(t, d, box.RemoveCopy))
	assert.False(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, removeAskMsg{station: station}, cmd())

	cmd, closed = d.Click(designtest.Control(t, d, box.CancelCopy))
	assert.Nil(t, cmd)
	assert.True(t, closed, "Cancel closes the dialog")

	cmd, closed = d.Click(designtest.Control(t, d, form.NameCopy))
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click on a field focuses it")
	assert.Equal(t, designtest.Control(t, d, form.NameCopy), designtest.Focused(t, d))

	cmd, closed = d.Click(designtest.Control(t, d, box.SaveCopy) + 1)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click past the controls does nothing")
}

// TestDialogClick covers the clicks on the Add station dialog:
//   - a click on a field focuses it.
//   - a click on Cancel closes the dialog.
//   - a click before or past the controls does nothing.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d := newAdd(deps(t, radio.NewStations()))

	cmd, closed := d.Click(designtest.Control(t, d, streamURLCopy))
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, designtest.Control(t, d, streamURLCopy), designtest.Focused(t, d))

	cmd, closed = d.Click(designtest.Control(t, d, addStationCopy) + 1)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click past the controls does nothing")

	cmd, closed = d.Click(-1)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click before the controls does nothing")

	cmd, closed = d.Click(designtest.Control(t, d, box.CancelCopy))
	assert.Nil(t, cmd)
	assert.True(t, closed, "Cancel closes the dialog")
}

// TestDialogDraw covers the Add station dialog:
//   - the Name and Stream URL fields across the box.
//   - the Genre and Country fields side by side.
//   - the Logo URL field across the box.
//   - Cancel and Add station at the right.
//   - the box of [form.Height]'s four rows of fields.
//   - a zone for each field and button.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	d := newAdd(deps(t, radio.NewStations()))
	cv, rows := drawnStation(t, d)
	text := strings.Join(rows, "\n")

	for _, want := range []string{
		"╭─ Add station ─", form.NameCopy, streamURLCopy, genreCopy + strings.Repeat(" ", 24) + countryCopy, logoCopy,
		"Cancel    Add station",
	} {
		assert.Contains(t, text, want)
	}

	assert.Len(t, strings.Split(strings.TrimSpace(text), "\n"), form.Height(4))
	assert.Equal(t, form.Gaps(4), d.Gaps())

	tags := zoneTags(cv)
	for at := range designtest.Control(t, d, addStationCopy) + 1 {
		assert.Contains(t, tags, dialog.ControlZone{Index: at})
	}

	assert.NotContains(t, tags, dialog.ControlZone{Index: designtest.Control(t, d, addStationCopy) + 1})
}

// TestEditDraw covers the Edit station dialog with its title and its fields filled in. Remove sits
// at the left, with Cancel and Save at the right.
func TestEditDraw(t *testing.T) {
	t.Parallel()

	station := ntsRadio()
	station.URL = "https://stream-relay-geo.ntslive.net/stream"

	_, rows := drawnStation(t, newEdit(deps(t, radio.NewStations()), &station))
	text := strings.Join(rows, "\n")

	assert.Contains(t, text, "╭─ Edit station ─")
	assert.Contains(t, text, "NTS Radio 1"+designtest.CaretMark)
	assert.Contains(t, text, "Eclectic"+strings.Repeat(" ", 32)+"UK")
	assert.Regexp(t, `│   Remove +Cancel    Save   │`, text)
}
