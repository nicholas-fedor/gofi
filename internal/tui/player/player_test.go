// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/icon"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
)

// TestMain points the home and XDG directories at a temporary directory, since the tests that run
// the whole TUI open a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// gofiPalette returns the palette of the default built-in theme.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *style.Palette: the palette.
func gofiPalette(t *testing.T) *style.Palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := style.New(themes[0])

	return &p
}

// mmss returns a duration of m minutes and s seconds.
//
// Parameters:
//   - m: the minutes.
//   - s: the seconds.
//
// Returns:
//   - time.Duration: the duration.
func mmss(m, s int) time.Duration {
	return time.Duration(m)*time.Minute + time.Duration(s)*time.Second
}

// designState is the sample playback state the design boards show, Mezzanine queued, its first
// track current and playing.
//
// Returns:
//   - playback.State: the state.
func designState() playback.State {
	// tracks lists the Mezzanine album tracks the design boards show, in queue order.
	tracks := []struct {
		title  string
		length time.Duration
	}{
		{"Dissolved Girl", mmss(6, 5)},
		{"Man Next Door", mmss(5, 55)},
		{"Black Milk", mmss(6, 20)},
		{"Mezzanine", mmss(5, 54)},
		{"Group Four", mmss(8, 13)},
		{"(Exchange)", mmss(4, 12)},
		{"Glory Box", mmss(5, 6)},
		{"Roads", mmss(5, 5)},
		{"Sour Times", mmss(4, 11)},
		{"La femme d’argent", mmss(7, 11)},
		{"Sexy Boy", mmss(4, 58)},
		{"Kelly Watch the Stars", mmss(3, 44)},
		{"All I Need", mmss(4, 28)},
	}

	queued := make([]queue.Entry, 0, len(tracks))
	for i, t := range tracks {
		queued = append(queued, queue.Entry{ID: uint64(i + 1), Item: queue.Item{
			Source: source.LocalKey, Title: t.title, Artist: "Massive Attack", Album: "Mezzanine", Year: 1998,
			Duration: t.length,
		}})
	}

	return playback.State{
		Queue: queued, Current: 1, Position: mmss(2, 7), Duration: mmss(6, 5), Volume: 0.72,
		Status: playback.StatusPlaying,
	}
}

// TestPlayingStar covers the star the player shows. It is filled while what plays has the favorite
// mark, and an outline otherwise.
func TestPlayingStar(t *testing.T) {
	t.Parallel()

	assert.Equal(t, icon.Star, (&Playing{Mark: style.GlyphFavorite}).Star())
	assert.Equal(t, icon.StarOutline, (&Playing{}).Star())
}

// TestCentered covers centering leaving the odd cell on the left and never starting before the
// span.
func TestCentered(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 1, centered(33, 31))
	assert.Equal(t, 5, centered(40, 31))
	assert.Equal(t, 0, centered(10, 20), "text wider than the span starts at its left edge")
}

// TestDrawBlock covers the block player of the compact board:
//   - the info block, with the favorite's mark after the title.
//   - the boxed controls, with the volume after them.
//   - the progress row below.
//   - the next track mirrored on the right.
//
// The controls, the volume, the bar, and the next track's rows take their zones. The columns past
// the controls are left for the next track.
func TestDrawBlock(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := designState()
	cv := canvas.New(80, 5, pal.Base)
	area, tr := InsetBlock(80, 0, 37)

	assert.Equal(t, layout.Rect{Col: 3, Row: 0, Width: 74, Height: 4}, area)
	assert.Equal(t, transport.Transport{Center: 37, Row: 1, Gap: transport.ModeGap, Edge: 0, Follows: transport.FollowsVolume, Boxed: true}, tr)

	free := DrawBlock(cv, &area, tr, &Playing{State: &st, Mark: style.GlyphFavorite}, pal)
	assert.Equal(t, [layout.BlockRows]int{43, 63, 43}, free)

	next, ok := st.Next()
	require.True(t, ok)

	lines := caption.TrackLines(&next, pal)
	DrawNextBlock(cv, free, area.Col+area.Width, 0, lines[:])

	assert.Equal(t, []string{
		"   Dissolved Girl *               ╭─────╮                       Man Next Door   ",
		"   Massive Attack         ⇄   ▏◀  │ ▐ ▌ │  ▶▕  ↻   ★    ♪ 72%  Massive Attack   ",
		"   Mezzanine · 1998               ╰─────╯                    Mezzanine · 1998   ",
		"   2:07 ━━━━━━━━━━━━━━━━━━━━━━●───────────────────────────────────────── 6:05   ",
	}, strings.Split(cv.Plain(), "\n")[:4])

	zones := cv.Zones()
	for _, want := range []struct {
		tag any
		col int
		row int
	}{
		{tag: transport.ControlZone{Key: "s"}, col: 26, row: 1},
		{tag: transport.ControlZone{Key: "space"}, col: 37, row: 0},
		{tag: transport.FavoriteZone{}, col: 51, row: 1},
		{tag: transport.VolumeZone{}, col: 56, row: 1},
		{tag: SeekZone{}, col: 30, row: 3},
		{tag: QueueViewZone{}, col: 70, row: 0},
	} {
		zone, found := zones.At(want.col, want.row)
		require.True(t, found, "%v", want.tag)
		assert.Equal(t, want.tag, zone.Tag)
	}
}

