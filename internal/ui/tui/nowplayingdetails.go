// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// nowViewDetail is one row of the Now playing view's details: a label, its value, and a note
// after the value.
type nowViewDetail struct {
	// label names the detail, such as Format.
	label string
	// value is what the detail says.
	value string
	// note follows the value dimmer than it, such as the ReplayGain row's · limited, or is "".
	note string
}

// Now playing view labels of the details, from the 120x36 design board.
const (
	// nowViewFormatLabel names the format detail.
	nowViewFormatLabel = "Format"
	// nowViewGainLabel names the ReplayGain detail.
	nowViewGainLabel = "ReplayGain"
	// nowViewSourceLabel names the source detail.
	nowViewSourceLabel = "Source"
	// nowViewOutputLabel names the audio output detail.
	nowViewOutputLabel = "Output"
)

// nowViewDetails returns the details the Now playing view lists for a track: its format when
// the source reports any of it, the ReplayGain applied to it while ReplayGain is on, its source,
// and the audio output once it is known. A detail with nothing to say takes no row, so the ones
// below it move up.
//
// Parameters:
//   - item: the current track.
//   - gain: the ReplayGain applied to the track.
//   - from: the sources and the audio output.
//
// Returns:
//   - []nowViewDetail: the details, in display order.
func nowViewDetails(item *playback.Item, gain playback.AppliedGain, from *nowViewSources) []nowViewDetail {
	var details []nowViewDetail

	if encoding := format.Encoding(item.Format); encoding != "" {
		details = append(details, nowViewDetail{label: nowViewFormatLabel, value: encoding, note: ""})
	}

	if gain.Source != playback.GainNone {
		value, note := gainText(gain)

		details = append(details, nowViewDetail{label: nowViewGainLabel, value: value, note: note})
	}

	details = append(details, nowViewDetail{
		label: nowViewSourceLabel, value: nowViewSource(from.lineup, item.Source), note: "",
	})

	if output := outputText(from.output); output != "" {
		details = append(details, nowViewDetail{label: nowViewOutputLabel, value: output, note: ""})
	}

	return details
}

// drawNowViewDetails draws the details from the first detail row down, each label dim, its
// value muted after it, and its note dim after the value.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - details: the details, in display order.
//   - pal: the styles to draw with.
func drawNowViewDetails(cv *canvas.Canvas, inside *layout.Rect, details []nowViewDetail, pal *style.Palette) {
	col := inside.Col + nowViewInfoCol

	for i, detail := range details {
		row := inside.Row + nowViewDetailRow + i
		valueCol := col + nowViewValueCol

		nowViewTextAt(cv, inside, col, row, canvas.Fit(detail.label, nowViewValueCol-1), pal.Dim)
		nowViewTextAt(cv, inside, valueCol, row, detail.value, pal.Muted)

		if detail.note != "" {
			nowViewTextAt(cv, inside, valueCol+canvas.Width(detail.value), row, detail.note, pal.Dim)
		}
	}
}
