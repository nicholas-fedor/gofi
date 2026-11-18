// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"image"
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/icon"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// modeIconKey names one picture of a mode icon: its shape, and the colors of its shape and of
// the panel behind it.
type modeIconKey struct {
	// shape is the icon.
	shape icon.Shape
	// ink is the color of the shape.
	ink color.RGBA
	// bg is the color behind it.
	bg color.RGBA
}

// modeIconsFor is what a set of mode icon pictures was drawn for, so a change to any of it draws
// them again.
type modeIconsFor struct {
	// theme is the theme the colors come from.
	theme *theme.Theme
	// cell is the size of a terminal cell in pixels.
	cell graphics.Size
	// protocol is how the terminal draws pictures.
	protocol graphics.Protocol
	// profile is the color depth of the screen.
	profile render.Profile
}

// ModeIcons holds the pictures of the shuffle and repeat icons, in every color the player draws
// them in, for the screen's theme, cell size and graphics. A screen that draws no pictures has
// none, and the player keeps the glyphs.
type ModeIcons struct {
	// tiles are the pictures, each two cells wide.
	tiles map[modeIconKey]*Tile
	// made is what the pictures were drawn for.
	made modeIconsFor
}

// ModeIconWidth is the width of the shuffle and repeat icons in cells, the width of a skip
// control.
const ModeIconWidth = 2

// modeIconTile is the size of a mode icon picture: two cells side by side, as a skip control is.
var modeIconTile = TileSize{Cols: ModeIconWidth, Rows: 1}

// The colors the player draws the mode icons in, and the panels it draws them on.
var (
	// modeIconInks are the colors of an icon that is on, off, and off while nothing is current.
	modeIconInks = []theme.Token{theme.Accent, theme.TextDim, theme.Border}
	// modeIconBacks are the panels a player sits on.
	modeIconBacks = []theme.Token{theme.Background, theme.Surface, theme.SurfaceAlt}
	// modeIconShapes are the icons.
	modeIconShapes = []icon.Shape{icon.Shuffle, icon.Repeat, icon.RepeatOne}
)

// Tile returns the picture of a mode icon in the colors it is drawn in, for drawing. It changes
// nothing.
//
// Parameters:
//   - shape: the icon.
//   - ink: the color of the glyph the icon stands in for.
//   - bg: the color of the cell behind it.
//
// Returns:
//   - *Tile: the picture, or nil when there is none, so the glyph stays.
func (i *ModeIcons) Tile(shape icon.Shape, ink, bg color.Color) *Tile {
	if i == nil || ink == nil || bg == nil {
		return nil
	}

	inkRGB, fixedInk := ink.(color.RGBA)
	bgRGB, fixedBg := bg.(color.RGBA)

	if !fixedInk || !fixedBg {
		return nil
	}

	return i.tiles[modeIconKey{shape: shape, ink: inkRGB, bg: bgRGB}]
}

// DrawModeIcons draws the mode icon pictures again when the theme, the cell size, the graphics
// or the color depth changed. It uploads the kitty graphics images among them. The images of
// the pictures it replaces go back to the pool. Colors the terminal sets have no picture, since
// their values are the terminal's own. The Terminal theme's colors are such colors.
//
// Parameters:
//   - th: the theme the screen is painted in, or nil before the first paint.
//
// Returns:
//   - tea.Cmd: the uploads and the deletes of the replaced images, or nil.
func (a *Artwork) DrawModeIcons(th *theme.Theme) tea.Cmd {
	if a == nil || th == nil {
		return nil
	}

	want := modeIconsFor{theme: th, cell: a.gfx.answers.Cell, protocol: a.gfx.protocol, profile: a.profile}
	if want == a.icons.made && a.icons.tiles != nil {
		return nil
	}

	for _, tile := range a.icons.tiles {
		if tile.image != 0 {
			a.images.drop(tile.image)
		}
	}

	a.icons = ModeIcons{tiles: map[modeIconKey]*Tile{}, made: want}

	uploads := a.drawIcons(&want)
	if uploads == "" {
		return a.release()
	}

	return tea.Batch(tea.Raw(uploads), a.release())
}

