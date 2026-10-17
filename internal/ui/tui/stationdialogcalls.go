// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// submit starts adding or saving the station, unless a call is in flight or a field it needs is
// empty.
//
// Returns:
//   - tea.Cmd: the call, which delivers a stationAddedMsg or a stationSavedMsg, or nil.
func (d *stationDialog) submit() tea.Cmd {
	for _, each := range []struct {
		field *form.Input
		what  string
	}{{&d.name, "station name"}, {&d.url, "stream URL"}} {
		if each.field.Empty() {
			d.status = form.Status{Text: status.MissingCopy + each.what, Tone: form.ToneFailed}

			return nil
		}
	}

	if d.busy {
		return nil
	}

	d.busy, d.gen = true, d.gen+1

	name, rawURL, gen := d.name.Text(), d.url.Text(), d.gen
	genre, country := d.genre.Text(), d.country.Text()

	if d.editor != nil {
		d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}

		editor, was := d.editor, d.station.name
		change := stations.Change{Name: name, URL: rawURL, Genre: genre, Country: country}

		return d.run(func(ctx context.Context) tea.Msg {
			return stationSavedMsg{err: editor.UpdateStation(ctx, was, change), owner: d, gen: gen}
		})
	}

	d.status = form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}

	adder := d.adder
	details := stations.Details{
		Genre: genre, Country: country, Codec: "", Homepage: "", UUID: "", Kbps: 0, Variable: false,
	}

	return d.run(func(ctx context.Context) tea.Msg {
		return stationAddedMsg{err: adder.AddStation(ctx, name, rawURL, details), owner: d, gen: gen}
	})
}

// title returns the dialog's title.
//
// Returns:
//   - string: Add station, or Edit station.
func (d *stationDialog) title() string {
	if d.editor != nil {
		return editStationCopy
	}

	return addStationCopy
}
