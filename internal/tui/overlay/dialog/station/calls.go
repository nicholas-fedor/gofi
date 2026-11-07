// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// submit starts adding or saving the station, unless a call is in flight or a field it needs is
// empty.
//
// Returns:
//   - tea.Cmd: the call, which delivers an [AddedMsg] or a [SavedMsg], or nil.
func (d *Dialog) submit() tea.Cmd {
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

	if d.edit {
		d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}

		editor, was := d.deps.Editor, d.station.Name
		change := stations.Change{Name: name, URL: rawURL, Genre: genre, Country: country}

		return d.deps.Run(func(ctx context.Context) tea.Msg {
			_, err := editor.UpdateStation(ctx, was, change)

			return SavedMsg{Err: err, Owner: d, Gen: gen}
		})
	}

	d.status = form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}

	adder := d.deps.Adder
	details := stations.Details{
		Genre: genre, Country: country, Codec: "", Homepage: "", UUID: "", Kbps: 0, Variable: false,
	}

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		_, err := adder.AddStation(ctx, name, rawURL, details)

		return AddedMsg{Err: err, Owner: d, Gen: gen}
	})
}
