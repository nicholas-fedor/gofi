// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package code

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// TestTick covers the countdown's tick, which returns the dialog whose countdown it is and the
// wait's number.
func TestTick(t *testing.T) {
	t.Parallel()

	owner := new(int)
	got, gen := TickMsg{Owner: owner, Gen: 3}.Call()

	assert.Same(t, owner, got)
	assert.Equal(t, uint64(3), gen)
	assert.NotNil(t, NextTick(owner, 3))
}

// TestGaps covers the blank rows of a code that shows alone, in the order a short area leaves
// them out, with the rows between the code and the status line before the one under the buttons.
func TestGaps(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []int{11, 1, 3, 10, 7, 8, 13}, Gaps(9, 7))
	assert.Equal(t, []int{11, 1, 3, 10, 13}, Gaps(9, 9))
}

// TestDraw covers a code under the fields of Jellyfin's Quick Connect, and Link Plex's code alone
// under the line that shows its page, each with its status line.
func TestDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	jellyfin, named := kind.Named(accounts.KindJellyfin)
	require.True(t, named)
	address := form.NewInput("https://jellyfin.home.lan")
	look := kind.Look{
		Method: &jellyfin.Methods[0], Name: nil, Input: func(string) *form.Input { return &address },
		Status: form.Status{Text: "Waiting for approval", Tone: form.ToneBusy}, Title: "Add Jellyfin", Fields: nil,
		Left: nil, Right: nil, Offset: 0, Rows: 3, Width: jellyfin.Width, Focus: 0,
	}

	cv := canvas.New(jellyfin.Width, form.Height(look.Rows), pal.Base)
	Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: jellyfin.Width, Height: form.Height(look.Rows)}, &look, "482910", pal)

	for _, want := range []string{"Server URL", "https://jellyfin.home.lan", "Quick Connect code", "Waiting for approval"} {
		assert.Contains(t, cv.Plain(), want)
	}

	plex, named := kind.Named(accounts.KindPlex)
	require.True(t, named)
	plex.Methods[0].Code.Link = "https://plex.tv/link"
	look.Method, look.Title, look.Width = &plex.Methods[0], "Link Plex", plex.Width

	wait := New(t.Context(), time.Now)
	wait.Start(nil, &signin.Prompt{Code: "K7Q4", Expires: 0})

	area := designtest.DialogArea()
	alone := canvas.New(area.Width, area.Height, pal.Base)
	wait.DrawAlone(alone, &area, &look, pal)

	for _, want := range []string{"Link Plex", "Open plex.tv/link and enter:", "K 7 Q 4"} {
		assert.Contains(t, alone.Plain(), want)
	}

	_, ok := box.Drawn(alone)
	assert.True(t, ok)
}
