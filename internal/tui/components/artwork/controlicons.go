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

// controlIconKey identifies one picture of a control icon by the icon it draws, the icon's color,
// and the color of the panel behind it.
type controlIconKey struct {
	// shape is the icon.
	shape icon.Shape
	// ink is the color of the icon.
	ink color.RGBA
	// bg is the color behind it.
	bg color.RGBA
}

// controlIconsFor is what a set of control icon pictures was drawn for, so a change to any of it
// draws them again.
type controlIconsFor struct {
	// theme is the theme the colors come from.
	theme *theme.Theme
	// cell is the size of a terminal cell in pixels.
	cell graphics.Size
	// protocol is how the terminal draws pictures.
	protocol graphics.Protocol
	// profile is the color depth of the screen.
	profile render.Profile
}

// ControlIcons holds the pictures of the shuffle, repeat, and favorite icons, in every color the player
// draws them in, for the screen's theme, cell size, and graphics. A screen that draws no pictures has
// none, and the player keeps the glyphs.
type ControlIcons struct {
	// tiles are the pictures, each two cells wide.
	tiles map[controlIconKey]*Tile
	// made is what the pictures were drawn for.
	made controlIconsFor
}

// iconsUpload is a set of control icon pictures whose kitty graphics images are being written to
// the terminal.
//
// The program writes the sequences the upload prints as, and then passes the upload to the update
// loop. That order gives the terminal the images before any frame draws the pictures' cells. Cells
// drawn before their image arrives remain empty.
type iconsUpload struct {
	// pool is the pool the pictures' image IDs came from.
	pool *imagePool
	// sequence holds the kitty graphics sequences that send the images.
	sequence string
	// icons are the pictures.
	icons ControlIcons
}

// ControlIconWidth is the width of the shuffle, repeat, and favorite icons in cells, the width of a
// skip control.
const ControlIconWidth = 2

// controlIconTile is the size of a control icon picture, two cells side by side.
var controlIconTile = TileSize{Cols: ControlIconWidth, Rows: 1}

// The colors the player draws the control icons in, and the panels it draws them on.
var (
	// controlIconInks are the colors of an icon that is on, off, and off while nothing is current.
	controlIconInks = []theme.Token{theme.Accent, theme.TextDim, theme.Border}
	// controlIconBacks are the panels a player is drawn on.
	controlIconBacks = []theme.Token{theme.Background, theme.Surface, theme.SurfaceAlt}
	// controlIconShapes are the icons the player shows as pictures.
	controlIconShapes = []icon.Shape{icon.Shuffle, icon.Repeat, icon.RepeatOne, icon.Star, icon.StarOutline}
)

// Tile returns the picture of a control icon in the colors it is drawn in, for drawing, and changes
// nothing.
//
// Parameters:
//   - shape: the icon.
//   - ink: the color of the glyph the icon replaces.
//   - bg: the color of the cell behind it.
//
// Returns:
//   - *Tile: the picture, or nil for an icon without one, whose glyph is drawn instead.
func (i *ControlIcons) Tile(shape icon.Shape, ink, bg color.Color) *Tile {
	if i == nil || ink == nil || bg == nil {
		return nil
	}

	inkRGB, fixedInk := ink.(color.RGBA)
	bgRGB, fixedBg := bg.(color.RGBA)

	if !fixedInk || !fixedBg {
		return nil
	}

	return i.tiles[controlIconKey{shape: shape, ink: inkRGB, bg: bgRGB}]
}

// DrawControlIcons draws the control icon pictures again when the theme, the cell size, the
// graphics, or the color depth changed.
//
// Pictures that are kitty graphics images replace the ones in use once the program has written
// their images to the terminal, and the players draw glyphs until then. Colors the terminal sets,
// such as the Terminal theme's, have no picture, since their values are the terminal's own.
//
// Parameters:
//   - th: the theme the screen is painted in, or nil before the first paint.
//
// Returns:
//   - tea.Cmd: the uploads, or the deletes of the replaced images, or nil.
func (a *Artwork) DrawControlIcons(th *theme.Theme) tea.Cmd {
	if a == nil || th == nil {
		return nil
	}

	want := controlIconsFor{theme: th, cell: a.gfx.answers.Cell, protocol: a.gfx.protocol, profile: a.profile}
	if want == a.icons.made && a.icons.tiles != nil || want == a.uploading {
		return nil
	}

	next := ControlIcons{tiles: map[controlIconKey]*Tile{}, made: want}

	uploads := a.drawIcons(&next)
	if uploads == "" {
		a.uploading = controlIconsFor{}

		return a.useIcons(next)
	}

	a.uploading = want

	return tea.Raw(iconsUpload{pool: a.images, sequence: uploads, icons: next})
}

// String returns the sequences the program writes to the terminal.
//
// Returns:
//   - string: the kitty graphics sequences.
func (u iconsUpload) String() string {
	return u.sequence
}

