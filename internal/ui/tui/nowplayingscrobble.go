// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// scrobbleMark is one service on the Scrobble row: its name, and how the current play stands
// with it.
type scrobbleMark struct {
	// name names the service, such as Last.fm.
	name string
	// look is the mark before the name and its color.
	look statusLook
}

// Scrobble row copy and layout, from the 120x36 now playing board.
const (
	// nowViewScrobbleLabel names the scrobble detail.
	nowViewScrobbleLabel = "Scrobble"
	// scrobbleMarkGap is the space between a service's mark and its name.
	scrobbleMarkGap = 1
	// scrobbleGap is the space between one service's name and the next service's mark.
	scrobbleGap = 2
)

// scrobbleMarks returns the services the Scrobble row shows, in the board's order: Last.fm,
// then ListenBrainz, each when the scrobbler reports it linked and on. Each shows how the
// current play stands with it when the report is of the play on now, the same queue entry and
// on a live stream the same title. Otherwise the scrobbler has said nothing of the play yet.
//
// Parameters:
//   - report: the scrobbler's latest report.
//   - st: the playback state, which names the play on now.
//
// Returns:
//   - []scrobbleMark: the services, or none when the row has nothing to show.
func scrobbleMarks(report *scrobble.Report, st *playback.State) []scrobbleMark {
	marks := make([]scrobbleMark, 0, len(report.Services))
	onNow := report.Entry == st.Current && report.Stream == st.StreamTitle

	for _, service := range [...]string{scrobble.Lastfm, scrobble.ListenBrainz} {
		idx := slices.IndexFunc(report.Services, func(got scrobble.ServiceReport) bool {
			return got.Service == service
		})
		if idx < 0 || !report.Services[idx].Linked || !report.Services[idx].On {
			continue
		}

		play := scrobble.PlayNone
		if onNow {
			play = report.Services[idx].Play
		}

		marks = append(marks, scrobbleMark{name: scrobbleName(service), look: scrobbleLook(play)})
	}

	return marks
}

// scrobbleLook returns how the Scrobble row marks how a play stands with a service, with the
// marks the Sources view and the flow dialogs give the same states: the dim dot of a server not
// checked yet for a play that has not counted, or that the service does not take, the half
// circle in the accent of a call in flight for a play that goes out now, the check in the
// success color for a play the service recorded, as the board shows it, the triangle in the
// warning color for a play that waits after a failed submission, and the cross in the error
// color for a play the service refused for good.
//
// Parameters:
//   - play: how the play stands.
//
// Returns:
//   - statusLook: the mark and its color, with no word.
func scrobbleLook(play scrobble.PlayState) statusLook {
	switch play {
	case scrobble.PlayCounted:
		return statusLook{mark: style.GlyphLoading, word: "", tone: theme.Accent}
	case scrobble.PlaySent:
		return statusLook{mark: style.GlyphDone, word: "", tone: theme.Success}
	case scrobble.PlayQueued:
		return statusLook{mark: style.GlyphSignIn, word: "", tone: theme.Warning}
	case scrobble.PlayRefused:
		return statusLook{mark: style.GlyphFailed, word: "", tone: theme.Error}
	default:
		// A play that has not counted, and one the service does not take, get the dim dot.
		return statusLook{mark: style.GlyphStatus, word: "", tone: theme.TextDim}
	}
}

// drawNowViewScrobble draws the Scrobble row on a row of the panel: its label dim, then each
// service's mark in its color with the service's name muted after it, as far as the panel
// reaches. A row with no service draws nothing.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - row: the canvas row.
//   - marks: the services, in display order.
//   - pal: the styles to draw with.
func drawNowViewScrobble(cv *canvas.Canvas, inside *layout.Rect, row int, marks []scrobbleMark, pal *style.Palette) {
	if len(marks) == 0 {
		return
	}

	col := inside.Col + nowViewInfoCol

	nowViewTextAt(cv, inside, col, row, canvas.Fit(nowViewScrobbleLabel, nowViewValueCol-1), pal.Dim)

	col += nowViewValueCol

	for i, mark := range marks {
		if i > 0 {
			col += scrobbleGap
		}

		nowViewTextAt(cv, inside, col, row, mark.look.mark, pal.Style(mark.look.tone, theme.Background, false))

		col += canvas.Width(mark.look.mark) + scrobbleMarkGap

		nowViewTextAt(cv, inside, col, row, mark.name, pal.Muted)

		col += canvas.Width(mark.name)
	}
}
