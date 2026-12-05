// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// extras is what the Now playing view draws beside the playback state and its own state:
//   - the current track's cover.
//   - the name of its source.
//   - how the scrobbler stands with it.
type extras struct {
	// Cover is the current track's cover, or nil while the placeholder shows.
	Cover *artwork.Tile
	// Scrobble is the scrobbler's latest report, which the Scrobble row shows.
	Scrobble *scrobble.Report
	// ServiceName names a scrobbling service, such as Last.fm for [scrobble.Lastfm].
	ServiceName func(service string) string
	// Source names the current track's source as the sidebar names it, with a server's host
	// after it, such as Navidrome · music.home.lan.
	Source string
}

// viewTitle names the Now playing view in its panel's top border and in the header breadcrumb,
// from the 120x36 design board.
const viewTitle = "Now playing"

// Now playing view geometry, from the 120x36 design board. Offsets count from the inside of the
// panel's border.
const (
	// artCol is how far the cover art starts right of the inside of the left border.
	artCol = 2
	// artRow is how far the cover art starts below the inside of the top border.
	artRow = 1
	// artWidth is the width of the cover art in cells, one half-block pixel each.
	artWidth = 32
	// artHeight is the height of the cover art in cells, two half-block pixels each, so
	// the art is square.
	artHeight = 16
	// infoCol is where the track info, the details and the up next list start, past the
	// art and four blank cells.
	infoCol = 38
	// infoRow is the row of the title.
	infoRow = 2
	// detailRow is the row of the first detail, past a blank row below the info.
	detailRow = 6
	// valueCol is how far a detail's value starts right of its label.
	valueCol = 12
	// upNextRow is the row of the up next header.
	upNextRow = 13
	// upNextMax is the most entries the up next list shows.
	upNextMax = 6
	// upNextTitleCol is how far the up next titles start right of their numbers.
	upNextTitleCol = 3
	// endInset is how far the text ends from the inside of the right border.
	endInset = 1
)

// The page buttons of the panel's top border, from the 120x36 boards.
const (
	// pageDashes is the rule between the panel's title and its buttons.
	pageDashes = 1
	// detailsButton shows the details page.
	detailsButton = " Details "
	// lyricsButton shows the lyrics page.
	lyricsButton = " Lyrics "
)

// Now playing view copy for the ReplayGain row, from the 120x36 design board, which reads
// album  −7.1 dB  (peak 0.98).
const (
	// gainGap is the blank cells between the parts of the ReplayGain row.
	gainGap = "  "
	// gainPeakOpen comes before the peak.
	gainPeakOpen = "(peak "
	// gainPeakClose follows the peak.
	gainPeakClose = ")"
	// gainLimited follows a gain the clip limit lowered.
	gainLimited = "limited"
	// peakDecimals is how many decimal places the peak shows.
	peakDecimals = 2
)

// Draw draws the Now playing view in the main panel's place:
//   - the current track's cover over the cover art placeholder.
//   - its title, artist and album with where it sits on the album.
//   - on the details page, its format, ReplayGain, source and the audio output, how the scrobbler
//     stands with it, and the entries that play next.
//   - on the lyrics page, its lyrics.
//
// Nothing draws past the inside of the panel's border.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - frame: the playback state to show and the covers drawn so far.
//   - pal: the styles to draw with.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, pal *style.Palette) {
	st := frame.Playback
	look := s.lookOf(st, frame.Covers, tile(*area), pal)

	draw(cv, area, st, s, &look, pal)
}

// lookOf returns what the view draws beside the snapshot: the current track's cover, the name of
// its source and the scrobbler's report.
//
// Parameters:
//   - st: the playback state to show.
//   - covers: the covers drawn so far, or nil.
//   - size: the size of the cover in the panel.
//   - pal: the styles to draw with, whose background the cover sits on.
//
// Returns:
//   - Look: what the view draws.
func (s *State) lookOf(st *playback.State, covers view.Covers, size artwork.TileSize, pal *style.Palette) extras {
	shown := extras{Cover: nil, Scrobble: nil, ServiceName: s.deps.ServiceName, Source: ""}

	item, ok := st.NowPlaying()
	if !ok {
		return shown
	}

	if covers != nil {
		key, ref := st.Cover()

		shown.Cover = covers.Cover(key, ref, size, pal.Theme.Color(theme.Background))
	}

	if s.deps.Reports != nil {
		shown.Scrobble = new(s.deps.Reports.Report())
	}

	if s.deps.SourceName != nil {
		shown.Source = s.deps.SourceName(item.Source)
	}

	return shown
}