// TestDrawBlockIdle covers the block player with nothing current. It shows the idle title and hint,
// the controls with no volume, and the empty bar, which takes no seek zone.
func TestDrawBlockIdle(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	idle := playback.State{Volume: 1}
	cv := canvas.New(60, 5, pal.Base)
	area, tr := InsetBlock(60, 0, 30)

	DrawBlock(cv, &area, tr, &Playing{State: &idle}, pal)

	assert.Equal(t, []string{
		"  Nothing playing          ╭─────╮                          ",
		"  Pick something   ⇄   ▏◀  │  ▶  │  ▶▕  ↻   ☆               ",
		"  from your library        ╰─────╯                          ",
		"       ──────────────────────────────────────────────       ",
	}, strings.Split(cv.Plain(), "\n")[:4])

	_, found := cv.Zones().At(20, 3)
	assert.False(t, found, "the empty bar does not seek")
}

// TestDrawIdleHint covers the idle hint on the album's row where it fits. Where that row is too
// short, the hint flows from the artist's row on to the album's. It is cut only where it still
// does not fit.
func TestDrawIdleHint(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	// tests lists where each row ends with the rows the hint takes.
	tests := []struct {
		// name names the case.
		name string
		// ends are the first columns right of the space for each row.
		ends [layout.BlockRows]int
		// want are the rows.
		want []string
	}{
		{
			name: "room", ends: [layout.BlockRows]int{40, 40, 40},
			want: []string{"", "", "Pick something from your library"},
		},
		{
			name: "flows", ends: [layout.BlockRows]int{20, 16, 20},
			want: []string{"", "Pick something", "from your library"},
		},
		{
			name: "cut", ends: [layout.BlockRows]int{10, 5, 10},
			want: []string{"", "Pick", "something…"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(40, layout.BlockRows, pal.Base)
			drawIdleHint(cv, 0, 0, tt.ends, pal)

			rows := strings.Split(cv.Plain(), "\n")
			for i, want := range tt.want {
				assert.Equal(t, want, strings.TrimRight(rows[i], " "), "row %d", i)
			}

			assert.Equal(t, pal.Dim, cv.StyleAt(0, layout.BlockRows-1))
		})
	}
}

// TestDrawInfoLine covers the info line cutting the artist short where the span runs out.
func TestDrawInfoLine(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := designState()
	cv := canvas.New(30, 1, pal.Base)

	drawInfoLine(cv, 0, 0, 30, &st, pal)
	assert.Equal(t, "Dissolved Girl · Massive Atta…", cv.Plain())
	assert.Equal(t, pal.Title, cv.StyleAt(0, 0))
}

