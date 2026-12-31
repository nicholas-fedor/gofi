// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
	coverstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/covers"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// collect runs a command the covers started and hands every cover it loads back to them, and
// returns what the commands wrote to the terminal.
//
// Parameters:
//   - t: the test.
//   - a: the covers.
//   - cmd: the command, or nil.
//
// Returns:
//   - string: the sequences the commands wrote, in order.
func collect(t *testing.T, a *Artwork, cmd tea.Cmd) string {
	t.Helper()

	var written strings.Builder

	queue := []tea.Cmd{cmd}

	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case tea.RawMsg:
			// The program writes the sequence and then hands the message to the update loop.
			fmt.Fprint(&written, msg.Msg)

			_, _ = a.Update(msg)
		default:
			follow, ok := a.Update(msg)
			require.True(t, ok, "the covers take %T", msg)

			queue = append(queue, follow)
		}
	}

	return written.String()
}

// gofiTheme returns the default built-in theme, in which the boards are painted.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *theme.Theme: the theme.
func gofiTheme(t *testing.T) *theme.Theme {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	return themes[0]
}

// playerWant returns the player's cover of an album of the local files.
//
// Parameters:
//   - album: the album's ref.
//
// Returns:
//   - []Want: the tile.
func playerWant(album string) []Want {
	return []Want{{Source: source.LocalKey, Album: album, BG: theme.Surface, Size: playerSize}}
}

// localFetcher returns a fetcher that knows the covers of the local files alone.
//
// Parameters:
//   - src: the local files' covers.
//
// Returns:
//   - func(string) (source.ArtFetcher, source.Origin): the fetcher.
func localFetcher(src source.ArtFetcher) func(string) (source.ArtFetcher, source.Origin) {
	return localFetcherAt(src, 0)
}

// localFetcherAt returns a fetcher that knows the covers of the local files alone, at a revision.
//
// Parameters:
//   - src: the local files' covers.
//   - revision: the revision.
//
// Returns:
//   - func(string) (source.ArtFetcher, source.Origin): the fetcher.
func localFetcherAt(src source.ArtFetcher, revision int64) func(string) (source.ArtFetcher, source.Origin) {
	return func(key string) (source.ArtFetcher, source.Origin) {
		if key == source.LocalKey {
			return src, source.Origin{Key: key, Revision: revision}
		}

		return nil, source.Origin{Key: key}
	}
}

// awaited marks a tile as loading.
//
// Parameters:
//   - a: the covers.
//   - key: the tile.
func awaited(a *Artwork, key tileKey) {
	a.pending[key] = loading{cancel: func() {}, serial: 0}
}

// TestArtworkLoad covers a load, which marks its tile in flight. It loads the cover from the
// album's source under the generation's context, and draws it at the tile's size, in its depth and
// over its panel's color. A failed load draws nothing.
func TestArtworkLoad(t *testing.T) {
	t.Parallel()

	covers := coverstest.Known()
	a := truecolorArt(t, covers)
	src := sourcemocks.NewMockArtFetcher(t)
	key, ok := a.key(source.LocalKey, coverstest.CoverRef, nowViewSize, panelColor)
	require.True(t, ok)

	cmd := a.load(key, src, image.Point{})
	assert.Contains(t, a.pending, key)

	msg, isCover := cmd().(coverMsg)
	require.True(t, isCover)
	require.NoError(t, msg.err)
	assert.Equal(t, key, msg.key)
	assert.Equal(t, a.gen, msg.gen)
	assert.Equal(t, cellTile(render.Render(coverstest.Quadrants(), nowViewSize.Cols, nowViewSize.Rows, render.TrueColor, panelColor)),
		msg.tile)
	assert.Zero(t, msg.image)
	assert.Equal(t, []string{"local/" + coverstest.CoverRef}, covers.Loads)
	assert.Equal(t, []source.ArtFetcher{src}, covers.Srcs)

	covers.Err = errOffline

	msg, isCover = a.load(key, src, image.Point{})().(coverMsg)
	require.True(t, isCover)
	require.ErrorIs(t, msg.err, errOffline)
	assert.Nil(t, msg.tile)

	stale := a.load(key, src, image.Point{})
	a.bump()

	msg, isCover = stale().(coverMsg)
	require.True(t, isCover)
	require.ErrorIs(t, msg.err, context.Canceled, "a new generation cancels the loads in flight")
}

