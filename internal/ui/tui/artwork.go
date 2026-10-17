// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"image"
	"image/color"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/art"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/graphics"
)

// CoverLoader loads album covers, as the art cache does: from its disk, or else from the
// album's source.
type CoverLoader interface {
	// Load returns an album's cover.
	//
	// Parameters:
	//   - ctx: bounds the wait.
	//   - src: the album's source.
	//   - key: the source's key, such as "local" or "navidrome:3".
	//   - album: the album's Ref in its source.
	//
	// Returns:
	//   - [image.Image]: the cover, which the caller must not change.
	//   - error: [sources.ErrNoArt] for an album without a cover, or the failure to load it.
	Load(ctx context.Context, src sources.ArtFetcher, key, album string) (image.Image, error)
}

// artwork holds the covers the TUI draws in its art tiles: the tiles drawn so far, the loads in
// flight, the albums whose covers failed to load and wait to be tried again, the terminal's
// color depth, and the generation of the loads. A theme or color depth that changes starts a new
// generation, which cancels the loads of the one before it and drops the tiles they draw when
// they land, because those tiles show colors the screen has left.
//
// An artwork holds no lock, so only the update loop may use it. Loads run outside the loop and
// hand their tiles back to it as a coverMsg.
type artwork struct {
	// parent is the context every generation's context derives from, the TUI's root context.
	parent context.Context //nolint:containedctx // Every generation derives from the TUI's own lifetime.
	// ctx bounds the loads of the current generation.
	ctx context.Context //nolint:containedctx // A generation's loads stop together when the next one starts.
	// loader loads the covers, or nil to draw none.
	loader CoverLoader
	// cancel ends ctx.
	cancel context.CancelFunc
	// theme is the theme the current generation draws for.
	theme *theme.Theme
	// memo keeps the tiles drawn so far.
	memo *tileMemo
	// images hands out the IDs of the kitty graphics images the tiles upload.
	images *imagePool
	// pending holds the tiles the current generation is loading.
	pending map[tileKey]bool
	// waits holds when each album whose cover failed to load for another reason than having
	// none may be tried again.
	waits map[coverAlbum]time.Time
	// now reads the clock the waits count from.
	now func() time.Time
	// icons are the pictures of the player's shuffle and repeat icons.
	icons modeIcons
	// gfx is how the terminal draws covers.
	gfx coverGraphics
	// gen counts the generations, starting at 1.
	gen uint64
	// profile is the color depth tiles are drawn in, or 0 until the terminal's is known or when
	// it has fewer than 256 colors, which draws no covers.
	profile art.Profile
}

// coverAlbum names an album of a source, whose cover the tiles of every size show.
type coverAlbum struct {
	// source is the key of the album's source.
	source string
	// album is the album's Ref in its source.
	album string
}

// coverMsg delivers a tile a load drew, or why it drew none.
type coverMsg struct {
	// err is why the cover could not be loaded, or nil.
	err error
	// tile is the drawn cover, or nil when err is set.
	tile *artTile
	// upload sends the tile's kitty graphics image to the terminal, or is "" for cells.
	upload string
	// key names the tile.
	key tileKey
	// gen is the generation the load ran in.
	gen uint64
	// image is the ID the load drew its kitty graphics image under, or 0 for cells.
	image graphics.ID
}

// coverRetryWait is how long an album whose cover failed to load waits before its tiles try
// again, so a server that is down is not asked on every frame.
const coverRetryWait = 30 * time.Second

// newArtwork returns the covers of a TUI that knows no color depth yet, so it draws none until
// the terminal reports one.
//
// Parameters:
//   - ctx: the context every generation of loads derives from. Canceling it ends them all.
//   - loader: loads the covers, or nil to draw none.
//
// Returns:
//   - *artwork: the covers, in their first generation.
func newArtwork(ctx context.Context, loader CoverLoader) *artwork {
	genCtx, cancel := context.WithCancel(ctx)

	return &artwork{
		parent: ctx, ctx: genCtx, cancel: cancel, loader: loader, theme: nil, memo: newTileMemo(),
		images: newImagePool(), pending: map[tileKey]bool{}, waits: map[coverAlbum]time.Time{}, now: time.Now,
		gen: 1, profile: 0, gfx: newCoverGraphics(), icons: modeIcons{tiles: nil, made: modeIconsFor{}},
	}
}

