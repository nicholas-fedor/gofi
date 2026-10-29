// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// noFavorites marks nothing as a favorite.
type noFavorites struct{}

// favoriteRefs marks the album and the tracks whose Refs it holds as favorites.
type favoriteRefs map[string]bool

// Album reports that no album is a favorite.
func (noFavorites) Album(*media.Album) bool { return false }

// Track reports that no track is a favorite.
func (noFavorites) Track(*media.Track) bool { return false }

// Album reports whether the album's Ref is marked.
func (f favoriteRefs) Album(album *media.Album) bool { return f[album.Ref] }

// Track reports whether the track's Ref is marked.
func (f favoriteRefs) Track(track *media.Track) bool { return f[track.Ref] }

// boardState returns the album detail as the board shows it: the album's tracks loaded and the
// cursor on Man Next Door.
func boardState(t *testing.T) *State {
	t.Helper()

	s := loaded(t, mocks.NewMockControls(t), detail.TrackRows(designtest.DetailPanel().Height))
	s.list.Pos.Cursor = designtest.DetailCursor

	return s
}

// detailCanvas draws s in a panel of the given size at the origin of a canvas that size.
func detailCanvas(t *testing.T, s *State, st *playback.State, width, height int) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(width, height, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: width, Height: height}

	Draw(cv, &area, st, s, &Look{Favorites: noFavorites{}, Cover: nil}, pal)

	return cv
}

// TestDrawMatchesBoard covers the album panel reproducing the album detail board, cut from its
// frame:
//   - the art placeholder.
//   - the title with the back hint.
//   - the artist.
//   - the meta row.
//   - the buttons.
//   - the track table with the playing marker.
//   - the count and length in the bottom border.
//
// It draws at the panel's offset in a 120x36 window, where every cell outside the panel stays
// blank. It also draws at the origin of a canvas the panel's size.
func TestDrawMatchesBoard(t *testing.T) {
	t.Parallel()

	panel := designtest.DetailPanel()
	want := designtest.Region(t, designtest.DetailBoard, &panel)
	st := designtest.DetailPlayback(source.LocalKey)
	s := boardState(t)

	t.Run("at the origin", func(t *testing.T) {
		t.Parallel()

		got := detailCanvas(t, s, &st, panel.Width, panel.Height).Plain()

		assert.Equal(t, strings.Join(want, "\n"), got)
	})

	t.Run("at the board's offset", func(t *testing.T) {
		t.Parallel()

		pal := designtest.Palette(t)
		cv := canvas.New(120, 36, pal.Base)
		area := designtest.DetailPanel()

		Draw(cv, &area, &st, s, &Look{Favorites: noFavorites{}, Cover: nil}, pal)

		for row, line := range strings.Split(cv.Plain(), "\n") {
			cells := []rune(line)

			if row < area.Row || row >= area.Row+area.Height {
				assert.Equal(t, strings.Repeat(" ", 120), line, "row %d", row)

				continue
			}

			assert.Equal(t, want[row-area.Row], string(cells[area.Col:area.Col+area.Width]), "row %d", row)
			assert.Equal(t, strings.Repeat(" ", area.Col), string(cells[:area.Col]), "row %d", row)
		}
	})
}