// TestArtworkLand covers landing tiles:
//   - a tile of the current generation is kept and leaves the loads in flight.
//   - an album without a cover is kept as none, so it is not loaded again.
//   - a load that failed for another reason keeps nothing, and the album waits 30 seconds.
//   - a tile of an older generation, drawn for colors the screen has left, is dropped.
//   - the outcome of a load the frame stopped waiting for is dropped, and its image ID goes back.
func TestArtworkLand(t *testing.T) {
	t.Parallel()

	a := truecolorArt(t, coverstest.Known())
	drawn := memoKey(1)
	tile := oneCell(panelColor)

	awaited(a, drawn)

	assert.True(t, a.land(&coverMsg{err: nil, tile: tile, key: drawn, gen: a.gen, image: 0}))
	assert.NotContains(t, a.pending, drawn)

	kept, ok := a.memo.get(drawn)
	require.True(t, ok)
	assert.Equal(t, tile, kept)

	bare := memoKey(2)
	awaited(a, bare)

	assert.True(t, a.land(&coverMsg{err: source.ErrNoArt, tile: nil, key: bare, gen: a.gen, image: 0}))

	_, ok = a.memo.get(bare)
	assert.True(t, ok, "an album without a cover is not asked again")
	assert.False(t, a.waiting(bare))

	clock := time.Unix(1_000, 0)
	a.now = func() time.Time { return clock }
	failed := memoKey(4)
	awaited(a, failed)

	assert.True(t, a.land(&coverMsg{err: errOffline, tile: nil, key: failed, gen: a.gen, image: 0}))

	_, ok = a.memo.get(failed)
	assert.False(t, ok, "a failed load keeps no tile")
	assert.True(t, a.waiting(failed))

	bigger := failed
	bigger.size = TileSize{Cols: 40, Rows: 20}
	assert.True(t, a.waiting(bigger), "the wait is the album's, at every size")

	clock = clock.Add(coverRetryWait)
	assert.False(t, a.waiting(failed), "the album is tried again once the wait is over")
	assert.Empty(t, a.waits)

	left := memoKey(5)
	a.images.live[7] = true

	assert.True(t, a.land(&coverMsg{err: nil, tile: tile, key: left, gen: a.gen, image: 7}))

	_, ok = a.memo.get(left)
	assert.False(t, ok, "a load the frame stopped waiting for keeps no tile")
	assert.NotContains(t, a.images.live, graphics.ID(7), "and gives its ID back")

	stale := memoKey(3)
	old := a.gen

	a.bump()

	assert.False(t, a.land(&coverMsg{err: nil, tile: tile, key: stale, gen: old, image: 0}))

	_, ok = a.memo.get(stale)
	assert.False(t, ok, "a stale tile is dropped")
}