// Icons returns the pictures of the control icons, for the players to draw.
//
// Returns:
//   - *ControlIcons: the pictures, or nil for a nil Artwork, which draws none.
func (a *Artwork) Icons() *ControlIcons {
	if a == nil {
		return nil
	}

	return &a.icons
}

// showIcons puts into use the control icon pictures whose images the program has written to the
// terminal. Pictures the screen stopped waiting for, such as after another change of theme, give
// their images back instead.
//
// Parameters:
//   - sent: the pictures.
//
// Returns:
//   - tea.Cmd: the deletes of the images given back, or nil.
func (a *Artwork) showIcons(sent iconsUpload) tea.Cmd {
	if sent.icons.made != a.uploading {
		for _, tile := range sent.icons.tiles {
			sent.pool.drop(tile.image)
		}

		return a.release()
	}

	a.uploading = controlIconsFor{}

	return a.useIcons(sent.icons)
}

// useIcons puts a set of control icon pictures into use. The images of the pictures it replaces
// go back to the pool.
//
// Parameters:
//   - next: the pictures.
//
// Returns:
//   - tea.Cmd: the deletes of the replaced images, or nil.
func (a *Artwork) useIcons(next ControlIcons) tea.Cmd {
	for _, tile := range a.icons.tiles {
		a.images.drop(tile.image)
	}

	a.icons = next

	return a.release()
}

// drawIcons draws every control icon picture the player may show into a set, for a screen that
// draws pictures. It draws each ink on each panel the theme gives a fixed color.
//
// Parameters:
//   - icons: the set, which says what the pictures are drawn for.
//
// Returns:
//   - string: the kitty graphics uploads, or "" for none.
func (a *Artwork) drawIcons(icons *ControlIcons) string {
	made := &icons.made
	if made.profile == 0 || (made.protocol != graphics.Kitty && made.protocol != graphics.Sixel) {
		return ""
	}

	cell := made.cell
	if !cell.Known() {
		cell = defaultCell
	}

	var uploads strings.Builder

	for _, shape := range controlIconShapes {
		uploads.WriteString(a.drawIconShape(shape, cell, icons))
	}

	return uploads.String()
}

// drawIconShape draws the pictures of one control icon in each ink on each panel the theme gives a
// fixed color, skipping colors the theme repeats.
//
// Parameters:
//   - shape: the icon.
//   - cell: the size of a terminal cell in pixels.
//   - icons: the set the pictures go into, which says what they are drawn for.
//
// Returns:
//   - string: the kitty graphics uploads, or "" for none.
func (a *Artwork) drawIconShape(shape icon.Shape, cell graphics.Size, icons *ControlIcons) string {
	var uploads strings.Builder

	for _, inkTok := range controlIconInks {
		ink, fixedInk := icons.made.theme.RGB(inkTok)

		for _, bgTok := range controlIconBacks {
			bg, fixedBg := icons.made.theme.RGB(bgTok)

			key := controlIconKey{shape: shape, ink: ink, bg: bg}
			if !fixedInk || !fixedBg || icons.tiles[key] != nil {
				continue
			}

			tile, upload := a.paintControlIcon(&key, cell, &icons.made)
			if tile != nil {
				icons.tiles[key] = tile

				uploads.WriteString(upload)
			}
		}
	}

	return uploads.String()
}

// paintControlIcon draws one control icon picture. It is a kitty graphics image uploaded under an
// ID of its own, or a sixel image a whole number of sixel bands tall.
//
// Parameters:
//   - key: the icon and its colors.
//   - cell: the size of a terminal cell in pixels.
//   - made: the graphics and color depth.
//
// Returns:
//   - *Tile: the picture, or nil when no ID is free or it cannot be encoded.
//   - string: the kitty graphics upload, or "".
func (a *Artwork) paintControlIcon(key *controlIconKey, cell graphics.Size, made *controlIconsFor) (*Tile, string) {
	width, height := ControlIconWidth*cell.Width, cell.Height

	if made.protocol == graphics.Sixel {
		picture := icon.Draw(key.shape, width, height-height%graphics.SixelBand, key.ink, key.bg)

		seq, err := graphics.EncodeSixel(picture)
		if err != nil {
			return nil, ""
		}

		return &Tile{ink: nil, sixel: seq, cells: nil, size: controlIconTile, image: 0}, ""
	}

	id := a.images.take(made.profile)
	if id == 0 {
		return nil, ""
	}

	var picture image.Image = icon.Draw(key.shape, width, height, key.ink, key.bg)

	upload, err := graphics.Upload(id, picture, controlIconTile.Cols, controlIconTile.Rows, a.gfx.term)
	if err != nil {
		a.images.free(id)

		return nil, ""
	}

	return &Tile{ink: inkOf(id, made.profile), sixel: "", cells: nil, size: controlIconTile, image: id}, upload
}
