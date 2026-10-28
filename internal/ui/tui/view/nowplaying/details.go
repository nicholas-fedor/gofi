// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// detail is one row of the Now playing view's details: a label, its value, and a note
// after the value.
type detail struct {
	// label names the detail, such as Format.
	label string
	// value is what the detail says.
	value string
	// note follows the value dimmer than it, such as the ReplayGain row's · limited, or is "".
	note string
}

// Now playing view labels of the details, from the 120x36 design board.
const (
	// FormatLabel names the format detail.
	FormatLabel = "Format"
	// GainLabel names the ReplayGain detail.
	GainLabel = "ReplayGain"
	// SourceLabel names the source detail.
	SourceLabel = "Source"
	// OutputLabel names the audio output detail.
	OutputLabel = "Output"
)

// detailsOf returns the details the Now playing view lists for a track: its format when the
// source reports any of it, the ReplayGain applied to it while ReplayGain is on, its source, and
// the audio output once it is known. A detail with nothing to say takes no row, so the ones
// below it move up.
//
// Parameters:
//   - item: the current track.
//   - gain: the ReplayGain applied to the track.
//   - source: the track's source, as the sidebar names it.
//   - device: what the audio output plays through, or the zero device when it is not known.
//
// Returns:
//   - []detail: the details, in display order.
func detailsOf(item *playback.Item, gain playback.AppliedGain, source string, device output.Device) []detail {
	var details []detail

	if encoding := caption.Encoding(item.Format); encoding != "" {
		details = append(details, detail{label: FormatLabel, value: encoding, note: ""})
	}

	if gain.Source != playback.GainNone {
		value, note := gainText(gain)

		details = append(details, detail{label: GainLabel, value: value, note: note})
	}

	details = append(details, detail{label: SourceLabel, value: source, note: ""})

	if label := caption.Output(device); label != "" {
		details = append(details, detail{label: OutputLabel, value: label, note: ""})
	}

	return details
}

// drawDetails draws the details from the first detail row down, each label dim, its
// value muted after it, and its note dim after the value.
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
	}
}