// artMsg takes in the terminal's color depth and the tiles loads drew. A load that failed for
// another reason than the album having no cover is logged, and its tile keeps the placeholder.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the upload of a kitty graphics image a load drew, or nil.
//   - bool: whether the message was one of the covers'.
func (m *Model) artMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.ColorProfileMsg:
		m.view.artwork.depth(msg.Profile)

		return nil, true
	case coverMsg:
		upload, taken := m.view.artwork.land(&msg)
		if taken && msg.err != nil && !errors.Is(msg.err, sources.ErrNoArt) {
			m.log.Debug().Err(msg.err).Str("source", msg.key.source).Msg("could not load a cover")
		}

		return upload, true
	default:
		return nil, false
	}
}

// bump starts a new generation: it cancels the loads in flight, whose tiles are dropped when
// they land.
func (a *artwork) bump() {
	a.cancel()

	//nolint:fatcontext // Every generation derives from parent, never from the one before it.
	a.ctx, a.cancel = context.WithCancel(a.parent)
	a.gen++

	a.pending = map[tileKey]bool{}
}

// depth takes the terminal's color depth: truecolor draws covers in 24-bit color and 256 colors
// in the nearest colors of the xterm palette, while fewer colors draw none. A depth that changes
// starts a new generation.
//
// Parameters:
//   - profile: the terminal's color profile.
func (a *artwork) depth(profile colorprofile.Profile) {
	var next art.Profile

	switch profile {
	case colorprofile.TrueColor:
		next = art.TrueColor
	case colorprofile.ANSI256:
		next = art.ANSI256
	default:
		// The 16 ANSI colors, and terminals without color, keep the placeholders.
	}

	if next != a.profile {
		a.profile = next
		a.bump()
	}
}

// follow takes the theme the screen is painted in, starting a new generation when it changes.
//
// Parameters:
//   - th: the theme.
func (a *artwork) follow(th *theme.Theme) {
	if th != a.theme {
		a.theme = th
		a.bump()
	}
}

// key returns the key of a tile the current generation can draw: an album with a ref, in a color
// depth of 256 colors or more, over a panel of a fixed color, once the protocol it draws with
// is known. A theme that draws on the terminal's own background, such as the Terminal theme,
// keeps the placeholder. A kitty graphics or sixel tile is drawn for the terminal's cell size.
//
// Parameters:
//   - source: the key of the album's source.
//   - album: the album's Ref, or "" when unknown.
//   - size: the tile's size.
//   - bg: the color of the panel behind the tile.
//
// Returns:
//   - tileKey: the key.
//   - bool: false when the tile keeps the placeholder.
func (a *artwork) key(source, album string, size tileSize, bg color.Color) (tileKey, bool) {
	back, fixed := bg.(color.RGBA)
	if a == nil || a.loader == nil || album == "" || !fixed {
		return tileKey{}, false
	}

	if a.profile == 0 || a.gfx.protocol == 0 {
		return tileKey{}, false
	}

	key := tileKey{
		source: source, album: album, size: size, profile: a.profile, bg: back, protocol: a.gfx.protocol,
		cell: graphics.Size{Width: 0, Height: 0},
	}

	if key.protocol != graphics.Blocks {
		key.cell = a.gfx.answers.Cell
		if !key.cell.Known() {
			key.cell = defaultCell
		}
	}

	return key, true
}

