// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
)

// liveStream returns what to show about the current entry's live stream: what the stream said
// about itself, with the codec and bitrate its queue item carries while the stream has said
// neither.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - audio.Live: the stream's details.
//   - bool: whether a radio station is current.
func liveStream(st *playback.State) (audio.Live, bool) {
	item, ok := stations.Current(st)
	if !ok {
		return audio.Live{}, false
	}

	stream := st.Stream
	if stream.Format == (audio.Format{}) {
		stream.Format = item.Format
	}

	return stream, true
}

// drawLiveRow draws the row of a live stream that takes the progress row's place. It shows the
// LIVE badge and how long the stream has played. The stream's format follows, right-aligned at
// the end of the span, when it fits after them. The time drops its listening suffix first when
// space runs out.
// While the stream opens or redials, the time gives way to the loading or the reconnecting mark
// in the accent.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row to draw on.
//   - width: the width of the span in cells.
//   - st: the playback state, whose position is how long the stream has played.
//   - pal: the styles to draw with.
func drawLiveRow(cv *canvas.Canvas, col, row, width int, st *playback.State, pal *style.Palette) {
	end := col + width
	if col+canvas.Width(transport.LiveBadge) > end {
		return
	}

	used := col + cv.Text(col, row, transport.LiveBadge, transport.LiveBadgeStyle(pal), -1)

	// One blank cell keeps the time off the badge.
	at := used + 1
	elapsed := format.Clock(st.Position)
	texts, paint := transport.LiveTimes(st, pal, elapsed+transport.ListeningSuffix, elapsed)

	for _, text := range texts {
		if at+canvas.Width(text) <= end {
			used = at + cv.Text(at, row, text, paint, -1)

			break
		}
	}

	stream, _ := liveStream(st)
	encoding := caption.StreamEncoding(&stream)

	if start := end - canvas.Width(encoding); encoding != "" && start >= used+transport.Gutter {
		cv.Text(start, row, encoding, pal.Dim, -1)
	}
}

// DrawLiveDescription draws the current station's description while a station plays. It goes
// right-aligned to end, in the space the next track's rows take when the player shows them.
// Text that runs out of room is cut.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - start: the leftmost column the description may use.
//   - end: the column just right of the description.
//   - row: the row to draw on.
//   - st: the playback state.
//   - pal: the styles to draw with.
func DrawLiveDescription(cv *canvas.Canvas, start, end, row int, st *playback.State, pal *style.Palette) {
	stream, ok := liveStream(st)
	if !ok || end <= start {
		return
	}

	text := canvas.Fit(stream.Description, end-start)
	cv.Text(end-canvas.Width(text), row, text, pal.Dim, -1)
}
