// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math/rand/v2"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
)

// imagePool hands out the IDs of the kitty graphics images gofi uploads, and gathers the ones the
// terminal can delete. Only the update loop may use it.
type imagePool struct {
	// live has the IDs in use, which are loading or are uploaded and kept by the memo.
	live map[graphics.ID]bool
	// gone holds the uploaded images to delete from the terminal.
	gone []graphics.ID
	// next is the next 24-bit ID to try.
	next graphics.ID
	// first is the first 24-bit ID, where next starts again.
	first graphics.ID
}

// Kitty graphics image IDs.
const (
	// wideFloor is the lowest first 24-bit ID, above every 8-bit one.
	wideFloor = 1 << 20
	// wideSpan is how far above 0x100000, the first 24-bit ID may start, so 0x100000 itself is the
	// lowest. That bound keeps the IDs after it within 24 bits.
	wideSpan = 0xE00000
	// wideRun is how many 24-bit IDs the pool tries before it starts again from its first.
	wideRun = 1 << 16
	// narrowFirst is the first 8-bit ID, past the 16 colors a 256-color screen draws as the
	// terminal's own palette.
	narrowFirst = 16
	// narrowLast is the last 8-bit ID.
	narrowLast = 255
)

// The cell size assumed for a picture when the terminal gave none, that of a common monospace font at
// its usual size.
const (
	// defaultCellWidth is the cell's width in pixels.
	defaultCellWidth = 10
	// defaultCellHeight is the cell's height in pixels.
	defaultCellHeight = 20
)

// defaultCell is the cell size assumed for a picture when the terminal gave none.
var defaultCell = graphics.Size{Width: defaultCellWidth, Height: defaultCellHeight}

// newImagePool returns a pool whose 24-bit IDs start at a random place, which keeps them apart from
// those of another program that shows kitty graphics in the same terminal, as in another tmux pane.
//
// Returns:
//   - *imagePool: the pool, with no IDs in use.
func newImagePool() *imagePool {
	//nolint:gosec // The start only spreads IDs apart. Nothing depends on it being unguessable.
	first := graphics.ID(wideFloor + rand.Uint32N(wideSpan))

	return &imagePool{live: map[graphics.ID]bool{}, gone: nil, next: first, first: first}
}

// deletes returns the sequences that delete the images dropped since the last call.
//
// Parameters:
//   - term: where gofi runs.
//
// Returns:
//   - string: the sequences, or "" when none were dropped.
func (p *imagePool) deletes(term graphics.Terminal) string {
	var out strings.Builder

	for _, id := range p.gone {
		_, _ = out.WriteString(graphics.Delete(id, term))
	}

	p.gone = nil

	return out.String()
}

// drop gives back the ID of an uploaded image, which the terminal then deletes.
//
// Parameters:
//   - id: the ID.
func (p *imagePool) drop(id graphics.ID) {
	if p.live[id] {
		delete(p.live, id)

		p.gone = append(p.gone, id)
	}
}

// farewell returns the sequences that delete every image gofi uploaded or is loading, for the
// terminal to free their data as gofi quits.
//
// Parameters:
//   - term: where gofi runs.
//
// Returns:
//   - string: the sequences.
func (p *imagePool) farewell(term graphics.Terminal) string {
	for id := range p.live {
		p.drop(id)
	}

	return p.deletes(term)
}

// free gives back an ID whose image was never uploaded.
//
// Parameters:
//   - id: the ID.
func (p *imagePool) free(id graphics.ID) {
	delete(p.live, id)
}

// step advances the pool to its next 24-bit ID, starting again from the first after 65,536 IDs.
func (p *imagePool) step() {
	p.next++
	if p.next >= p.first+wideRun {
		p.next = p.first
	}
}

// take hands out an ID no image in use has. A screen of 256 colors gets an 8-bit one, since it
// draws a 24-bit color as its nearest palette color. Any other gets a 24-bit one.
//
// Parameters:
//   - profile: the screen's color depth.
//
// Returns:
//   - graphics.ID: the ID, or 0 when every ID it could hand out is in use.
func (p *imagePool) take(profile render.Profile) graphics.ID {
	if profile == render.ANSI256 {
		return p.takeNarrow()
	}

	return p.takeWide()
}

// takeNarrow hands out an 8-bit ID no image in use has, for a screen of 256 colors. It draws a
// 24-bit color as its nearest palette color.
//
// Returns:
//   - graphics.ID: the ID, or 0 when every 8-bit ID is in use.
func (p *imagePool) takeNarrow() graphics.ID {
	for id := graphics.ID(narrowFirst); id <= narrowLast; id++ {
		if !p.live[id] {
			p.live[id] = true

			return id
		}
	}

	return 0
}

// takeWide hands out a 24-bit ID no image in use has, for a truecolor screen, trying each ID of the
// run once.
//
// Returns:
//   - graphics.ID: the ID, or 0 when every ID of the run is in use.
func (p *imagePool) takeWide() graphics.ID {
	for range wideRun {
		id := p.next
		p.step()

		if !p.live[id] {
			p.live[id] = true

			return id
		}
	}

	return 0
}

