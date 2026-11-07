// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lineup

import (
	"errors"
	"strconv"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
)

// Names of the sources the tests list.
const (
	// localName is what the local files are called.
	localName = "Local"
	// youtubeKey is the key of the YouTube account the tests list.
	youtubeKey = accounts.YouTubeKey
)

// errUnreachable is the failure of a call to a server that does not answer.
var errUnreachable = errors.New("connection refused")

// refreshingPlaylists is a server's playlists that keep their answers, as the listing cache does.
// It counts how often it drops them.
type refreshingPlaylists struct {
	*playlists.PlaylistLister

	// refreshed counts the calls to Refresh.
	refreshed int
}

// Refresh counts the call.
func (r *refreshingPlaylists) Refresh() {
	r.refreshed++
}

// mockSources returns n sources keyed s0, s1 and on. Each browses and searches through a mock with
// no expectations, so a call made to a source fails the test.
//
// Parameters:
//   - t: the test.
//   - n: how many sources.
//
// Returns:
//   - []source.Connection: the sources.
func mockSources(t *testing.T, n int) []source.Connection {
	t.Helper()

	list := make([]source.Connection, 0, n)
	for i := range n {
		list = append(list, source.Connection{
			Browser: sourcemocks.NewMockBrowser(t), Searcher: sourcemocks.NewMockSearcher(t), Err: nil,
			Key: "s" + strconv.Itoa(i), Name: "source " + strconv.Itoa(i), Kind: "subsonic", Label: "Subsonic",
			Status: source.StatusUnchecked, InSearch: true,
		})
	}

	return list
}

// trackSource returns a connected source with key and name that browses through browser.
//
// Parameters:
//   - key: the source's key.
//   - name: the source's name.
//   - browser: its browser, or nil.
//
// Returns:
//   - source.Connection: the source.
func trackSource(key, name string, browser source.Browser) source.Connection {
	return source.Connection{
		Browser: browser, Searcher: nil, Err: nil, Key: key, Name: name, Kind: key, Status: source.StatusConnected,
		InSearch: true,
	}
}
