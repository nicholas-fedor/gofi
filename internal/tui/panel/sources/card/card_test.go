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
		Stored:  sourcecard.BackendName(secrets.BackendKeyring), Buttons: []string{caption.TestCopy}, Focused: false,
	}, pal)

	require.Equal(t, strings.Join([]string{
		"╭─ a-very-l… ─ Subsonic ─ ● connected ─╮",
		"│ https://music.example.com · someone… │",
		"│ Credentials OS keyring         Test  │",
		"╰──────────────────────────────────────╯",
	}, "\n"), cv.Plain())
}

// TestCredentialsLine covers the second row of a card, which names where the credentials are kept
// once that is known and only starts the row before then.
func TestCredentialsLine(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Credentials", CredentialsLine(&Card{
		Status: sourcecard.Badge{Mark: "", Word: "", Tone: theme.Text}, Name: "", Kind: "", Details: "", Stored: "",
		Buttons: nil, Focused: false,
	}))
	assert.Equal(t, "Credentials none", CredentialsLine(&Card{
		Status: sourcecard.Badge{Mark: "", Word: "", Tone: theme.Text}, Name: "", Kind: "", Details: "",
		Stored: "none", Buttons: nil, Focused: false,
	}))
}