// TestArtworkKittyLoad covers loading a kitty graphics tile:
//   - its key has the terminal's cell size, or a default one before the terminal gives it.
//   - the load takes an image ID and comes back as a raw message, which prints as the image's
//     upload. The tile is in flight until the program has written it, and drawn once it has.
//   - an image written for an older generation is deleted from the terminal.
//   - a failed load gives its ID back.
//   - a screen of 256 colors with every 8-bit ID in use loads nothing.
func TestArtworkKittyLoad(t *testing.T) {
	t.Parallel()

	covers := coverstest.Known()
	a := truecolorArt(t, covers)
	a.gfx.protocol = graphics.Kitty
	src := sourcemocks.NewMockArtFetcher(t)

	key, ok := a.key(source.LocalKey, coverstest.CoverRef, playerSize, panelColor)
	require.True(t, ok)
	assert.Equal(t, defaultCell, key.cell)

	a.gfx.answers.CellSize(9, 19)
	key, _ = a.key(source.LocalKey, coverstest.CoverRef, playerSize, panelColor)
	assert.Equal(t, graphics.Size{Width: 9, Height: 19}, key.cell)

	raw, isRaw := a.load(key, src, image.Point{})().(tea.RawMsg)
	require.True(t, isRaw)

	sent, isUpload := raw.Msg.(upload)
	require.True(t, isUpload)
	require.NotZero(t, sent.tile.image)
	assert.Contains(t, a.images.live, sent.tile.image)
	assert.Contains(t, fmt.Sprint(raw.Msg), "\x1b_G", "the program writes the image's sequence")

	_, drawn := a.memo.get(key)
	assert.False(t, drawn, "the tile is not drawn before its image is written")
	assert.Contains(t, a.pending, key, "and stays in flight until then")

	_, taken := a.Update(raw)
	require.True(t, taken, "the written image comes back to the covers")

	_, drawn = a.memo.get(key)
	assert.True(t, drawn, "the tile is drawn once the terminal holds its image")
	assert.NotContains(t, a.pending, key)

	staleKey := key
	staleKey.size = cardSize

	stale, _ := a.load(staleKey, src, image.Point{})().(tea.RawMsg)
	old, _ := stale.Msg.(upload)
	require.NotZero(t, old.tile.image)
	a.bump()

	_, taken = a.Update(stale)
	require.True(t, taken)
	assert.NotContains(t, a.images.live, old.tile.image, "an image of an older generation gives its ID back")
	assert.Contains(t, a.images.gone, old.tile.image, "and is deleted from the terminal")

	key, _ = a.key(source.LocalKey, coverstest.CoverRef, playerSize, panelColor)
	covers.Err = errOffline

	failed, isCover := a.load(key, src, image.Point{})().(coverMsg)
	require.True(t, isCover)
	require.NotZero(t, failed.image)
	assert.True(t, a.land(&failed))
	assert.NotContains(t, a.images.live, failed.image, "a failed load gives its ID back")

	narrow := truecolorArt(t, coverstest.Known())
	narrow.depth(colorprofile.ANSI256)
	narrow.gfx.protocol = graphics.Kitty

	for id := graphics.ID(narrowFirst); id <= narrowLast; id++ {
		narrow.images.live[id] = true
	}

	key, _ = narrow.key(source.LocalKey, coverstest.CoverRef, playerSize, panelColor)
	assert.Nil(t, narrow.load(key, src, image.Point{}), "no 8-bit ID is free")
	assert.NotContains(t, narrow.pending, key)
}

// TestLoadCoverPicture covers the cover of a kitty graphics tile that the art cache keeps as the
// tile's own picture.
//
// The cache's PNG file is sent as it is, and no pixels are loaded. A file of another size and every
// tile drawn from the whole cover have their pixels loaded and drawn.
func TestLoadCoverPicture(t *testing.T) {
	t.Parallel()

	card := TileSize{Cols: 16, Rows: 8}
	exact := image.NewRGBA(image.Rect(0, 0, 160, 160))
	draw.Draw(exact, exact.Bounds(), image.NewUniform(color.RGBA{R: 200, G: 40, B: 40, A: 255}), image.Point{}, draw.Src)

	covers := coverstest.Known()
	covers.Covers["exact"] = exact

	a := kittyArt(t, covers)
	src := sourcemocks.NewMockArtFetcher(t)

	key, ok := a.key(source.LocalKey, "exact", card, panelColor)
	require.True(t, ok)
	require.Equal(t, image.Pt(160, 160), key.picture())

	var file bytes.Buffer
	require.NoError(t, png.Encode(&file, exact))

	raw, isRaw := a.load(key, src, key.picture())().(tea.RawMsg)
	require.True(t, isRaw)
	assert.Contains(t, fmt.Sprint(raw.Msg), base64.StdEncoding.EncodeToString(file.Bytes())[:64],
		"the cache's file is sent as it is")
	assert.Equal(t, []string{"local/exact"}, covers.Pictures)
	assert.Empty(t, covers.Loads, "no pixels are loaded")

	other, _ := a.key(source.LocalKey, coverstest.CoverRef, card, panelColor)

	_, isRaw = a.load(other, src, other.picture())().(tea.RawMsg)
	require.True(t, isRaw)
	assert.Equal(t, []string{"local/" + coverstest.CoverRef}, covers.Loads, "a file of another size is drawn first")

	_, isRaw = a.load(key, src, image.Point{})().(tea.RawMsg)
	require.True(t, isRaw)
	assert.Equal(t, []string{"local/exact", "local/" + coverstest.CoverRef}, covers.Pictures,
		"a tile drawn from the whole cover asks for no file")
	assert.Len(t, covers.Loads, 2)

	covers.Err = errOffline
	delete(a.pending, key)

	failed, isCover := a.load(key, src, key.picture())().(coverMsg)
	require.True(t, isCover)
	require.ErrorIs(t, failed.err, errOffline)
}

