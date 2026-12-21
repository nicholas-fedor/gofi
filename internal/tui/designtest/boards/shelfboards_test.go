// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"context"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// These keys move the sort menu's cursor to an entry of the genre boards. The first go from
// Recently added down to Genre…, below the six orders. The others go from Any genre down to Trip
// hop, the twelfth genre.
var (
	// genreEntry moves to Genre….
	genreEntry = strings.Repeat(keymap.Down+" ", 6)
	// tripHopEntry moves to Trip hop.
	tripHopEntry = strings.Repeat(keymap.Down+" ", 12)
)

// shelfGenres are the genres Navidrome lists on the genre boards.
var shelfGenres = []string{
	"Ambient", "Art pop", "Downtempo", "Electronic", "Folk", "Hip hop", "IDM", "Instrumental hip hop", "Jazz",
	"Post-rock", "Shoegaze", "Trip hop",
}

// shelfBoard returns the build of a board of the albums of Navidrome, which lists its genres and
// decades. The cursor goes two albums down and then the keys are pressed. A key of several steps,
// such as genreEntry, is split into each.
//
// Parameters:
//   - keys: the keys.
//
// Returns:
//   - boardBuild: the build.
func shelfBoard(keys ...string) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		albums := library.BoardAlbums()
		for i := range albums {
			albums[i].Source = designtest.ServerKey
		}

		srcs := withServer(&library.AlbumsBrowser{Listing: albums, Total: menuServerCount})
		srcs[2].Genres = func(context.Context) ([]string, error) { return shelfGenres, nil }
		srcs[2].Decades = func(context.Context) ([]int, error) { return []int{2000, 1990, 1980, 1970, 1950}, nil }

		r := openBoard(t, board, width, height, designConfig(t, srcs))
		showServer(r)

		for _, key := range keys {
			r.Press(strings.Fields(key)...)
		}

		return r
	}
}