// draw draws the Now playing panel, as Draw describes, with what it draws beside the snapshot.
// The Details and Lyrics buttons in its top border show the page that shows, and a click on one
// shows its page.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state to show.
//   - state: the view, which names the audio output and holds the page and the lyrics.
//   - look: the cover, the source's name and the scrobbler's report.
//   - pal: the styles to draw with.
func draw(cv *canvas.Canvas, area *layout.Rect, st *playback.State, state *State, look *extras, pal *style.Palette) {
	spec := style.Panel{
		Title: viewTitle, Count: "", Picked: "", Footer: "", Toolbar: pageButtons(state.page, pal), Menus: nil,
		Background: theme.Background, CountCells: 0, Dashes: pageDashes, Focused: true,
	}
	inside := style.DrawPanel(cv, area, &spec, pal)

	style.MarkToolbar(cv, area, &spec, []any{pageZone{page: pageDetails}, pageZone{page: pageLyrics}})
	drawArt(cv, &inside, st, look.Cover, tile(*area), pal)

	item, ok := drawInfo(cv, &inside, st, pal)

	switch {
	case state.page == pageLyrics:
		if ok {
			drawLyrics(cv, &inside, st.Position, &state.words, pal)
		}
	case ok:
		details := detailsOf(&item, st.Gain, look.Source, state.Output)
		marks := scrobbleMarks(look.Scrobble, st, look.ServiceName)

		drawDetails(cv, &inside, details, pal)
		drawScrobble(cv, &inside, inside.Row+detailRow+len(details), marks, pal)
		drawUpNext(cv, &inside, st.UpNext(), pal)
	default:
		drawUpNext(cv, &inside, st.UpNext(), pal)
	}
}

// pageButtons returns the Details and Lyrics buttons of the panel's top border, the button of the
// page that shows in the accent.
//
// Parameters:
//   - shown: the page that shows.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the buttons, Details first.
func pageButtons(shown page, pal *style.Palette) []style.Segment {
	active, idle := pal.Style(theme.AccentFg, theme.Accent, true), pal.Style(theme.TextMuted, theme.SurfaceAlt, false)
	details, lyrics := active, idle

	if shown == pageLyrics {
		details, lyrics = idle, active
	}

	return []style.Segment{{Style: details, Text: detailsButton}, {Style: lyrics, Text: lyricsButton}}
}

// tile returns the size of the cover in the Now playing view: the board's 32 by 16 cells, or the
// largest square cover that fits a smaller panel.
//
// Parameters:
//   - area: where the panel goes, including its border.
//
// Returns:
//   - artwork.TileSize: the size, which is empty where no cover fits.
func tile(area layout.Rect) artwork.TileSize {
	tall, wide := area.Height-style.BorderCells-artRow, area.Width-style.BorderCells-artCol

	rows := min(artHeight, tall, wide*artHeight/artWidth)
	if rows <= 0 {
		return artwork.TileSize{Cols: 0, Rows: 0}
	}

	return artwork.TileSize{Cols: rows * artWidth / artHeight, Rows: rows}
}

// drawArt fills the cover art placeholder and draws the current track's cover over it once
// it has loaded. Without a current track the placeholder shows the note glyph in its middle, as
// the player's art does.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - st: the playback state.
//   - cover: the current track's cover, or nil while the placeholder shows.
//   - size: the size of the cover in the panel.
//   - pal: the styles to draw with.
func drawArt(
	cv *canvas.Canvas, inside *layout.Rect, st *playback.State, cover *artwork.Tile, size artwork.TileSize,
	pal *style.Palette,
) {
	if size.Cols <= 0 || size.Rows <= 0 {
		return
	}

	art := layout.Rect{Col: inside.Col + artCol, Row: inside.Row + artRow, Width: size.Cols, Height: size.Rows}

	artwork.DrawNowPlaying(cv, &art, st, cover, pal)
}

