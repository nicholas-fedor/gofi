// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	coverstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/covers"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// smallNote is the player's note in half blocks.
var smallNote = []string{"   ▄    ", "   █▀▄  ", " ▄▄█ ▀  ", " ▀▀     "}

// pictureArt returns covers drawn in truecolor through kitty graphics.
//
// Parameters:
//   - t: the test.
//   - covers: the loader.
//
// Returns:
//   - *Artwork: the covers.
func pictureArt(t *testing.T, covers CoverLoader) *Artwork {
	t.Helper()

	a := truecolorArt(t, covers)
	a.gfx.protocol = graphics.Kitty

	return a
}

// surfaceTile returns what the player's tile of an album of the local files shows.
//
// Parameters:
//   - t: the test.
//   - a: the covers.
//   - album: the album's ref.
//   - th: the theme.
//
// Returns:
//   - *Tile: the tile.
func surfaceTile(t *testing.T, a *Artwork, album string, th *theme.Theme) *Tile {
	t.Helper()

	return a.Cover("local", album, playerSize, th.Color(theme.Surface))
}

// TestCoverStates covers what a tile shows as its cover loads:
//   - it says that the cover is loading before the load is asked for, and while it runs.
//   - it shows the cover once drawn.
//   - it shows the note for an album without a cover.
//   - it shows the note after a failed load, and while the wait to try again is over but no frame has
//     asked again.
func TestCoverStates(t *testing.T) {
	t.Parallel()

	covers := coverstest.Known()
	a := truecolorArt(t, covers)
	th := gofiTheme(t)
	fetcher := localFetcher(sourcemocks.NewMockArtFetcher(t))

	clock := time.Unix(1_000, 0)
	a.now = func() time.Time { return clock }

	assert.Equal(t, marked(markLoading), surfaceTile(t, a, coverstest.CoverRef, th))

	cmd := a.Fetch(th, playerWant(coverstest.CoverRef), fetcher)
	assert.Equal(t, marked(markLoading), surfaceTile(t, a, coverstest.CoverRef, th))

	collect(t, a, cmd)
	assert.NotEmpty(t, surfaceTile(t, a, coverstest.CoverRef, th).cells)

	collect(t, a, a.Fetch(th, playerWant(coverstest.BareRef), fetcher))
	assert.Equal(t, marked(markNote), surfaceTile(t, a, coverstest.BareRef, th))

	covers.Err = errOffline
	collect(t, a, a.Fetch(th, playerWant("failed"), fetcher))
	assert.Equal(t, marked(markNote), surfaceTile(t, a, "failed", th))

	clock = clock.Add(coverRetryWait)
	assert.Equal(t, marked(markNote), surfaceTile(t, a, "failed", th))
	assert.NotEmpty(t, a.waits, "drawing changes nothing")
}

// TestCoverArtlessSource covers a source that fetches no covers. Its tiles show the note, and the
// frame is drawn again once to show it. A source that fetches covers later loads them.
func TestCoverArtlessSource(t *testing.T) {
	t.Parallel()

	a := truecolorArt(t, coverstest.Known())
	th := gofiTheme(t)

	cmd := a.Fetch(th, playerWant(coverstest.CoverRef), localFetcher(nil))
	require.NotNil(t, cmd, "the frame is drawn again")

	collect(t, a, cmd)
	assert.Equal(t, marked(markNote), surfaceTile(t, a, coverstest.CoverRef, th))
	assert.Nil(t, a.Fetch(th, playerWant(coverstest.CoverRef), localFetcher(nil)), "once")

	collect(t, a, a.Fetch(th, playerWant(coverstest.CoverRef), localFetcher(sourcemocks.NewMockArtFetcher(t))))
	assert.NotEmpty(t, surfaceTile(t, a, coverstest.CoverRef, th).cells)
}

// TestNotePicture covers the note as a picture:
//   - until its picture is uploaded, an album's tile says that it is loading and a tile without an
//     album is blank.
//   - the tiles of one size share a picture, which is uploaded once.
//   - a tile that leaves the frame takes no picture from the others.
//   - the tile without an album shows it too.
//   - a new theme draws it again in the theme's colors.
func TestNotePicture(t *testing.T) {
	t.Parallel()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	a := pictureArt(t, coverstest.Known())
	th := themes[0]
	fetcher := localFetcher(sourcemocks.NewMockArtFetcher(t))
	pair := append(playerWant(coverstest.BareRef), playerWant("also bare")...)

	assert.Empty(t, collect(t, a, a.Fetch(th, pair, fetcher)), "neither album has a cover")
	assert.Equal(t, marked(markLoading), surfaceTile(t, a, coverstest.BareRef, th))
	assert.Equal(t, marked(markBlank), surfaceTile(t, a, "", th))

	assert.Equal(t, 1, strings.Count(collect(t, a, a.Fetch(th, pair, fetcher)), "a=T"))

	note := surfaceTile(t, a, coverstest.BareRef, th)
	require.NotZero(t, note.image)
	assert.Same(t, note, surfaceTile(t, a, "also bare", th))
	assert.Same(t, note, surfaceTile(t, a, "", th))

	assert.Empty(t, collect(t, a, a.Fetch(th, playerWant(""), fetcher)))
	assert.Contains(t, a.images.live, note.image)
	assert.Same(t, note, surfaceTile(t, a, "", th))

	collect(t, a, a.Fetch(themes[1], playerWant(""), fetcher))

	other := surfaceTile(t, a, "", themes[1])
	assert.NotEqual(t, note.image, other.image)
}

