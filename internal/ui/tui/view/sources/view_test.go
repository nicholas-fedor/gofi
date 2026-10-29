// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Expected panels.
const (
	// sourcesPanel is rows 1 to 29 and columns 24 to 119 of the Sources board at 120x36, the
	// Sources panel, as testdata/design/sources-120x36.txt holds them.
	sourcesPanel = `╭─ Sources 4 configured ──────────────────────────────────────────────────────  + Add source  ─╮
│                                             n add · e edit · t test · i in search · x remove │
│╭─ Local ─ files ────────────────────────────────────────────────────────── ● scanning 62% ─╮ │
││ ~/Music · /mnt/nas/music · 1,046 albums · watching for changes · in search                │ │
││ Credentials none                                                                    Edit  │ │
│╰───────────────────────────────────────────────────────────────────────────────────────────╯ │
│                                                                                              │
│╭─ Jellyfin ─ Jellyfin ─────────────────────────────────────────────────────── ● connected ─╮ │
││ https://jellyfin.home.lan · nick · 498 albums · in search                                 │ │
││ Credentials OS keyring                                            Test    Edit    Remove  │ │
│╰───────────────────────────────────────────────────────────────────────────────────────────╯ │
│                                                                                              │
│╭─ Navidrome ─ Subsonic ────────────────────────────────────────────────────── ● connected ─╮ │
││ https://music.home.lan · nick · 2,104 albums · in search                                  │ │
││ Credentials OS keyring                                            Test    Edit    Remove  │ │
│╰───────────────────────────────────────────────────────────────────────────────────────────╯ │
│                                                                                              │
│╭─ Plex ─ Plex ────────────────────────────────────────────────────────────── ▲ not linked ─╮ │
││ Not linked · not in search                                                                │ │
││ Credentials none                                               Sign in    Edit    Remove  │ │
│╰───────────────────────────────────────────────────────────────────────────────────────────╯ │
│                                                                                              │
│                                                                                              │
│                                                                                              │
│                                                                                              │
│                                                                                              │
│                                                                                              │
│                                                                                              │
╰──────────────────────────────────────────────────────────────────────────────────────────────╯`

	// removePanel is the Sources panel at 96x29 with the remove dialog open on Navidrome.
	removePanel = `╭─ Sources 4 configured ──────────────────────────────────────────────────────  + Add source  ─╮
│                                             n add · e edit · t test · i in search · x remove │
│╭─ Local ─ files ────────────────────────────────────────────────────────── ● scanning 62% ─╮ │
││ ~/Music · /mnt/nas/music · 1,046 albums · watching for changes · in search                │ │
││ Credentials none                                                                    Edit  │ │
│╰───────────────────────────────────────────────────────────────────────────────────────────╯ │
│                                                                                              │
│╭─ Jellyfin ─ Jellyfin ─────────────────────────────────────────────────────── ● connected ─╮ │
││ https://jellyfin.home.lan · nick · 498 albums · in search                                 │ │
││ Credentials OS keyring                                            Test    Edit    Remove  │ │
│╰───────────────╭─ Remove Navidrome ─────────────────────────────────────────╮──────────────╯ │
│                │                                                            │                │
│╭─ Navidrome ─ S│  https://music.home.lan · nick · 2,104 albums · in search  │ ● connected ─╮ │
││ https://music.│  Credentials OS keyring                                    │              │ │
││ Credentials OS│                                                            │it    Remove  │ │
│╰───────────────│                                         Cancel    Remove   │──────────────╯ │
│                │                                                            │                │
│╭─ Plex ─ Plex ─╰────────────────────────────────────────────────────────────╯▲ not linked ─╮ │
││ Not linked · not in search                                                                │ │
││ Credentials none                                               Sign in    Edit    Remove  │ │
│╰───────────────────────────────────────────────────────────────────────────────────────────╯ │
│                                                                                              │
│                                                                                              │
│                                                                                              │
│                                                                                              │
│                                                                                              │
│                                                                                              │
│                                                                                              │
╰──────────────────────────────────────────────────────────────────────────────────────────────╯`
)

