// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"context"
	"image"
	"image/color"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/sixel"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// CoverLoader loads album covers, as the art cache does: from its disk, or else from the
// album's source.
type CoverLoader interface {
	// Load returns an album's cover for the picture it is drawn in.
	//
	// Parameters:
	//   - ctx: bounds the wait.
	//   - src: the album's source.
	//   - key: the source's key, such as "local" or "subsonic:3".
	//   - album: the album's Ref in its source.
	//   - size: the picture the cover is drawn in, in pixels, or the zero point for the whole
	//     cover.
	//
	// Returns:
	//   - [image.Image]: the cover, which the caller must not change.
	//   - error: [source.ErrNoArt] for an album without a cover, or the failure to load it.
	Load(ctx context.Context, src source.ArtFetcher, key, album string, size image.Point) (image.Image, error)
	// Picture returns the cover Load returns, as the PNG file the art cache keeps of it.
	//
	// Parameters:
	//   - ctx: bounds the wait.
	//   - src: the album's source.
	//   - key: the source's key, such as "local" or "subsonic:3".
	//   - album: the album's Ref in its source.
	//   - size: the picture the cover is drawn in, in pixels, or the zero point for the whole
	//     cover.
	//
	// Returns:
	//   - []byte: the PNG file, which the caller must not change.
	//   - error: [source.ErrNoArt] for an album without a cover, or the failure to load it.
	Picture(ctx context.Context, src source.ArtFetcher, key, album string, size image.Point) ([]byte, error)
}

// Artwork holds the covers the TUI draws in its art tiles. It keeps:
//   - the tiles drawn so far and the loads in flight.
//   - the albums whose covers failed to load and wait to be tried again.
//   - the terminal's color depth and graphics.
//   - the pictures of the control icons.
//   - the generation of the loads.
//
// A theme or color depth that changes starts a new generation. It cancels the loads of the one
// before it. It drops the tiles those loads deliver afterwards, because those tiles show colors
// the screen has left.
//
// An Artwork holds no lock, so only the update loop may use it. Loads run outside the loop and
// hand their tiles back to it through [Artwork.Update].
type Artwork struct {
	// parent is the context every generation's context derives from, the TUI's root context.
	parent context.Context //nolint:containedctx // Every generation derives from the TUI's own lifetime.
	// ctx bounds the loads of the current generation.
	ctx context.Context //nolint:containedctx // A generation's loads stop together when the next one starts.
	// loader loads the covers, or nil to draw none.
	loader CoverLoader
	// cancel ends ctx.
	cancel context.CancelFunc
	// log receives the covers that failed to load and what the terminal answered the probe.
	log *zerolog.Logger
	// theme is the theme the current generation draws for.
	theme *theme.Theme
	// memo keeps the tiles drawn so far.
	memo *tileMemo
	// images hands out the IDs of the kitty graphics images the tiles upload.
	images *imagePool
	// pending maps each tile to the load of the current generation that has yet to deliver it.
	pending map[tileKey]loading
	// waits holds when each album whose cover failed to load for another reason than having
	// none may be tried again.
	waits map[coverAlbum]time.Time
	// now reads the clock the waits count from.
	now func() time.Time
	// sixel draws the sixel images the frame places once it is on the screen.
	sixel sixel.Painter
	// icons are the pictures of the player's shuffle, repeat and favorite icons.
	icons ControlIcons
	// uploading says what the control icon pictures being written to the terminal are drawn for.
	// It is the zero value while none are.
	uploading controlIconsFor
	// gfx is how the terminal draws covers.
	gfx coverGraphics
	// gen counts the generations, starting at 1.
	gen uint64
	// loads counts the loads started, which tells one load of a tile from the next.
	loads uint64
	// profile is the color depth tiles are drawn in, or 0 until the terminal's is known or when
	// it has fewer than 256 colors, which draws no covers.
	profile render.Profile
}

// ModeMsg reports the ui.cover_art setting after a change of the settings, such as through the
// Settings view or gofi config set.
type ModeMsg struct {
	// Mode is the ui.cover_art value.
	Mode string
}

// coverAlbum names an album of a source, whose cover the tiles of every size show.
type coverAlbum struct {
	// source is the key of the album's source.
	source string
	// album is the album's Ref in its source.
	album string
}

