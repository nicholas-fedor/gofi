// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Glyphs from the design's glyph inventory.
const (
	glyphShuffle    = "⇄"
	glyphPrevBar    = "▏"
	glyphPrev       = "◀"
	glyphNext       = "▶"
	glyphNextBar    = "▕"
	glyphPauseLeft  = "▐"
	glyphPauseRight = "▌"
	glyphPlay       = "▶"
	glyphRepeat     = "↻"
	glyphRepeatOne  = "↻1"
	glyphNote       = "♪"
	glyphFill       = "━"
	glyphKnob       = "●"
	glyphTrack      = "─"
	glyphDot        = "●"
	glyphRule       = "─"
	volumeSteps     = "▁▂▃▄▅"
	separator       = " · "
)

// Control offsets from the left of the controls row, in cells.
const (
	offsetPrev   = 3
	offsetPause  = 7
	offsetPlay   = 8
	offsetNext   = 12
	offsetRepeat = 16
)

const (
	// percent converts a 0 to 1 volume to a percentage.
	percent = 100
	// percentField is the width the volume percentage is right-aligned in.
	percentField = 4
	// albumGap separates the album from the source.
	albumGap = "  "
)

// current returns the entry being heard.
func current(st *playback.State) (playback.Item, bool) {
	idx := st.Index()
	if idx < 0 {
		return playback.Item{}, false
	}

	return st.Queue[idx].Item, true
}

// drawTitleRow draws "Title · Artist", dropping the artist first when space runs out.
func drawTitleRow(c *canvas.Canvas, x, y, width int, st *playback.State, p *palette) {
	item, ok := current(st)
	if !ok {
		c.Text(x, y, canvas.Fit("Nothing playing", width), p.title, width)

		return
	}

	n := c.Text(x, y, canvas.Fit(item.Title, width), p.title, width)

	rest := width - n
	if item.Artist != "" && rest > canvas.Width(separator) {
		c.Text(x+n, y, canvas.Fit(separator+item.Artist, rest), p.muted, rest)
	}
}

// drawAlbumRow draws "Album · Year  ● Source".
func drawAlbumRow(c *canvas.Canvas, x, y, width int, st *playback.State, p *palette) {
	item, ok := current(st)
	if !ok {
		c.Text(x, y, canvas.Fit("Pick something from your library", width), p.dim, width)

		return
	}

	var parts []string
	if item.Album != "" {
		parts = append(parts, item.Album)
	}

	if item.Year > 0 {
		parts = append(parts, strconv.Itoa(item.Year))
	}

	n := 0

	if len(parts) > 0 {
		n = c.Text(x, y, canvas.Fit(strings.Join(parts, separator)+albumGap, width), p.dim, width)
	}

	if n < width {
		n += c.Text(x+n, y, glyphDot, p.success, width-n)
		c.Text(x+n, y, canvas.Fit(" "+sourceLabel(item.Source), width-n), p.dim, width-n)
	}
}

// drawProgressRow draws "elapsed ━━━●─── total".
func drawProgressRow(c *canvas.Canvas, x, y, width int, st *playback.State, p *palette) {
	left, right := clock(st.Position), clock(st.Duration)
	lw, rw := canvas.Width(left), canvas.Width(right)

	c.Text(x, y, left, p.muted, width)
	c.Text(x+width-rw, y, right, p.muted, rw)

	start, end := x+lw+1, x+width-rw-1

	length := end - start
	if length <= 0 {
		return
	}

	knob := 0

	if st.Duration > 0 {
		frac := min(max(float64(st.Position)/float64(st.Duration), 0), 1)
		knob = min(int(math.Round(frac*float64(length))), length-1)
	}

	for i := range length {
		switch {
		case i < knob:
			c.Text(start+i, y, glyphFill, p.fill, 1)
		case i == knob:
			c.Text(start+i, y, glyphKnob, p.text, 1)
		default:
			c.Text(start+i, y, glyphTrack, p.track, 1)
		}
	}
}

// controlsRight is what the right end of the controls row shows.
type controlsRight int

const (
	// rightVolume shows the volume steps and percentage.
	rightVolume controlsRight = iota + 1
	// rightTime shows "elapsed / total", for players without a progress row.
	rightTime
)

// drawControlsRow draws the transport controls and the volume or time.
func drawControlsRow(
	c *canvas.Canvas, x, y, width int, st *playback.State, right controlsRight, p *palette,
) {
	shuffle := p.dim
	if st.Shuffle {
		shuffle = p.accent
	}

	c.Text(x, y, glyphShuffle, shuffle, width)
	c.Text(x+offsetPrev, y, glyphPrevBar+glyphPrev, p.text, width-offsetPrev)

	if st.Status == playback.StatusPlaying {
		c.Text(x+offsetPause, y, glyphPauseLeft+" "+glyphPauseRight, p.accent, width-offsetPause)
	} else {
		c.Text(x+offsetPlay, y, glyphPlay, p.accent, width-offsetPlay)
	}

	c.Text(x+offsetNext, y, glyphNext+glyphNextBar, p.text, width-offsetNext)

	repeat, repeatStyle := glyphRepeat, p.dim

	switch st.Repeat {
	case playback.RepeatAll:
		repeatStyle = p.accent
	case playback.RepeatOne:
		repeat, repeatStyle = glyphRepeatOne, p.accent
	case playback.RepeatOff:
	}

	c.Text(x+offsetRepeat, y, repeat, repeatStyle, width-offsetRepeat)

	switch right {
	case rightTime:
		text := clock(st.Position) + " / " + clock(st.Duration)
		c.Text(x+width-canvas.Width(text), y, text, p.muted, -1)
	case rightVolume:
		drawVolume(c, x+width, y, st.Volume, p)
	}
}

// drawVolume draws "♪ ▁▂▃▄▅  72%" ending just before column end.
func drawVolume(c *canvas.Canvas, end, y int, volume float64, p *palette) {
	pct := fmt.Sprintf("%d%%", int(math.Round(volume*percent)))
	c.Text(end-canvas.Width(pct), y, pct, p.muted, -1)

	steps := []rune(volumeSteps)
	start := end - percentField - 1 - len(steps)
	filled := int(math.Round(volume * float64(len(steps))))

	for i, step := range steps {
		style := p.track
		if i < filled {
			style = p.accent
		}

		c.Text(start+i, y, string(step), style, 1)
	}

	c.Text(start-2, y, glyphNote, p.muted, 1)
}

// drawArt draws the cover art area. Without art it is the placeholder color.
func drawArt(c *canvas.Canvas, x, y int, p *palette) {
	c.Fill(x, y, artCols, artRows, p.art)
}

// clock formats d as m:ss, or h:mm:ss from one hour.
func clock(d time.Duration) string {
	d = max(d, 0)
	hours := int(d / time.Hour)
	minutes := int(d % time.Hour / time.Minute)
	seconds := int(d % time.Minute / time.Second)

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}

	return fmt.Sprintf("%d:%02d", minutes, seconds)
}

// sourceLabel is the display name of a source.
func sourceLabel(source string) string {
	switch source {
	case "local":
		return "Local"
	case "navidrome":
		return "Navidrome"
	case "subsonic":
		return "Subsonic"
	case "jellyfin":
		return "Jellyfin"
	case "plex":
		return "Plex"
	case "radio":
		return "Internet radio"
	case "":
		return "Unknown"
	default:
		return strings.ToUpper(source[:1]) + source[1:]
	}
}