// TestDrawStyles covers the colors the board gives each part of the panel. Each run
// of text is matched together with the style that starts it, so digits inside the escape
// sequences never match.
func TestDrawStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	panel := designtest.DetailPanel()
	st := designtest.DetailPlayback(source.LocalKey)
	rows := strings.Split(detailCanvas(t, boardState(t), &st, panel.Width, panel.Height).Render(), "\n")

	header := pal.Style(theme.TextMuted, theme.Background, true)
	button := pal.Style(theme.Text, theme.SurfaceAlt, false)
	edge := pal.Style(theme.BorderFocus, theme.Background, false)

	// tests lists the runs on a row of the panel, each with the style the board draws it in.
	tests := []struct {
		name string
		want string
		row  int
	}{
		{"art placeholder", designtest.SGR(pal.Art) + strings.Repeat(" ", detail.Tile().Cols) + designtest.SGR(pal.Base) + " ", 2},
		{"title", designtest.SGR(pal.Title) + "Mezzanine" + designtest.SGR(pal.Base), 2},
		{"back hint", designtest.SGR(pal.Dim) + detail.BackHint, 2},
		{"artist", designtest.SGR(pal.Accent) + "Massive Attack" + designtest.SGR(pal.Base), 3},
		{"meta", designtest.SGR(pal.Muted) + "1998  ·  Trip hop  ·  11 tracks  ·  63 min" + designtest.SGR(pal.Base), 5},
		{"format", designtest.SGR(pal.Dim) + "FLAC · 16-bit · 44.1 kHz" + designtest.SGR(pal.Base), 6},
		{"play", designtest.SGR(pal.Style(theme.AccentFg, theme.Accent, true)) + " " + style.GlyphPlay + " Play " + designtest.SGR(pal.Base), 8},
		{"shuffle", designtest.SGR(button) + " " + style.GlyphShuffle + " Shuffle " + designtest.SGR(pal.Base), 8},
		{"add", designtest.SGR(button) + " + Add to queue " + designtest.SGR(pal.Base), 8},
		{"number header", designtest.SGR(header) + "#" + designtest.SGR(pal.Base), 11},
		{"title header", designtest.SGR(header) + "Title" + designtest.SGR(pal.Base), 11},
		{"length header", designtest.SGR(header) + "Length" + designtest.SGR(pal.Base), 11},
		{"rule", designtest.SGR(pal.Border) + strings.Repeat(style.GlyphRule, 93) + designtest.SGR(pal.Base) + " ", 12},
		{"number and track", designtest.SGR(pal.Dim) + "1" + designtest.SGR(pal.Text) + "  Angel ", 13},
		{"length", designtest.SGR(pal.Muted) + "6:18" + designtest.SGR(pal.Base), 13},
		{"marker", designtest.SGR(pal.Style(theme.Playing, theme.Background, false)) + style.GlyphPlaying + designtest.SGR(pal.Base), 18},
		{"playing", designtest.SGR(pal.Style(theme.Playing, theme.Background, true)) + "Dissolved Girl" + designtest.SGR(pal.Base), 18},
		{"cursor", designtest.SGR(pal.Cursor) + "   7  " + designtest.SGR(pal.CursorBold) + "Man Next Door" + designtest.SGR(pal.Cursor), 19},
		{"cursor end", "5:55" + designtest.SGR(pal.Base) + " " + designtest.SGR(edge) + style.EdgeVertical, 19},
	}

	for _, tt := range tests {
		assert.Contains(t, rows[tt.row], tt.want, tt.name)
	}
}

// TestDrawMarksOnlyThePlayingSource covers the playing marker showing only while the
// current item plays from the album's own source, even when another source holds a track with
// the same Ref.
func TestDrawMarksOnlyThePlayingSource(t *testing.T) {
	t.Parallel()

	// tests lists the source the current item plays from and whether the row is marked.
	tests := []struct {
		name   string
		source string
		marked bool
	}{
		{"same source", source.LocalKey, true},
		{"another source", "subsonic:3", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := designtest.DetailPlayback(tt.source)
			rows := strings.Split(detailCanvas(t, boardState(t), &st, 96, 29).Plain(), "\n")

			assert.Equal(t, tt.marked, strings.HasPrefix(rows[18], style.EdgeVertical+style.GlyphPlaying))
		})
	}
}

