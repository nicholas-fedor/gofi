// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// confirmCanvas draws dialog over an empty area of the given size and returns the canvas.
func confirmCanvas(t *testing.T, dialog *confirmDialog, width, height int) *canvas.Canvas {
	t.Helper()

	pal := gofiPalette(t)
	cv := canvas.New(width, height, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: width, Height: height}

	drawConfirm(cv, &area, dialog, pal)

	return cv
}

// TestDrawConfirm covers a dialog in the middle of its area, at least dialogMinWidth wide: the
// title in its top border, the text three cells in, and the buttons at the bottom right, with
// the primary one ending three cells before the border.
func TestDrawConfirm(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	dialog := confirmDialog{
		title: "Remove Plex", action: removeCopy,
		lines: []style.Segment{{Style: pal.Style(theme.TextMuted, theme.Surface, false), Text: "Not linked"}},
	}

	cv := confirmCanvas(t, &dialog, 44, 9)

	assert.Equal(t, strings.Join([]string{
		"                                            ",
		"  ╭─ Remove Plex ────────────────────────╮  ",
		"  │                                      │  ",
		"  │  Not linked                          │  ",
		"  │                                      │  ",
		"  │                   Cancel    Remove   │  ",
		"  │                                      │  ",
		"  ╰──────────────────────────────────────╯  ",
		"                                            ",
	}, "\n"), cv.Plain())

	rendered := strings.Split(cv.Render(), "\n")

	assert.Equal(t, sgrOf(pal.Style(theme.BorderFocus, theme.Surface, false)), styleOf(t, rendered[1], "╭─"))
	assert.Equal(t, sgrOf(pal.Style(theme.TextMuted, theme.Surface, false)), styleOf(t, rendered[3], "Not linked"))
}

// TestDrawConfirmNarrow covers a dialog in an area narrower than its lines: it keeps a margin
// from the area's sides and cuts its title and text short.
func TestDrawConfirmNarrow(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	dialog := confirmDialog{
		title: "Remove a-server-with-a-long-name", action: removeCopy,
		lines: []style.Segment{{Style: pal.Muted, Text: "https://music.example.com · someone · 2,104 albums"}},
	}

	cv := confirmCanvas(t, &dialog, 34, 8)

	assert.Equal(t, strings.Join([]string{
		"  ╭─ Remove a-server-with-a-… ─╮  ",
		"  │                            │  ",
		"  │  https://music.example.c…  │  ",
		"  │                            │  ",
		"  │         Cancel    Remove   │  ",
		"  │                            │  ",
		"  ╰────────────────────────────╯  ",
		"                                  ",
	}, "\n"), cv.Plain())
}
