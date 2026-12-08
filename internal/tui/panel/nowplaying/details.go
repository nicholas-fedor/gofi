// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// detail is one row of the Now playing view's details: a label, its value, and a note
// after the value.
type detail struct {
	// zone is what a click on the row opens, or nil.
	zone any
	// label names the detail, such as Format.
	label string
	// value is what the detail says.
	value string
	// note follows the value dimmer than it, such as the ReplayGain row's · limited, or is "".
	note string
}

// scrobbleMark is one service on the Scrobble row: its name, and how the current play stands
// with it.
type scrobbleMark struct {
	// name names the service, such as Last.fm.
	name string
	// look is the mark before the name and its color.
	look markLook
}

// markLook is the mark before a service's name on the Scrobble row, and its color.
type markLook struct {
	// mark is the glyph.
	mark string
	// tone colors the glyph.
	tone theme.Token
}

// Scrobble row copy and layout, from the 120x36 now playing board.
const (
	// scrobbleLabel names the scrobble detail.
	scrobbleLabel = "Scrobble"
	// scrobbleMarkGap is the space between a service's mark and its name.
	scrobbleMarkGap = 1
	// scrobbleGap is the space between one service's name and the next service's mark.
	scrobbleGap = 2
)

// detailsOf returns the details the Now playing view lists for a track:
//   - its format when the source reports any of it.
//   - the ReplayGain applied to it while ReplayGain is on.
//   - its source.
//   - the audio output once it is known.
//
// A detail with nothing to show takes no row, and the details below it move up.
//
// Parameters:
//   - item: the current track.
//   - gain: the ReplayGain applied to the track.
//   - source: the track's source, as the sidebar names it.
//   - device: what the audio output plays through, or the zero device when it is not known.
//
// Returns:
//   - []detail: the details, in display order.
func detailsOf(item *queue.Item, gain replaygain.Applied, source string, device output.Device) []detail {
	var details []detail

	if encoding := caption.Encoding(item.Format); encoding != "" {
		details = append(details, detail{label: caption.FormatLabel, value: encoding, note: "", zone: nil})
	}

	if gain.Source != replaygain.SourceNone {
		value, note := gainText(gain)

		details = append(details, detail{label: caption.GainLabel, value: value, note: note, zone: nil})
	}

	details = append(details, detail{
		label: caption.SourceLabel, value: source, note: "", zone: sourceZone{key: item.Source},
	})

	if label := caption.Output(device); label != "" {
		details = append(details, detail{label: caption.OutputLabel, value: label, note: "", zone: nil})
	}

	return details
}

// drawDetails draws the details from the first detail row down. Each label is dim with its value
// muted after it. Each note follows its value, dim. A detail's zone covers its row as far as the
// row's text.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - details: the details, in display order.
//   - pal: the styles to draw with.
func drawDetails(cv *canvas.Canvas, inside *layout.Rect, details []detail, pal *style.Palette) {
	col := inside.Col + infoCol

	for i, each := range details {
		row := inside.Row + detailRow + i
		value := col + valueCol

		textAt(cv, inside, col, row, canvas.Fit(each.label, valueCol-1), pal.Dim)
		textAt(cv, inside, value, row, each.value, pal.Muted)

		if each.note != "" {
			textAt(cv, inside, value+canvas.Width(each.value), row, each.note, pal.Dim)
		}

		if each.zone != nil {
			markSpan(cv, inside, col, row, valueCol+canvas.Width(each.value)+canvas.Width(each.note), each.zone)
		}
	}
}

// scrobbleMarks returns the services the Scrobble row shows in the board's order: Last.fm, then
// ListenBrainz. Each shows while the scrobbler reports it linked and on. Each shows how the
// current play stands with it when the report is of the play on now. That is the same queue
// entry, and on a live stream the same title too. Otherwise the scrobbler has said nothing of
// the play yet.
//
// Parameters:
//   - report: the scrobbler's latest report.
//   - st: the playback state, with the queue entry and the stream title of the play on now.
//   - name: names a service, such as Last.fm.
//
// Returns:
//   - []scrobbleMark: the services, or none when the row has nothing to show.
func scrobbleMarks(report *scrobble.Report, st *playback.State, name func(service string) string) []scrobbleMark {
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

		marks = append(marks, scrobbleMark{name: name(service), look: scrobbleLook(play)})
	}

	return marks
}

// scrobbleLook returns how the Scrobble row marks how a play stands with a service. It uses the
// marks the Sources view and the flow dialogs give the same states:
//   - the dim dot of a server not checked yet for a play that has not counted, or that the
//     service does not take.
//   - the half circle in the accent of a call in flight for a play that goes out now.
//   - the check in the success color for a play the service recorded, as the board shows it.
//   - the triangle in the warning color for a play that waits after a failed submission.
//   - the cross in the error color for a play the service refused permanently.
//
// Parameters:
//   - play: how the play stands.
//
// Returns:
//   - markLook: the mark and its color.
func scrobbleLook(play scrobble.PlayState) markLook {
	switch play {
	case scrobble.PlayCounted:
		return markLook{mark: style.GlyphLoading, tone: theme.Accent}
	case scrobble.PlaySent:
		return markLook{mark: style.GlyphDone, tone: theme.Success}
	case scrobble.PlayQueued:
		return markLook{mark: style.GlyphSignIn, tone: theme.Warning}
	case scrobble.PlayRefused:
		return markLook{mark: style.GlyphFailed, tone: theme.Error}
	default:
		// A play that has not counted, and one the service does not take, get the dim dot.
		return markLook{mark: style.GlyphStatus, tone: theme.TextDim}
	}
}

// drawScrobble draws the Scrobble row on a row of the panel, cut where the panel ends. Its
// label is dim. Each service's mark follows in its color, with the service's name muted after
// it. The row opens the Settings view at Scrobbling. A row with no service draws nothing.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - row: the canvas row.
//   - marks: the services, in display order.
//   - pal: the styles to draw with.
func drawScrobble(cv *canvas.Canvas, inside *layout.Rect, row int, marks []scrobbleMark, pal *style.Palette) {
	if len(marks) == 0 {
		return
	}

	start := inside.Col + infoCol
	col := start

	textAt(cv, inside, col, row, canvas.Fit(scrobbleLabel, valueCol-1), pal.Dim)

	col += valueCol

	for i, mark := range marks {
		if i > 0 {
			col += scrobbleGap
		}

		textAt(cv, inside, col, row, mark.look.mark, pal.Style(mark.look.tone, theme.Background, false))

		col += canvas.Width(mark.look.mark) + scrobbleMarkGap

		textAt(cv, inside, col, row, mark.name, pal.Muted)

		col += canvas.Width(mark.name)
	}

	markSpan(cv, inside, start, row, col-start, scrobbleZone{})
}
