// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// TestBrowseLayout covers the browseColumns of the 120x36 Browse board, and a panel too narrow for the
// station and the tags leaving them no room.
func TestBrowseLayout(t *testing.T) {
	t.Parallel()

	panel := designtest.RadioPanel()
	inside := layout.Rect{Col: panel.Col + 1, Row: 0, Width: panel.Width - style.BorderCells, Height: 1}
	cols := browseLayoutColumns(&inside)

	// tests lists each column's first cell and width on the board.
	tests := []struct {
		got  table.Column
		col  int
		size int
	}{
		{cols.station, 27, 34},
		{cols.codec, 62, 5},
		{cols.kbps, 69, 4},
		{cols.country, 75, 4},
		{cols.tags, 81, 26},
		{cols.votes, 109, 9},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.col, tt.got.Col, tt.got.Title)
		assert.Equal(t, tt.size, tt.got.Width, tt.got.Title)
	}

	assert.Len(t, cols.all(), len(tests))

	narrow := browseLayoutColumns(&layout.Rect{Col: 0, Row: 0, Width: 30, Height: 1})
	assert.Zero(t, narrow.station.Width)
	assert.Zero(t, narrow.tags.Width)
}

// TestBrowseCellTexts covers the codec, bitrate and tags as the list shows them:
//   - HLS for a stream over HLS.
//   - nothing for a codec or a bitrate the directory does not know.
//   - the tags cut short, without the comma a cut ends on.
func TestBrowseCellTexts(t *testing.T) {
	t.Parallel()

	assert.Equal(t, hlsCopy, codecText(&directory.Station{Codec: "UNKNOWN", HLS: true}))
	assert.Empty(t, codecText(&directory.Station{Codec: "unknown"}))
	assert.Equal(t, "AAC+", codecText(&directory.Station{Codec: "AAC+"}))

	assert.Empty(t, browseKbpsText(&directory.Station{Bitrate: 0}))
	assert.Equal(t, "1441", browseKbpsText(&directory.Station{Bitrate: 1441}))

	// tests lists tags, a width and what the list shows.
	tests := []struct {
		want  string
		tags  []string
		width int
	}{
		{"ballads, eclectic, greek", []string{"ballads", "eclectic", "greek"}, 26},
		{"california, alternative…", []string{"california", "alternative", "eclectic", "rock"}, 26},
		{"california, eclectic, fre…", []string{"california", "eclectic", "free", "internet"}, 26},
		{"", []string{"jazz"}, 0},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, tagsText(tt.tags, tt.width))
	}

	assert.Equal(t, "Radio Paradise Main Mix (EU) 64k…", fitCut("Radio Paradise Main Mix (EU) 64k AAC", 34, " "))
	assert.Equal(t, "NTS Radio 1", fitCut("NTS Radio 1", 34, " "))
}