// Icons returns the pictures of the mode icons, for the players to draw.
//
// Returns:
//   - *ModeIcons: the pictures, or nil for a nil Artwork, which draws none.
func (a *Artwork) Icons() *ModeIcons {
	if a == nil {
		return nil
	}

	return &a.icons
}

// drawIcons draws every mode icon picture the player may show into the icons, for a screen that
// draws pictures. It draws each ink on each panel the theme gives a fixed color.
//
// Parameters:
//   - made: what the pictures are drawn for.
//
// Returns:
//   - string: the kitty graphics uploads, or "" for none.
func (a *Artwork) drawIcons(made *modeIconsFor) string {
	if made.profile == 0 || (made.protocol != graphics.Kitty && made.protocol != graphics.Sixel) {
		return ""
	}

	cell := made.cell
	if !cell.Known() {
		cell = defaultCell
	}

	var uploads strings.Builder

	for _, shape := range modeIconShapes {
		uploads.WriteString(a.drawIconShape(shape, cell, made))
	}

	return uploads.String()
}

// drawIconShape draws the pictures of one mode icon in each ink on each panel the theme gives a
// fixed color. It skips colors the theme repeats.
//
// Parameters:
//   - shape: the icon.
//   - cell: the size of a terminal cell in pixels.
//   - made: what the pictures are drawn for.
//
// Returns:
//   - string: the kitty graphics uploads, or "" for none.
func (a *Artwork) drawIconShape(shape icon.Shape, cell graphics.Size, made *modeIconsFor) string {
	var uploads strings.Builder

	for _, inkTok := range modeIconInks {
		ink, fixedInk := made.theme.RGB(inkTok)

		for _, bgTok := range modeIconBacks {
			bg, fixedBg := made.theme.RGB(bgTok)

			key := modeIconKey{shape: shape, ink: ink, bg: bg}
			if !fixedInk || !fixedBg || a.icons.tiles[key] != nil {
				continue
			}

			tile, upload := a.paintModeIcon(&key, cell, made)
			if tile != nil {
				a.icons.tiles[key] = tile

				uploads.WriteString(upload)
			}
		}
	}

	return uploads.String()
}

// paintModeIcon draws one mode icon picture: a kitty graphics image uploaded under an ID of its
// own, or a sixel image a whole number of sixel bands tall.
//
// Parameters:
//   - key: the icon and its colors.
//   - cell: the size of a terminal cell in pixels.
//   - made: the graphics and color depth.
//
// Returns:
//   - *Tile: the picture, or nil when no ID is free or it cannot be encoded.
//   - string: the kitty graphics upload, or "".
func (a *Artwork) paintModeIcon(key *modeIconKey, cell graphics.Size, made *modeIconsFor) (*Tile, string) {
	width, height := ModeIconWidth*cell.Width, cell.Height

	if made.protocol == graphics.Sixel {
		picture := icon.Draw(key.shape, width, height-height%graphics.SixelBand, key.ink, key.bg)

		seq, err := graphics.EncodeSixel(picture)
		if err != nil {
			return nil, ""
		}

		return &Tile{ink: nil, sixel: seq, cells: nil, size: modeIconTile, image: 0}, ""
	}

	id := a.images.take(made.profile)
	if id == 0 {
		return nil, ""
	}

	var picture image.Image = icon.Draw(key.shape, width, height, key.ink, key.bg)

	upload, err := graphics.Upload(id, picture, modeIconTile.Cols, modeIconTile.Rows, a.gfx.term)
	if err != nil {
		a.images.free(id)

		return nil, ""
	}

	return &Tile{ink: inkOf(id, made.profile), sixel: "", cells: nil, size: modeIconTile, image: id}, upload
}