// New returns the covers of a TUI that knows no color depth yet, so it draws none until the
// terminal reports one.
//
// Parameters:
//   - ctx: the context every generation of loads derives from. Canceling it ends them all.
//   - loader: loads the covers, or nil to draw none.
//   - mode: the ui.cover_art setting, such as auto or blocks.
//   - log: receives the covers that failed to load and what the terminal answered the probe. It
//     must not be nil.
//
// Returns:
//   - *Artwork: the covers, in their first generation.
func New(ctx context.Context, loader CoverLoader, mode string, log *zerolog.Logger) *Artwork {
	genCtx, cancel := context.WithCancel(ctx)
	gfx := newCoverGraphics()

	gfx.mode = graphics.ParseMode(mode)

	return &Artwork{
		parent: ctx, ctx: genCtx, cancel: cancel, loader: loader, log: log, theme: nil, memo: newTileMemo(),
		images: newImagePool(), pending: map[tileKey]loading{}, loads: 0, waits: map[coverAlbum]time.Time{},
		now: time.Now, gen: 1, profile: 0, gfx: gfx, sixel: sixel.New(),
		icons: ControlIcons{tiles: nil, made: controlIconsFor{}}, uploading: controlIconsFor{},
	}
}

// Cover returns a cover tile drawn so far, for drawing. It changes nothing.
//
// Parameters:
//   - sourceKey: the key of the album's source.
//   - album: the album's Ref, or "" when unknown.
//   - size: the tile's size.
//   - bg: the color of the panel behind the tile.
//
// Returns:
//   - *Tile: the tile, or nil while the placeholder shows. The placeholder shows before the
//     cover loads and for an album without one. It also shows wherever key keeps it and for a
//     nil Artwork.
func (a *Artwork) Cover(sourceKey, album string, size TileSize, bg color.Color) *Tile {
	key, ok := a.key(sourceKey, album, size, bg)
	if !ok {
		return nil
	}

	tile, _ := a.memo.get(key)

	return tile
}

// Loads reports whether the artwork loads covers at all.
//
// Returns:
//   - bool: false for a nil Artwork and one without a loader.
func (a *Artwork) Loads() bool {
	return a != nil && a.loader != nil
}

// PlanSixels schedules a paint of the sixel images the frame places, as [sixel.Painter.Plan]
// does, and paints them again after a resize, which redraws the screen whole.
//
// Parameters:
//   - msg: the message the TUI handled.
//
// Returns:
//   - tea.Cmd: the paint's timer, or nil, as for a nil Artwork.
func (a *Artwork) PlanSixels(msg tea.Msg) tea.Cmd {
	if a == nil {
		return nil
	}

	if _, resized := msg.(tea.WindowSizeMsg); resized {
		a.sixel.Redrawn()
	}

	return a.sixel.Plan()
}

// Playing returns the cover tile of the entry being heard, for drawing. It changes nothing.
//
// Parameters:
//   - st: the playback state.
//   - size: the tile's size.
//   - bg: the color of the panel behind the tile.
//
// Returns:
//   - *Tile: the tile, or nil while the placeholder shows as Cover gives it. It is also nil when
//     no entry is current.
func (a *Artwork) Playing(st *playback.State, size TileSize, bg color.Color) *Tile {
	key, ref := st.Cover()
	if key == "" {
		return nil
	}

	return a.Cover(key, ref, size, bg)
}

// Reattach forgets the terminal the covers were drawn on, as when the TUI of gofi serve opens on
// another terminal. The loads in flight stop. The tiles drawn so far and the images uploaded go.
// The probe of what the terminal draws starts again. The covers load again for the new terminal,
// under the same ui.cover_art mode. A nil Artwork has nothing to forget.
func (a *Artwork) Reattach() {
	if a == nil {
		return
	}

	mode := a.gfx.mode

	a.bump()

	a.gfx = newCoverGraphics()
	a.gfx.mode = mode
	a.memo, a.images = newTileMemo(), newImagePool()
	a.waits = map[coverAlbum]time.Time{}
	a.profile = 0
	a.icons, a.uploading = ControlIcons{tiles: nil, made: controlIconsFor{}}, controlIconsFor{}
	a.sixel = sixel.New()
}