// land keeps the tile a load drew, or remembers that the album has none to show, so it is not
// loaded again while the memo keeps it, and uploads a kitty graphics image the tile shows. A
// load that failed for another reason keeps nothing, and the album waits coverRetryWait before
// its tiles try again. A tile of an older generation is dropped. The image ID of a tile that
// is not kept goes back to the pool.
//
// Parameters:
//   - msg: the load's outcome.
//
// Returns:
//   - tea.Cmd: the upload of the tile's image, or nil.
//   - bool: whether the outcome was taken in, false for a stale one.
func (a *artwork) land(msg *coverMsg) (tea.Cmd, bool) {
	if msg.gen != a.gen {
		a.images.free(msg.image)

		return nil, false
	}

	delete(a.pending, msg.key)

	album := coverAlbum{source: msg.key.source, album: msg.key.album}
	if msg.err != nil && !errors.Is(msg.err, sources.ErrNoArt) {
		a.images.free(msg.image)

		a.waits[album] = a.now().Add(coverRetryWait)

		return nil, true
	}

	delete(a.waits, album)

	if msg.tile == nil {
		a.images.free(msg.image)
	}

	a.memo.put(msg.key, msg.tile)

	if msg.upload == "" {
		return nil, true
	}

	return tea.Raw(msg.upload), true
}

// load starts loading one tile under the current generation, marking it in flight. The command
// loads the cover and draws it at the tile's size, outside the update loop.
//
// Parameters:
//   - key: the tile, from key.
//   - src: the album's source.
//
// Returns:
//   - tea.Cmd: the command, whose message is a coverMsg.
func (a *artwork) load(key tileKey, src sources.ArtFetcher) tea.Cmd {
	ctx, gen, loader, term := a.ctx, a.gen, a.loader, a.gfx.term

	var id graphics.ID

	if key.protocol == graphics.Kitty {
		id = a.images.take(key.profile)
		if id == 0 {
			return nil
		}
	}

	a.pending[key] = true

	return func() tea.Msg {
		img, err := loader.Load(ctx, src, key.source, key.album)
		if err != nil {
			return coverMsg{err: err, tile: nil, upload: "", key: key, gen: gen, image: id}
		}

		tile, upload, err := paintCover(img, &key, id, term)

		return coverMsg{err: err, tile: tile, upload: upload, key: key, gen: gen, image: id}
	}
}

// playing returns the cover tile of the entry being heard, for drawing. It changes nothing.
//
// Parameters:
//   - st: the playback state.
//   - size: the tile's size.
//   - bg: the color of the panel behind the tile.
//
// Returns:
//   - *artTile: the tile, or nil while the placeholder shows, as tile gives it, and when no
//     entry is current.
func (a *artwork) playing(st *playback.State, size tileSize, bg color.Color) *artTile {
	item, ok := current(st)
	if !ok {
		return nil
	}

	return a.tile(item.Source, item.AlbumRef, size, bg)
}

// tile returns a cover tile drawn so far, for drawing. It changes nothing.
//
// Parameters:
//   - source: the key of the album's source.
//   - album: the album's Ref, or "" when unknown.
//   - size: the tile's size.
//   - bg: the color of the panel behind the tile.
//
// Returns:
//   - *artTile: the tile, or nil while the placeholder shows: before the cover loads, for an
//     album without one, and wherever key keeps the placeholder.
func (a *artwork) tile(source, album string, size tileSize, bg color.Color) *artTile {
	key, ok := a.key(source, album, size, bg)
	if !ok {
		return nil
	}

	tile, _ := a.memo.get(key)

	return tile
}

// waiting reports whether an album's cover failed to load too recently to try again, and
// forgets the failure once the wait is over.
//
// Parameters:
//   - key: a tile of the album.
//
// Returns:
//   - bool: whether the album's tiles wait.
func (a *artwork) waiting(key tileKey) bool {
	album := coverAlbum{source: key.source, album: key.album}

	until, ok := a.waits[album]
	if !ok {
		return false
	}

	if a.now().Before(until) {
		return true
	}

	delete(a.waits, album)

	return false
}