// testLook is what a caller adds to the Sources panel in the tests: zones that stand for its
// own.
func testLook() *Look {
	return &Look{Zones: &Zones{AddSource: "add source", MenuBox: "menu box", MenuItem: func(index int) any { return index }}}
}

// panelCanvas draws the Sources view of s in a panel of the given size and returns the canvas.
func panelCanvas(t *testing.T, s *State, width, height int) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(width, height, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: width, Height: height}

	Draw(cv, &area, s, testLook(), pal)

	return cv
}

// TestDrawSourcesMatchesBoard covers the Sources panel reproducing the 120x36 board. The top
// border holds the count and the add source button. Then each source has a card with its name,
// kind and status in its top border. The card shows its details, where its credentials are kept
// and its button. The focused card, Navidrome, takes the focus colors while the sidebar keeps
// Local active.
func TestDrawSourcesMatchesBoard(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	s, _ := boardState(t)

	// The board draws the panel at columns 24 to 119 and rows 1 to 29 of the full frame.
	cv := canvas.New(120, 36, pal.Base)
	area := layout.Rect{Col: 24, Row: 1, Width: 96, Height: 29}
	Draw(cv, &area, s, testLook(), pal)

	plain := strings.Split(cv.Plain(), "\n")
	region := make([]string, 0, area.Height)

	for _, row := range plain[area.Row : area.Row+area.Height] {
		region = append(region, string([]rune(row)[area.Col:area.Col+area.Width]))
	}

	assert.Equal(t, sourcesPanel, strings.Join(region, "\n"))

	rendered := strings.Split(cv.Render(), "\n")
	focus := pal.Style(theme.BorderFocus, theme.Background, false)

	// tests lists text on the board and the style it is drawn in.
	tests := []struct {
		// text is the text.
		text string
		// style is its style.
		style canvas.Style
		// row is the canvas row.
		row int
	}{
		{row: 1, text: "Sources", style: pal.AccentBold},
		{row: 1, text: " 4 configured", style: pal.Dim},
		{row: 1, text: " + Add source ", style: pal.Style(theme.AccentFg, theme.Accent, true)},
		{row: 3, text: "Local", style: pal.Title},
		{row: 3, text: "files", style: pal.Dim},
		{row: 3, text: "● scanning 62%", style: pal.Style(theme.Accent, theme.Background, true)},
		{row: 4, text: "~/Music · /mnt/nas/music", style: pal.Muted},
		{row: 5, text: "Credentials none", style: pal.Dim},
		{row: 8, text: "● connected", style: pal.Style(theme.Success, theme.Background, true)},
		{row: 10, text: " Test ", style: pal.Style(theme.Text, theme.SurfaceAlt, false)},
		{row: 13, text: "╭─", style: focus},
		{row: 13, text: "Navidrome", style: pal.AccentBold},
		{row: 13, text: "─ ", style: focus},
		{row: 13, text: "Subsonic", style: pal.Dim},
		{row: 18, text: "▲ not linked", style: pal.Style(theme.Warning, theme.Background, true)},
		{row: 20, text: " Sign in ", style: pal.Style(theme.Text, theme.SurfaceAlt, false)},
		{row: 21, text: "╰─", style: pal.Border},
	}

	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.row)+" "+tt.text, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, designtest.SGR(tt.style), designtest.StyleAt(t, rendered[tt.row], tt.text))
		})
	}
}