// drawInfo draws the current track's title in bold and its artist in the accent. Its album, year
// and place on the album follow, muted. The artist and the album line link to them where the
// track's source names their refs. Without a current track it says that nothing is playing, as
// the player does.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - st: the playback state.
//   - pal: the styles to draw with.
//
// Returns:
//   - queue.Item: the current track.
//   - bool: whether a track is current.
func drawInfo(cv *canvas.Canvas, inside *layout.Rect, st *playback.State, pal *style.Palette) (queue.Item, bool) {
	row := inside.Row + infoRow

	item, ok := st.NowPlaying()
	if !ok {
		infoText(cv, inside, row, caption.IdleTitle, pal.MutedBold)
		infoText(cv, inside, row+layout.BlockRows-1, caption.IdleHint, pal.Dim)

		return item, false
	}

	lines := caption.TrackLines(&item, pal)

	// The artist and the album stand out more here than in the player. The album line says
	// where the track sits on the album, which the player leaves out.
	lines[1].Style, lines[2].Style = pal.Accent, pal.Muted
	lines[2].Text = format.Join(lines[2].Text, caption.TrackPlace(item.Disc, item.Number, item.TrackCount))

	for i, line := range lines {
		infoText(cv, inside, row+i, line.Text, line.Style)
	}

	markInfo(cv, inside, row+1, &item, &lines)

	return item, true
}

// drawUpNext draws the up next header and at most 6 entries below it, as far as the panel
// reaches. Each entry shows its number, its title and its length at the right. The title of the
// entry that plays next is bold. The header opens the Queue view, and a double-click on an entry
// plays it. An empty list draws nothing.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - next: the entries that play next.
//   - pal: the styles to draw with.
func drawUpNext(cv *canvas.Canvas, inside *layout.Rect, next []queue.Entry, pal *style.Palette) {
	if len(next) == 0 {
		return
	}

	header := inside.Row + upNextRow
	col, end := inside.Col+infoCol, inside.Col+inside.Width-endInset

	infoText(cv, inside, header, caption.UpNextHeader, pal.DimBold)
	markSpan(cv, inside, inside.Col+infoCol, header, canvas.Width(caption.UpNextHeader), upNextHeadZone{})

	for i := range min(len(next), upNextMax, inside.Row+inside.Height-header-1) {
		item, row := &next[i].Item, header+1+i
		length := caption.EntryLength(item)
		lengthCol := end - canvas.Width(length)
		titleCol := col + upNextTitleCol

		title := pal.Muted
		if i == 0 {
			title = pal.Title
		}

		textAt(cv, inside, col, row, canvas.Fit(strconv.Itoa(i+1), titleCol-col), pal.Dim)
		textAt(cv, inside, titleCol, row, canvas.Fit(item.Title, lengthCol-layout.Margin-titleCol), title)
		textAt(cv, inside, lengthCol, row, length, pal.Dim)

		markSpan(cv, inside, col, row, end-col, upNextZone{ID: next[i].ID})
	}
}

// infoText writes text from the info column on a row of the panel, cut before the text's end.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - row: the canvas row.
//   - text: the text to write.
//   - paint: the style of the text.
func infoText(cv *canvas.Canvas, inside *layout.Rect, row int, text string, paint canvas.Style) {
	textAt(cv, inside, inside.Col+infoCol, row, text, paint)
}

// textAt writes text from col on a row of the panel, cut before the text's end. Text that
// would start left of the inside of the panel or below it gets nothing.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - col: the first column.
//   - row: the canvas row.
//   - text: the text to write.
//   - paint: the style of the text.
func textAt(cv *canvas.Canvas, inside *layout.Rect, col, row int, text string, paint canvas.Style) {
	if col < inside.Col || row >= inside.Row+inside.Height {
		return
	}

	cv.Text(col, row, canvas.Fit(text, inside.Col+inside.Width-endInset-col), paint, -1)
}

// gainText describes the ReplayGain applied to the current track, such as
// album  −7.1 dB  (peak 0.98): the gain's source, the gain in dB to one decimal place, and the
// peak once it is known. A gain the clip limit lowered gets a note, · limited, which the view
// draws dimmer than the rest.
//
// Parameters:
//   - gain: the gain applied.
//
// Returns:
//   - value: the source, the gain and the peak.
//   - note: the limited note, or "" for a gain the clip limit left as it was.
//
//nolint:nonamedreturns // Same-type returns need names.
func gainText(gain replaygain.Applied) (value, note string) {
	value = gain.Source.String() + gainGap + format.Decibels(gain.DB)

	if gain.Peak > 0 {
		value += gainGap + gainPeakOpen + strconv.FormatFloat(gain.Peak, 'f', peakDecimals, 64) + gainPeakClose
	}

	if gain.Limited {
		note = style.Separator + gainLimited
	}

	return value, note
}