// TestFetch covers loading the covers a frame shows:
//   - each cover loads from its album's source, once while it loads and not again once drawn.
//   - an album without a cover does not load again either.
//   - a source that fetches no covers never loads.
//   - covers without a loader load nothing.
func TestFetch(t *testing.T) {
	t.Parallel()

	covers := coverstest.Known()
	a := truecolorArt(t, covers)
	th := gofiTheme(t)
	src := sourcemocks.NewMockArtFetcher(t)
	fetcher := localFetcher(src)

	cmd := a.Fetch(th, playerWant(coverstest.CoverRef), fetcher)
	require.NotNil(t, cmd)
	assert.Nil(t, a.Fetch(th, playerWant(coverstest.CoverRef), fetcher), "a cover in flight is not asked for again")

	collect(t, a, cmd)
	assert.Equal(t, []string{"local/" + coverstest.CoverRef}, covers.Loads)
	assert.Same(t, src, covers.Srcs[0], "the cover comes from the album's own source")

	collect(t, a, a.Fetch(th, playerWant(coverstest.CoverRef), fetcher))
	collect(t, a, a.Fetch(th, playerWant(coverstest.BareRef), fetcher))
	collect(t, a, a.Fetch(th, playerWant(coverstest.BareRef), fetcher))
	assert.Equal(t, []string{"local/" + coverstest.CoverRef, "local/" + coverstest.BareRef}, covers.Loads,
		"a drawn cover and an album without one are not loaded again")

	unlisted := []Want{{Source: "subsonic:3", Album: coverstest.CoverRef, BG: theme.Surface, Size: playerSize}}
	collect(t, a, a.Fetch(th, unlisted, fetcher))
	assert.Len(t, covers.Loads, 2, "a source without covers loads none")

	assert.Nil(t, truecolorArt(t, nil).Fetch(th, playerWant(coverstest.CoverRef), fetcher))
}

// TestFetchEditedSource covers a source edited to another server while its covers show. A cover drawn, one
// missing, and one that failed are all loaded again, at the new revision, and none of them shows meanwhile. The source
// removed afterwards keeps showing the new server's cover.
func TestFetchEditedSource(t *testing.T) {
	t.Parallel()

	covers := coverstest.Known()
	a := truecolorArt(t, covers)
	th := gofiTheme(t)
	src := sourcemocks.NewMockArtFetcher(t)
	const failed = "failed"

	wanted := slices.Concat(playerWant(coverstest.CoverRef), playerWant(coverstest.BareRef))

	collect(t, a, a.Fetch(th, wanted, localFetcherAt(src, 0)))

	covers.Err = errOffline
	collect(t, a, a.Fetch(th, playerWant(failed), localFetcherAt(src, 0)))

	covers.Err = nil
	wanted = append(wanted, playerWant(failed)...)
	assert.Nil(t, a.Fetch(th, wanted, localFetcherAt(src, 0)), "every outcome is known")

	covers.Loads = nil
	cmd := a.Fetch(th, wanted, localFetcherAt(src, 1))

	for _, want := range wanted {
		assert.Equal(t, marked(markLoading), a.Cover(want.Source, want.Album, want.Size, th.Color(want.BG)), want.Album)
	}

	collect(t, a, cmd)
	assert.ElementsMatch(t,
		[]string{"local/" + coverstest.CoverRef, "local/" + coverstest.BareRef, "local/" + failed}, covers.Loads)
	assert.Equal(t, source.Origin{Key: source.LocalKey, Revision: 1}, covers.Origins[len(covers.Origins)-1])

	first := &wanted[0]
	drawn := a.Cover(first.Source, first.Album, first.Size, th.Color(first.BG))

	a.Fetch(th, wanted, func(key string) (source.ArtFetcher, source.Origin) { return nil, source.Origin{Key: key} })
	assert.Same(t, drawn, a.Cover(first.Source, first.Album, first.Size, th.Color(first.BG)))
}