// TestInfoEnds covers where the info rows of a block player end beside icons, at each size the
// boards draw them.
//
// The rows end two cells before the play/pause button, and the artist row ends two cells before
// shuffle.
func TestInfoEnds(t *testing.T) {
	t.Parallel()

	// tests lists the controls of a block player with the columns its info rows end at.
	tests := []struct {
		name         string
		tr           transport.Transport
		info, artist int
	}{
		{
			name: "120x36", tr: transport.Transport{Center: 59, Row: 2, Gap: transport.WideModeGap, Edge: 0, Follows: transport.FollowsVolume, Boxed: true},
			info: 54, artist: 46,
		},
		{
			name: "200x50", tr: transport.Transport{Center: 99, Row: 2, Gap: transport.WideModeGap, Edge: 0, Follows: transport.FollowsVolume, Boxed: true},
			info: 94, artist: 86,
		},
		{
			name: "80x24", tr: transport.Transport{Center: 37, Row: 2, Gap: transport.ModeGap, Edge: 0, Follows: transport.FollowsVolume, Boxed: true},
			info: 32, artist: 24,
		},
		{
			name: "mini 120x10", tr: transport.Transport{Center: 60, Row: 2, Gap: transport.ModeGap, Edge: 0, Follows: transport.FollowsVolume, Boxed: true},
			info: 55, artist: 47,
		},
		{
			name: "mini 44x30", tr: transport.Transport{Center: 22, Row: 2, Gap: transport.ModeGap, Edge: 0, Follows: transport.FollowsVolume, Boxed: true},
			info: 17, artist: 9,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, [layout.BlockRows]int{tt.info, tt.artist, tt.info}, infoEnds(tt.tr))
		})
	}
}

// TestLoadingMarkStyle covers the loading mark drawing in the accent where the elapsed time draws
// muted. That is in the progress row and beside the controls of the lowest player. The elapsed
// time comes back once the track has opened.
func TestLoadingMarkStyle(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := designState()
	st.Loading = true

	row := canvas.New(40, 1, pal.Base)
	drawProgress(row, 0, 0, 40, &st, transport.EndLength, pal)
	require.True(t, strings.HasPrefix(row.Plain(), "◐ loading ━"), row.Plain())
	assert.Equal(t, pal.Accent, row.StyleAt(0, 0), "the mark is in the accent")

	low := canvas.New(49, 1, pal.Base)
	tr := transport.Transport{
		Center: 30, Row: 0, Gap: transport.ModeGap, Edge: 49, Follows: transport.FollowsTimes, Boxed: false,
	}
	transport.DrawTimes(low, tr, layout.Margin, &st, transport.EndLength, pal)
	require.True(t, strings.HasPrefix(low.Plain(), "  ◐ loading"), low.Plain())
	assert.Equal(t, pal.Accent, low.StyleAt(layout.Margin, 0))

	st.Loading = false

	row = canvas.New(40, 1, pal.Base)
	drawProgress(row, 0, 0, 40, &st, transport.EndLength, pal)
	assert.NotContains(t, row.Plain(), style.GlyphLoading, "the elapsed time is back")
	assert.Equal(t, pal.Muted, row.StyleAt(0, 0))
}

// TestDrawDivider covers the rule above the player. It is labeled "Now playing" from 80 columns
// and bare below that.
func TestDrawDivider(t *testing.T) {
	t.Parallel()

	// labelRule is the rule's length after the label in the narrowest labeled window.
	labelRule := layout.LabelMinWidth - layout.Margin - canvas.Width(NowPlayingLabel)

	// tests covers the narrowest labeled window and one column narrower.
	tests := []struct {
		name  string
		want  string
		width int
	}{
		{
			name:  "labeled",
			width: layout.LabelMinWidth,
			want:  strings.Repeat("─", layout.Margin) + NowPlayingLabel + strings.Repeat("─", labelRule),
		},
		{
			name:  "bare",
			width: layout.LabelMinWidth - 1,
			want:  strings.Repeat("─", layout.LabelMinWidth-1),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pal := gofiPalette(t)
			cv := canvas.New(tt.width, 1, pal.Base)

			DrawDivider(cv, 0, pal)

			assert.Equal(t, tt.want, cv.Plain())
			assert.Equal(t, pal.Border, cv.StyleAt(0, 0), "the rule")
		})
	}
}

// TestDrawNextLabel covers the "Next" label at the right of the divider, mirroring "Now playing" at
// the left. The label's cells take the zone that opens the Queue view.
func TestDrawNextLabel(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(100, 14, pal.Base)

	DrawDivider(cv, 10, pal)
	DrawNextLabel(cv, 10, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "── Now playing ───────────────────────────────────────────────────────────────────────────── Next ──", rows[10])

	zones := cv.Zones()

	zone, found := zones.At(94, 10)
	require.True(t, found)
	assert.Equal(t, QueueViewZone{}, zone.Tag)

	_, found = zones.At(98, 10)
	assert.False(t, found, "the rule past the label")
}
