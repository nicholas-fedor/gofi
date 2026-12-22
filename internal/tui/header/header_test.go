// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// header draws the header on a row of a width, in a layout, and returns the canvas.
//
// Parameters:
//   - t: the test.
//   - width: the row's width in cells.
//   - crumbs: the path the header shows.
//   - mode: the layout.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func header(t *testing.T, width int, crumbs []string, mode layout.Mode) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(width, 1, pal.Base)

	Draw(cv, &Values{Crumbs: crumbs, Note: nil, Box: Box{}}, mode, pal)

	return cv
}

// zoneOf returns the zone a canvas has for a tag.
//
// Parameters:
//   - t: the test.
//   - cv: the canvas.
//   - tag: the tag.
//
// Returns:
//   - canvas.Zone: the zone.
func zoneOf(t *testing.T, cv *canvas.Canvas, tag any) canvas.Zone {
	t.Helper()

	for _, zone := range cv.Zones() {
		if zone.Tag == tag {
			return zone
		}
	}

	require.Failf(t, "no zone", "%#v", tag)

	return canvas.Zone{}
}

// TestDrawHeader covers the compact layout's header at 80 columns, with the search box closed:
//   - the breadcrumb.
//   - the search box in its place, or further right when a long breadcrumb pushes it.
//   - the breadcrumb cut where it would leave the box narrower than its least width.
func TestDrawHeader(t *testing.T) {
	t.Parallel()

	// tests lists each breadcrumb with the header row it draws.
	tests := []struct {
		// name names the case.
		name string
		// want is the header row, as plain text.
		want string
		// crumbs is the breadcrumb after the app name.
		crumbs []string
	}{
		{name: "closed", crumbs: []string{"Albums"}, want: designtest.Frame(t, "compact-albums-80x24.txt")[0]},
		{
			name: "pushed right by an artist", crumbs: []string{"Albums", library.AlbumsArtist},
			want: designtest.Frame(t, "albums-80x24-artist.txt")[0],
		},
		{
			name: "long artist", crumbs: []string{"Albums", "The Artist Formerly Known as a Very Long Name"},
			want: "  gofi › Albums › The Artist Formerly Known as…   / Search…             ? help  ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, header(t, 80, tt.crumbs, layout.Compact).Plain())
		})
	}
}

// TestDrawHeaderZones covers the zones of the header. The search box is 20 cells in from each side
// in the compact layout and 44 cells wide in the middle of the full one. The help hint is near the
// right edge.
func TestDrawHeaderZones(t *testing.T) {
	t.Parallel()

	compact := header(t, 80, []string{"Albums"}, layout.Compact)
	place := zoneOf(t, compact, BoxZone{})
	assert.Equal(t, [2]int{20, 40}, [2]int{place.Cells.Col, place.Cells.Width})

	help := zoneOf(t, compact, HelpZone{})
	assert.Equal(t, [2]int{72, 6}, [2]int{help.Cells.Col, help.Cells.Width})

	full := header(t, 120, []string{"Albums"}, layout.Full)
	place = zoneOf(t, full, BoxZone{})
	assert.Equal(t, [2]int{38, 44}, [2]int{place.Cells.Col, place.Cells.Width})
}

// TestDrawCrumbZones covers the parts of the breadcrumb a click goes back to.
//
// Each part before the current place takes the clicks on its own cells, and names how many places
// back it is. The current place takes no clicks, and the app name takes none either.
func TestDrawCrumbZones(t *testing.T) {
	t.Parallel()

	cv := header(t, 120, []string{"Albums", "Massive Attack", "Mezzanine"}, layout.Full)

	// " gofi › " is 9 cells, so Albums takes columns 9 to 14 and the artist starts at 18.
	albums := zoneOf(t, cv, CrumbZone{Up: 2})
	assert.Equal(t, layout.Rect{Col: 9, Row: 0, Width: 6, Height: 1}, albums.Cells)

	artist := zoneOf(t, cv, CrumbZone{Up: 1})
	assert.Equal(t, layout.Rect{Col: 18, Row: 0, Width: 14, Height: 1}, artist.Cells)

	for _, zone := range cv.Zones() {
		_, crumb := zone.Tag.(CrumbZone)
		assert.False(t, crumb && zone.Cells.Col > 32, "the current place takes no clicks")
	}
}

// TestDrawNote covers the note left of the help hint. It shows its first text that leaves a blank
// cell after the search box, ending 3 cells before the hint, and none where no text fits. The
// compact layout's box leaves less room than the full layout's.
func TestDrawNote(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)

	// tests lists a width and the note's texts with the header's right part they draw.
	tests := []struct {
		name  string
		want  string
		note  []string
		width int
		mode  layout.Mode
	}{
		{name: "the full note", width: 80, mode: layout.Compact, note: []string{"☾ 24 min", "☾"}, want: " ☾ 24 min   ? help  "},
		{name: "the short note", width: 80, mode: layout.Compact, note: []string{"☾ end of track", "☾"}, want: "        ☾   ? help  "},
		{name: "no room", width: 80, mode: layout.Compact, note: []string{"☾ end of track"}, want: "            ? help  "},
		{name: "the full layout", width: 120, mode: layout.Full, note: []string{"☾ end of track", "☾"}, want: " ☾ end of track   ? help  "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(tt.width, 1, pal.Base)
			Draw(cv, &Values{Crumbs: []string{"Albums"}, Note: tt.note, Box: Box{}}, tt.mode, pal)

			row := []rune(cv.Plain())
			assert.Equal(t, tt.want, string(row[len(row)-len([]rune(tt.want)):]))
		})
	}
}