// TestFetchCancelsLeftTiles covers a tile that leaves the frame while its cover loads, such as
// after a scroll.
//
// Its load is canceled, which spares reading a cover for nothing. The canceled load says nothing of
// the cover. The album does not wait to be tried again, and the tile loads anew once a frame shows
// it again.
func TestFetchCancelsLeftTiles(t *testing.T) {
	t.Parallel()

	covers := coverstest.Known()
	a := truecolorArt(t, covers)
	th := gofiTheme(t)
	fetcher := localFetcher(sourcemocks.NewMockArtFetcher(t))

	left := a.Fetch(th, playerWant(coverstest.CoverRef), fetcher)
	require.NotNil(t, left)
	require.Len(t, a.pending, 1)

	other := a.Fetch(th, playerWant(coverstest.BareRef), fetcher)
	require.Len(t, a.pending, 1, "the tile that left the frame no longer loads")

	collect(t, a, left)
	require.Len(t, covers.CtxErrs, 1)
	require.ErrorIs(t, covers.CtxErrs[0], context.Canceled, "the load of the tile that left was canceled")
	assert.Empty(t, a.waits, "a canceled load is no failure of the cover")
	assert.Len(t, a.pending, 1, "the canceled load leaves the other tile's load alone")

	collect(t, a, other)
	collect(t, a, a.Fetch(th, playerWant(coverstest.CoverRef), fetcher))
	assert.Equal(t, []string{
		"local/" + coverstest.CoverRef, "local/" + coverstest.BareRef, "local/" + coverstest.CoverRef,
	}, covers.Loads, "the tile loads once a frame shows it again")
	require.NoError(t, covers.CtxErrs[len(covers.CtxErrs)-1])
	assert.Empty(t, a.pending)
}

// TestFetchAhead covers a tile the frame does not show yet, such as a card a scroll would bring
// into view.
//
// Its cover waits while the cover of a tile the frame shows loads, and loads once that one has been
// delivered. A tile near the view that is drawn already stays marked as used.
func TestFetchAhead(t *testing.T) {
	t.Parallel()

	covers := coverstest.Known()
	a := truecolorArt(t, covers)
	th := gofiTheme(t)
	fetcher := localFetcher(sourcemocks.NewMockArtFetcher(t))
	wanted := []Want{
		{Source: source.LocalKey, Album: coverstest.CoverRef, BG: theme.Surface, Size: playerSize},
		{Source: source.LocalKey, Album: coverstest.BareRef, BG: theme.Surface, Size: playerSize, Ahead: true},
	}

	shown := a.Fetch(th, wanted, fetcher)
	require.Len(t, a.pending, 1, "the tile near the view waits for the one in view")

	collect(t, a, shown)
	assert.Equal(t, []string{"local/" + coverstest.CoverRef}, covers.Loads)

	collect(t, a, a.Fetch(th, wanted, fetcher))
	assert.Equal(t, []string{"local/" + coverstest.CoverRef, "local/" + coverstest.BareRef}, covers.Loads,
		"the tile near the view loads once the one in view has")

	near, ok := a.key(source.LocalKey, coverstest.BareRef, playerSize, th.Color(theme.Surface))
	require.True(t, ok)

	a.memo.clock += 10
	wanted[0] = Want{Source: source.LocalKey, Album: "an album still loading", BG: theme.Surface, Size: playerSize}

	_ = a.Fetch(th, wanted, fetcher)
	assert.Equal(t, a.memo.clock, a.memo.entries[near].used, "a drawn tile near the view is still marked as used")
}

