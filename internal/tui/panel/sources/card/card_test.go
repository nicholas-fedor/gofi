// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package card

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestDrawCardCutsLongText covers a narrow card, where a long name is cut so the kind and status
// keep their place, and the details are cut before the border.
func TestDrawCardCutsLongText(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv := canvas.New(40, 4, pal.Base)
	box := layout.Rect{Col: 0, Row: 0, Width: 40, Height: 4}

	Draw(cv, &box, &Card{
		Status: sourcecard.Badge{Mark: style.GlyphStatus, Word: "connected", Tone: theme.Success},
		Name:   "a-very-long-server-name", Kind: "Subsonic",
		Details: "https://music.example.com · someone · 2,104 albums · in search",
		Stored:  Part{Text: sourcecard.BackendName(secrets.BackendKeyring), Tone: theme.TextMuted}, Buttons: []string{caption.TestCopy}, Focused: false,
	}, pal)

	require.Equal(t, strings.Join([]string{
		"╭─ a-very-l… ─ Subsonic ─ ● connected ─╮",
		"│ https://music.example.com · someone… │",
		"│ Credentials OS keyring         Test  │",
		"╰──────────────────────────────────────╯",
	}, "\n"), cv.Plain())
}

// toolCard returns the card of a source with one button that plays with a tool.
//
// Returns:
//   - *Card: the card.
func toolCard() *Card {
	return &Card{
		Status: sourcecard.Badge{Mark: style.GlyphStatus, Word: "connected", Tone: theme.Success},
		Name:   "YouTube", Kind: "YouTube", Details: "youtube.com",
		Stored: Part{Text: "none", Tone: theme.TextDim},
		Tool: []Part{
			{Text: "yt-dlp ", Tone: theme.TextDim}, {Text: "▲ not found", Tone: theme.Warning},
		},
		Buttons: []string{caption.TestCopy}, Focused: false,
	}
}

// TestDrawTool covers a card with a tool, which follows the credentials behind a dot. Each part is
// drawn in its own color.
func TestDrawTool(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv := canvas.New(60, Height, pal.Base)

	Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 60, Height: Height}, toolCard(), pal)

	row := strings.Split(cv.Plain(), "\n")[cardCredentialsRow]
	require.Equal(t, "│ Credentials none · yt-dlp ▲ not found              Test  │", row)

	drawn := strings.Split(cv.Render(), "\n")[cardCredentialsRow]

	for text, tone := range map[string]theme.Token{
		"Credentials": theme.TextDim, "none": theme.TextDim, "· yt-dlp": theme.TextDim, "▲ not found": theme.Warning,
	} {
		want := designtest.SGR(pal.Style(tone, theme.Background, false))
		assert.Equal(t, want, designtest.StyleAt(t, drawn, text), text)
	}
}

// TestNarrowTool covers a card too narrow for the credentials and the tool. A tool that fits alone
// takes the row, and one that does not leaves it to the credentials, which are cut short.
func TestNarrowTool(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)

	for width, want := range map[int]string{
		48: "│ Credentials none · yt-dlp ▲ not found  Test  │",
		47: "│ yt-dlp ▲ not found                    Test  │",
		29: "│ yt-dlp ▲ not found  Test  │",
		28: "│ Credentials none   Test  │",
		26: "│ Credentials no…  Test  │",
	} {
		cv := canvas.New(width, Height, pal.Base)
		Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: width, Height: Height}, toolCard(), pal)

		assert.Equal(t, want, strings.Split(cv.Plain(), "\n")[cardCredentialsRow], "%d columns", width)
	}
}

// TestCredentialsLine covers the words for a card's credentials, which name where they are kept once
// that is known. The tool is not part of them.
func TestCredentialsLine(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Credentials", CredentialsLine(&Card{
		Status: sourcecard.Badge{Mark: "", Word: "", Tone: theme.Text}, Name: "", Kind: "", Details: "",
		Buttons: nil, Focused: false,
	}))
	assert.Equal(t, "Credentials none", CredentialsLine(&Card{
		Status: sourcecard.Badge{Mark: "", Word: "", Tone: theme.Text}, Name: "", Kind: "", Details: "",
		Stored: Part{Text: "none", Tone: theme.TextDim}, Buttons: nil, Focused: false,
	}))
	assert.Equal(t, "Credentials none", CredentialsLine(toolCard()))
}