// TestDrawNotes covers the row the track table shows while the tracks load and after they
// failed to. The album's own count and length sit in the bottom border until the tracks land.
func TestDrawNotes(t *testing.T) {
	t.Parallel()

	waiting, _ := newDetail(t, mocks.NewMockControls(t))

	failed, _ := newDetail(t, mocks.NewMockControls(t))
	failed.list.Err = errDetailGone

	// tests lists each state and the row below the table's rule.
	tests := []struct {
		state *State
		name  string
		want  string
	}{
		{waiting, "loading", style.GlyphLoading + table.LoadingTracks + style.GlyphPending},
		{failed, "failed", style.GlyphFailed + table.FailedCopy + style.Separator + keymap.Refresh},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := playback.State{}
			rows := strings.Split(detailCanvas(t, tt.state, &st, 96, 29).Plain(), "\n")

			assert.Equal(t, "│      "+tt.want, strings.TrimRight(rows[13], " │"))
			assert.Equal(t, strings.Repeat(" ", 94), rows[14][len(style.EdgeVertical):len(rows[14])-len(style.EdgeVertical)])
			assert.Contains(t, rows[28], " 11 tracks · 63:23 ")
			assert.Contains(t, rows[5], "1998  ·  Trip hop  ·  11 tracks  ·  63 min")
			assert.Equal(t, "│"+strings.Repeat(" ", 94)+"│", rows[6], "no format before the tracks load")
		})
	}
}

// TestDrawStaysInside covers the view drawing nothing outside its panel, from panels
// too low for any content to panels with a few tracks.
func TestDrawStaysInside(t *testing.T) {
	t.Parallel()

	sizes := []struct {
		width  int
		height int
	}{
		{24, 6}, {24, 12}, {24, 14}, {40, 14}, {60, 20}, {80, 17},
	}

	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			t.Parallel()

			pal := designtest.Palette(t)
			st := designtest.DetailPlayback(source.LocalKey)
			cv := canvas.New(size.width+4, size.height+4, pal.Base)
			area := layout.Rect{Col: 2, Row: 2, Width: size.width, Height: size.height}

			Draw(cv, &area, &st, boardState(t), &Look{Favorites: noFavorites{}, Cover: nil}, pal)

			for row, line := range strings.Split(cv.Plain(), "\n") {
				cells := []rune(line)
				inside := row >= area.Row && row < area.Row+area.Height

				if !inside {
					assert.Equal(t, strings.Repeat(" ", len(cells)), line, "row %d", row)

					continue
				}

				assert.Equal(t, "  ", string(cells[:area.Col]), "row %d", row)
				assert.Equal(t, "  ", string(cells[area.Col+area.Width:]), "row %d", row)
			}
		})
	}
}

// narrowestInside is the narrowest inside of a panel a detail draws in, from the album detail
// board: the number, one title cell and the length.
const narrowestInside = 16

// TestDrawNarrow covers the narrowest panel that shows the album, whose table keeps the number,
// one title cell and the length. It also covers a panel one cell narrower, which stays empty
// inside its border.
func TestDrawNarrow(t *testing.T) {
	t.Parallel()

	height := designtest.DetailPanel().Height
	st := designtest.DetailPlayback(source.LocalKey)
	narrowest := narrowestInside + style.BorderCells

	rows := strings.Split(detailCanvas(t, boardState(t), &st, narrowest, height).Plain(), "\n")

	assert.Equal(t, "│   #  …  Length │", rows[11])
	assert.Equal(t, "│   1  …    6:18 │", rows[13])

	rows = strings.Split(detailCanvas(t, boardState(t), &st, narrowest-1, height).Plain(), "\n")

	for row := 1; row < height-1; row++ {
		assert.Equal(t, "│"+strings.Repeat(" ", narrowestInside-1)+"│", rows[row], "row %d", row)
	}
}

// TestDrawFavorites covers the favorite's mark after the title of a favorite album and in the
// marker column of each favorite track.
func TestDrawFavorites(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	panel := designtest.DetailPanel()
	st := playback.State{}
	cv := canvas.New(panel.Width, panel.Height, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: panel.Width, Height: panel.Height}
	favs := favoriteRefs{"mezzanine": true, "mezzanine/01": true}

	Draw(cv, &area, &st, boardState(t), &Look{Favorites: favs, Cover: nil}, pal)

	rows := strings.Split(cv.Plain(), "\n")

	assert.Contains(t, rows[2], "Mezzanine "+style.GlyphFavorite)
	assert.True(t, strings.HasPrefix(rows[13], style.EdgeVertical+style.GlyphFavorite), rows[13])
	assert.False(t, strings.HasPrefix(rows[14], style.EdgeVertical+style.GlyphFavorite), rows[14])
}