// TestFetchSized covers the size each tile's cover is loaded at.
//
// A tile marked as sized on a terminal that draws pictures loads its cover at the tile's longer
// side in pixels, here 16 cells of 10 pixels. A tile without the mark and every tile of cells load
// the whole cover, from which the colors of such cells are averaged.
func TestFetchSized(t *testing.T) {
	t.Parallel()

	card := TileSize{Cols: 16, Rows: 8}
	fetcher := localFetcher(sourcemocks.NewMockArtFetcher(t))
	th := gofiTheme(t)
	want := func(sized bool) []Want {
		return []Want{{Source: source.LocalKey, Album: coverstest.CoverRef, BG: theme.Background, Size: card, Sized: sized}}
	}

	pictures := coverstest.Known()
	kitty := kittyArt(t, pictures)

	collect(t, kitty, kitty.Fetch(th, want(true), fetcher))
	assert.Equal(t, []image.Point{image.Pt(160, 160)}, pictures.Sizes)

	whole := coverstest.Known()
	kitty = kittyArt(t, whole)

	collect(t, kitty, kitty.Fetch(th, want(false), fetcher))
	assert.Equal(t, []image.Point{{}}, whole.Sizes)

	cells := coverstest.Known()
	blocks := truecolorArt(t, cells)

	collect(t, blocks, blocks.Fetch(th, want(true), fetcher))
	assert.Equal(t, []image.Point{{}}, cells.Sizes)
}

// TestFetchRetriesFailedCover covers a cover that failed to load for another reason than the album
// having none. The tile keeps the placeholder, and the next frames do not ask again until the wait
// ends, when a frame asks again and draws the cover.
func TestFetchRetriesFailedCover(t *testing.T) {
	t.Parallel()

	covers := coverstest.Known()
	covers.Err = errOffline
	a := truecolorArt(t, covers)
	th := gofiTheme(t)
	fetcher := localFetcher(sourcemocks.NewMockArtFetcher(t))

	clock := time.Unix(1_000, 0)
	a.now = func() time.Time { return clock }

	collect(t, a, a.Fetch(th, playerWant(coverstest.CoverRef), fetcher))
	require.Equal(t, []string{"local/" + coverstest.CoverRef}, covers.Loads)

	collect(t, a, a.Fetch(th, playerWant(coverstest.CoverRef), fetcher))
	assert.Len(t, covers.Loads, 1, "the cover is not asked again while it waits")

	covers.Err = nil
	clock = clock.Add(coverRetryWait)

	collect(t, a, a.Fetch(th, playerWant(coverstest.CoverRef), fetcher))
	assert.Len(t, covers.Loads, 2, "the cover is asked again once the wait is over")
	assert.Equal(t, 1, a.memo.count(), "and draws")
}

// TestFetchNewTheme covers a theme that changes while a cover loads. The load of the old theme is
// dropped when its tile is delivered, and the cover loads again over the new theme's panel.
func TestFetchNewTheme(t *testing.T) {
	t.Parallel()

	themes, err := theme.Builtin()
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(themes), 2)

	covers := coverstest.Known()
	a := truecolorArt(t, covers)
	fetcher := localFetcher(sourcemocks.NewMockArtFetcher(t))

	stale := a.Fetch(themes[0], playerWant(coverstest.CoverRef), fetcher)
	require.NotNil(t, stale)

	fresh := a.Fetch(themes[1], playerWant(coverstest.CoverRef), fetcher)
	require.NotNil(t, fresh, "the new theme asks for the cover again")

	collect(t, a, stale)
	assert.Zero(t, a.memo.count(), "the old theme's cover is dropped")

	collect(t, a, fresh)
	assert.Equal(t, 1, a.memo.count())
	assert.Len(t, covers.Loads, 2)

	surface, ok := themes[1].RGB(theme.Surface)
	require.True(t, ok)

	key, ok := a.key(source.LocalKey, coverstest.CoverRef, playerSize, surface)
	require.True(t, ok)

	_, drawn := a.memo.get(key)
	assert.True(t, drawn, "the cover is drawn over the new theme's panel")
	assert.True(t, slices.Contains(covers.CtxErrs, nil))
	assert.True(t, slices.ContainsFunc(covers.CtxErrs, func(err error) bool { return err != nil }),
		"the old theme's load was canceled")
}