// TestDrawSourcesDialog covers the remove dialog showing over the cards in the middle of the
// panel. It shows the source's details, the Cancel button and the primary Remove button. The
// panel loses its focus colors while it shows.
func TestDrawSourcesDialog(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	s, _ := boardState(t)
	s.removing = designtest.ServerKey

	cv := panelCanvas(t, s, 96, 29)

	assert.Equal(t, removePanel, cv.Plain())

	rendered := strings.Split(cv.Render(), "\n")

	assert.Equal(t, designtest.SGR(pal.MutedBold), designtest.StyleAt(t, rendered[0], "Sources"), "the panel loses its focus")
	assert.Equal(t, designtest.SGR(pal.Style(theme.Accent, theme.Surface, true)), designtest.StyleAt(t, rendered[10], "Remove Navidrome"))
	assert.Equal(t, designtest.SGR(pal.Style(theme.AccentFg, theme.Accent, true)), designtest.StyleAt(t, rendered[15], " Remove "))
	assert.Equal(t, designtest.SGR(pal.Style(theme.Text, theme.Surface, false)), designtest.StyleAt(t, rendered[15], " Cancel "))
}

// TestDrawSourcesPages covers a panel too short for every card: the cards page with the
// cursor, and the bottom border shows the cards in view.
func TestDrawSourcesPages(t *testing.T) {
	t.Parallel()

	s := testState(t, numbered(7))

	// tests lists each cursor with the cards it shows and the range in the bottom border.
	tests := []struct {
		// name names the case.
		name string
		// first and last are the names of the first and last cards shown.
		first, last string
		// footer is the range in the bottom border.
		footer string
		// cursor is the focused card.
		cursor int
	}{
		{name: "first page", cursor: 2, first: "source 0", last: "source 2", footer: "1–3 of 7"},
		{name: "second page", cursor: 3, first: "source 3", last: "source 5", footer: "4–6 of 7"},
		{name: "last page", cursor: 6, first: "source 6", last: "source 6", footer: "7–7 of 7"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := *s
			state.cursor = tt.cursor

			// Three cards fit: a blank row and three cards of four rows with a blank row
			// between them.
			text := panelCanvas(t, &state, 60, 17).Plain()

			assert.Contains(t, text, "╭─ "+tt.first+" ─")
			assert.Contains(t, text, "╭─ "+tt.last+" ─")
			assert.Contains(t, strings.Split(text, "\n")[16], " "+tt.footer+" ─╯")
		})
	}
}

// TestDrawCardCutsLongText covers a narrow card: a long name is cut so the kind and status
// keep their place, and the details are cut before the border.
func TestDrawCardCutsLongText(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv := canvas.New(40, 4, pal.Base)
	box := layout.Rect{Col: 0, Row: 0, Width: 40, Height: 4}

	drawCard(cv, &box, &card{
		status: sourcecard.Badge{Mark: style.GlyphStatus, Word: connectedCopy, Tone: theme.Success},
		name:   "a-very-long-server-name", kind: "Subsonic",
		details: "https://music.example.com · someone · 2,104 albums · in search",
		stored:  sourcecard.BackendName(secrets.BackendKeyring), buttons: []string{signin.TestCopy}, focused: false,
	}, pal)

	require.Equal(t, strings.Join([]string{
		"╭─ a-very-l… ─ Subsonic ─ ● connected ─╮",
		"│ https://music.example.com · someone… │",
		"│ Credentials OS keyring         Test  │",
		"╰──────────────────────────────────────╯",
	}, "\n"), cv.Plain())
}

// TestDrawSourcesKeys covers the key line on the panel's first row. The view keys are in
// text-dim and end a cell before the right border. A panel too narrow for them leaves them out.
func TestDrawSourcesKeys(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv := canvas.New(120, 3, pal.Base)
	drawKeys(cv, &layout.Rect{Col: 24, Row: 1, Width: 95, Height: 1}, pal)

	row := strings.Split(cv.Plain(), "\n")[1]
	assert.Equal(t, strings.Repeat(" ", 70)+"n add · e edit · t test · i in search · x remove"+"  ", row)
	assert.Equal(t, designtest.SGR(pal.Style(theme.TextDim, theme.Background, false)),
		designtest.StyleAt(t, strings.Split(cv.Render(), "\n")[1], "x remove"))

	narrow := canvas.New(40, 1, pal.Base)
	drawKeys(narrow, &layout.Rect{Col: 0, Row: 0, Width: 40, Height: 1}, pal)
	assert.Equal(t, strings.Repeat(" ", 40), narrow.Plain())
}