// Farewell returns the sequences that delete each kitty graphics image that gofi uploaded or is
// loading, for the terminal to free their data as gofi quits.
//
// Returns:
//   - string: the sequences, or "" when gofi uploaded none or draws no artwork.
func (a *Artwork) Farewell() string {
	if a == nil {
		return ""
	}

	return a.images.farewell(a.gfx.term)
}

// release returns the deletes of the kitty graphics images of the tiles the memo dropped.
//
// Returns:
//   - tea.Cmd: the deletes, or nil when no image was dropped.
func (a *Artwork) release() tea.Cmd {
	for _, id := range a.memo.drain() {
		a.images.drop(id)
	}

	deletes := a.images.deletes(a.gfx.term)
	if deletes == "" {
		return nil
	}

	return tea.Raw(deletes)
}

// loadCover loads a tile's cover and draws it into the tile. A tile without an album is the note,
// which it draws.
//
// A tile that shows a kitty graphics image sends the PNG file the art cache keeps of its cover as
// it is, when that file is the tile's own picture. The cover of such a tile is sent without being
// decoded or drawn. Any other cover is loaded as pixels and drawn.
//
// Parameters:
//   - ctx: bounds the load.
//   - loader: loads the covers.
//   - src: the album's source.
//   - key: the tile.
//   - size: the picture the cover is loaded for, in pixels, or the zero point for the album's
//     whole cover.
//   - id: the image ID, for kitty graphics.
//   - term: where gofi runs.
//
// Returns:
//   - *Tile: the tile.
//   - string: the kitty graphics upload, or "".
//   - error: the failure to load the cover or to encode it.
func loadCover(
	ctx context.Context, loader CoverLoader, src source.ArtFetcher, key *tileKey, size image.Point, id graphics.ID,
	term graphics.Terminal,
) (*Tile, string, error) {
	if key.album == "" {
		return paintNote(key, id, term)
	}

	if key.protocol == graphics.Kitty && size != (image.Point{}) {
		file, err := loader.Picture(ctx, src, key.source, key.album, size)
		if err != nil {
			return nil, "", err //nolint:wrapcheck // The loader's failure says what it is.
		}

		upload, ok := graphics.UploadPicture(id, file, size, key.size.Cols, key.size.Rows, term)
		if ok {
			tile := &Tile{ink: inkOf(id, key.profile), painted: "", cells: nil, size: key.size, mark: 0, image: id}

			return tile, upload, nil
		}
	}

	img, err := loader.Load(ctx, src, key.source, key.album, size)
	if err != nil {
		return nil, "", err //nolint:wrapcheck // The loader's failure says what it is.
	}

	return paintCover(img, key, id, term)
}

// paintCover draws a loaded cover into its tile.
//
// For blocks it draws half-block cells, and otherwise a picture of the tile's size in pixels. Kitty
// graphics upload the picture under the tile's image ID. Sixel and iTerm2 encode it to paint over
// the tile's cells.
//
// Parameters:
//   - img: the cover.
//   - key: the tile.
//   - id: the image ID, for kitty graphics.
//   - term: where gofi runs.
//
// Returns:
//   - *Tile: the tile.
//   - string: the kitty graphics upload, or "".
//   - error: the encoding failure.
func paintCover(img image.Image, key *tileKey, id graphics.ID, term graphics.Terminal) (*Tile, string, error) {
	tile := &Tile{ink: nil, painted: "", cells: nil, size: key.size, mark: 0, image: 0}

	switch key.protocol {
	case graphics.Kitty:
		width, height := key.size.Cols*key.cell.Width, key.size.Rows*key.cell.Height
		pixmap := render.Pixmap(img, width, height, key.bg)

		upload, err := graphics.Upload(id, pixmap, key.size.Cols, key.size.Rows, term)
		if err != nil {
			return nil, "", fmt.Errorf("draw cover: %w", err)
		}

		tile.ink, tile.image = inkOf(id, key.profile), id

		return tile, upload, nil
	case graphics.Sixel, graphics.ITerm2:
		seq, err := graphics.EncodePainted(key.protocol, key.size.Cols, key.size.Rows, key.cell,
			func(width, height int) image.Image { return render.Pixmap(img, width, height, key.bg) })
		if err != nil {
			return nil, "", fmt.Errorf("draw cover: %w", err)
		}

		tile.painted = seq

		return tile, "", nil
	default:
		tile.cells = render.Render(img, key.size.Cols, key.size.Rows, key.profile, key.bg)

		return tile, "", nil
	}
}

// inkOf returns the foreground color the placeholders of an image name it by. The color is the ID
// as a 24-bit color on a truecolor screen, or as a palette color on a screen of 256 colors.
//
// Parameters:
//   - id: the image's ID.
//   - profile: the screen's color depth.
//
// Returns:
//   - [color.Color]: the color.
func inkOf(id graphics.ID, profile render.Profile) color.Color {
	if profile == render.ANSI256 {
		return ansi.IndexedColor(uint8(id)) //nolint:gosec // 8-bit IDs come from takeNarrow.
	}

	return id
}