// TestNotePictureFailed covers a note whose picture could not be drawn, which shows in half blocks.
func TestNotePictureFailed(t *testing.T) {
	t.Parallel()

	a := pictureArt(t, coverstest.Known())
	th := gofiTheme(t)

	a.follow(th)
	a.waits[coverAlbum{source: "", album: ""}] = time.Now()

	assert.Equal(t, marked(markNote), surfaceTile(t, a, "", th))
}

// TestDrawIdleBlank covers the idle player before the note's picture is drawn. It shows the
// placeholder alone and not the note in half blocks.
func TestDrawIdleBlank(t *testing.T) {
	t.Parallel()

	pal := style.New(gofiTheme(t))
	cv := canvas.New(playerSize.Cols, playerSize.Rows, canvas.Style{})
	area := layout.Rect{Width: playerSize.Cols, Height: playerSize.Rows}
	DrawNowPlaying(cv, &area, &playback.State{}, marked(markBlank), &pal)

	assert.Empty(t, strings.TrimSpace(cv.Plain()))
	assert.Equal(t, pal.Art, cv.StyleAt(3, 1))
}

// TestDrawNote covers the note in half blocks, which grows with the tile. A tile smaller than 8 by 4
// cells shows none.
func TestDrawNote(t *testing.T) {
	t.Parallel()

	pal := style.New(gofiTheme(t))

	// tests lists each tile's size and the rows of its note.
	tests := []struct {
		// name names the case.
		name string
		// want are the tile's rows.
		want []string
		// size is the tile's size.
		size TileSize
	}{
		{name: "player", size: playerSize, want: smallNote},
		{name: "album card", size: cardSize, want: []string{
			"                ", "        ▄       ", "        ██▄     ", "        █ ▀█    ",
			"        █  ▀    ", "    ▄████       ", "     ▀▀▀        ", "                ",
		}},
		{name: "too small", size: TileSize{Cols: 6, Rows: 3}, want: []string{"      ", "      ", "      "}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(tt.size.Cols, tt.size.Rows, canvas.Style{})
			DrawCover(cv, &layout.Rect{Width: tt.size.Cols, Height: tt.size.Rows}, marked(markNote), &pal)

			assert.Equal(t, strings.Join(tt.want, "\n"), cv.Plain())
		})
	}

	large := canvas.New(nowViewSize.Cols, nowViewSize.Rows, canvas.Style{})
	DrawCover(large, &layout.Rect{Width: nowViewSize.Cols, Height: nowViewSize.Rows}, marked(markNote), &pal)

	ink := pal.Style(theme.TextDim, theme.ArtPlaceholder, false)
	assert.Equal(t, ink, large.StyleAt(16, 4), "the stem starts at twice the card's place")
	assert.Equal(t, ink, large.StyleAt(17, 4), "and is twice as wide")
	assert.Equal(t, pal.Art, large.StyleAt(15, 4))
}

// TestDrawLoading covers the text of a tile whose cover is loading. It shows in the middle of the
// tile, and not at all in a narrower tile.
func TestDrawLoading(t *testing.T) {
	t.Parallel()

	pal := style.New(gofiTheme(t))

	card := canvas.New(cardSize.Cols, cardSize.Rows, canvas.Style{})
	DrawCover(card, &layout.Rect{Width: cardSize.Cols, Height: cardSize.Rows}, marked(markLoading), &pal)

	assert.Equal(t, "    loading…    ", strings.Split(card.Plain(), "\n")[3])
	assert.Equal(t, pal.Style(theme.TextDim, theme.ArtPlaceholder, false), card.StyleAt(4, 3))

	narrow := canvas.New(7, 3, canvas.Style{})
	DrawCover(narrow, &layout.Rect{Width: 7, Height: 3}, marked(markLoading), &pal)

	assert.Empty(t, strings.TrimSpace(narrow.Plain()))
}
