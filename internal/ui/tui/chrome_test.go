// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
)

// header draws the header at 80 columns and returns the canvas.
func header(t *testing.T, crumbs []string, box *searchview.Box) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(80, 1, pal.Base)

	place := compactBoxPlace(80)
	drawHeader(cv, crumbs, box, &place, pal)

	return cv
}

// TestDrawHeader covers the header at 80 columns:
//   - the breadcrumb.
//   - the search box in its place, or further right when a long breadcrumb pushes it.
//   - the breadcrumb cut where it would leave the box narrower than the short placeholder.
//
// The open box shows the search as the Search view holds it.
func TestDrawHeader(t *testing.T) {
	t.Parallel()

	var closed searchview.Box

	open := shownSearch(t)
	_, ok := open.Paste("boards")
	require.True(t, ok)

	// tests lists each breadcrumb and search box with the header row it draws.
	tests := []struct {
		// name names the case.
		name string
		// want is the header row, as plain text.
		want string
		// crumbs is the breadcrumb after the app name.
		crumbs []string
		// box is what the search box shows.
		box searchview.Box
	}{
		{
			name: "closed", crumbs: []string{"Albums"}, box: closed,
			want: designtest.Frame(t, "compact-albums-80x24.txt")[0],
		},
		{
			name: "pushed right by an artist", crumbs: []string{"Albums", designtest.AlbumsArtist}, box: closed,
			want: designtest.Frame(t, "albums-80x24-artist.txt")[0],
		},
		{
			name: "long artist", crumbs: []string{"Albums", "The Artist Formerly Known as a Very Long Name"}, box: closed,
			want: "  gofi › Albums › The Artist Formerly Known as…   / Search…             ? help  ",
		},
		{
			name: "open", crumbs: []string{searchview.Title}, box: open.Box(),
			want: designtest.Frame(t, "search-80x24.txt")[0],
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, header(t, tt.crumbs, &tt.box).Plain())
		})
	}
}