// ShowSixels takes the sixel images the frame on screen places, for the next plan and paint.
//
// A nil Artwork takes none.
//
// Parameters:
//   - pictures: the pictures, as [canvas.Canvas.Pictures] gives them, or nil for none.
func (a *Artwork) ShowSixels(pictures []canvas.Picture) {
	if a == nil {
		return
	}

	a.sixel.Show(pictures)
}

// Update handles the messages of the covers:
//   - the probe that finds how the terminal draws covers, with the terminal's answers and the
//     end of the wait for them.
//   - the ui.cover_art setting after a change.
//   - the paint of the frame's sixel images.
//   - the terminal's color depth and the tiles loads drew. A load that failed for another reason
//     than the album having no cover is logged, and its tile keeps the placeholder.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the probe and its wait, the paint, the upload of a kitty graphics image a load
//     drew, or nil.
//   - bool: whether the message was one of them. A nil Artwork takes none.
func (a *Artwork) Update(msg tea.Msg) (tea.Cmd, bool) {
	if a == nil {
		return nil, false
	}

	switch msg := msg.(type) {
	case ModeMsg:
		return a.useMode(msg.Mode), true
	case sixel.PaintMsg:
		return a.sixel.Paint(msg), true
	case tea.ColorProfileMsg:
		a.depth(msg.Profile)

		return nil, true
	case coverMsg:
		a.land(&msg)

		return nil, true
	case tea.RawMsg:
		return a.written(msg)
	default:
		return a.probe(msg)
	}
}

// UsesCellSize reports whether covers draw as kitty graphics or sixel, whose pictures are as large
// as their cells, so a change of the cell size redraws them.
//
// Returns:
//   - bool: whether they do, false for a nil Artwork and before the probe settles.
func (a *Artwork) UsesCellSize() bool {
	return a != nil && a.gfx.protocol != graphics.Blocks && a.gfx.protocol != 0
}

// bump starts a new generation. It cancels the loads in flight, whose tiles are dropped when
// they are delivered.
func (a *Artwork) bump() {
	a.cancel()

	//nolint:fatcontext // Every generation derives from parent, never from the one before it.
	a.ctx, a.cancel = context.WithCancel(a.parent)
	a.gen++

	a.pending = map[tileKey]loading{}
}

// depth takes the terminal's color depth. Truecolor draws covers in 24-bit color. 256 colors draw
// them in the nearest colors of the xterm palette. Fewer colors draw none. A depth that changes
// starts a new generation.
//
// Parameters:
//   - profile: the terminal's color profile.
func (a *Artwork) depth(profile colorprofile.Profile) {
	var next render.Profile

	switch profile {
	case colorprofile.TrueColor:
		next = render.TrueColor
	case colorprofile.ANSI256:
		next = render.ANSI256
	default:
		// The 16 ANSI colors and terminals without color keep the placeholders.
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
func (a *Artwork) follow(th *theme.Theme) {
	if th != a.theme {
		a.theme = th
		a.bump()
	}
}

// key returns the key of a tile the current generation can draw. The tile needs an album with a
// ref and a color depth of 256 colors or more. It needs a panel of a fixed color behind it, and
// the protocol it draws with must be known. A theme that uses the terminal's own background,
// such as the Terminal theme, keeps the placeholder. A kitty graphics or sixel tile is drawn for
// the terminal's cell size.
//
// Parameters:
//   - sourceKey: the key of the album's source.
//   - album: the album's Ref, or "" when unknown.
//   - size: the tile's size.
//   - bg: the color of the panel behind the tile.
//
// Returns:
//   - tileKey: the key.
//   - bool: false when the tile keeps the placeholder.
func (a *Artwork) key(sourceKey, album string, size TileSize, bg color.Color) (tileKey, bool) {
	back, fixed := bg.(color.RGBA)
	if a == nil || a.loader == nil || album == "" || !fixed {
		return tileKey{}, false
	}

	if a.profile == 0 || a.gfx.protocol == 0 {
		return tileKey{}, false
	}

	key := tileKey{
		source: sourceKey, album: album, size: size, profile: a.profile, bg: back, protocol: a.gfx.protocol,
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
