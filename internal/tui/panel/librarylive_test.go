// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// scanned sends the message of a scan that changed the index, with every command it starts.
//
// Parameters:
//   - r: the rig.
func scanned(r *rig.Rig) {
	r.Send(ask.ScannedMsg{Err: nil, Changed: true})
}

// localCount returns the count the source menu shows for the local files, opening the menu and
// closing it again.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: how the menu lists the local files.
func localCount(t *testing.T, r *rig.Rig) string {
	t.Helper()

	r.Press("ctrl+s")
	defer r.Press("esc")

	return sourceLine(t, r, "Local")
}

// localCard returns the top border and the details row of the Sources view's Local card.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - []string: the two rows, trimmed of the panel's border.
func localCard(t *testing.T, r *rig.Rig) []string {
	t.Helper()

	_, top := r.Cell("╭─ Local ─")
	lines := r.Lines()

	return []string{strings.Trim(lines[top], "│ "), strings.Trim(lines[top+1], "│ ")}
}

// TestRelistLocalKeepsAlbum covers the local files listed again after a scan changed the index.
//
// An album added before the one under the cursor moves it down a row, and the cursor goes with its
// album. The source menu's count takes in the new album.
func TestRelistLocalKeepsAlbum(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		browser := rig.ListingBrowser(source.LocalKey, 30, 30)

		r := rig.New(t, &rig.Config{Sources: rig.Over(browser)})
		r.Size(80, 24)
		r.Press("down", "down", "down", "down", "down")

		require.Equal(t, 5, listCursor(t, r, "Albums"))

		added := catalog.Album{Source: source.LocalKey, Ref: "new", Title: "New", Artist: "Artist", Year: 2026}
		browser.Listing = append([]catalog.Album{added}, browser.Listing...)
		browser.Total = 31

		scanned(r)

		// Row 6 of the new listing is the album of ref 5.
		assert.Equal(t, 6, listCursor(t, r, "Albums"), "the cursor stays on its album")
		assert.Equal(t, "5", browser.Listing[6].Ref)
		assert.Regexp(t, `^● Local +31$`, localCount(t, r))
	})
}

// TestRelistLocalAlbumGone covers a scan that removed the album under the cursor.
//
// The cursor keeps its row, and nothing moves it once the pages around it have loaded.
func TestRelistLocalAlbumGone(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		browser := rig.ListingBrowser(source.LocalKey, 30, 30)

		r := rig.New(t, &rig.Config{Sources: rig.Over(browser)})
		r.Size(80, 24)
		r.Press("down", "down", "down")

		browser.Listing = append(browser.Listing[:3:3], browser.Listing[4:]...)
		browser.Total = 29

		scanned(r)

		assert.Equal(t, 3, listCursor(t, r, "Albums"), "an album that is not near enough is given up on")
	})
}

// TestRelistLocalElsewhere covers a scan that changed the index while a server is the active
// source.
//
// Its listing stays as it is, and the local files are counted for the source menu, unless the count
// fails, which is logged.
func TestRelistLocalElsewhere(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files, server := rig.ListingBrowser(source.LocalKey, 3, 3), rig.ListingBrowser("server:1", 4, 4)

		r := rig.New(t, &rig.Config{Sources: rig.Over(files, server)})
		r.Size(80, 24)
		r.Press("]")

		before, asked := len(server.Queries), len(files.Queries)
		files.Total = 5

		scanned(r)

		assert.Len(t, server.Queries, before, "the server is not listed again")
		assert.Regexp(t, `^● Local +5$`, localCount(t, r))

		files.Err = errRefused

		scanned(r)

		assert.Regexp(t, `^● Local +5$`, localCount(t, r), "a failed count keeps the count")

		for _, query := range files.Queries[asked:] {
			assert.Equal(t, 1, query.Limit, "the local files are counted, not listed again")
		}
	})
}

// TestLandLibrary covers the Local card showing the scans and the watch of the music folders. It
// shows a scan's percentage while it runs, its end, and the watch's status.
func TestLandLibrary(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		admin := accountstest.NewSourceAdmin()

		r := rig.New(t, &rig.Config{
			Sources: rig.Over(rig.ListingBrowser(source.LocalKey, 3, 3)),
			Options: func(opts *assembly.Options) { opts.Accounts, opts.Backend = admin, admin },
		})
		r.Size(80, 24)
		r.Press(panelview.TabSources.Key())

		r.Send(ask.ScanProgressMsg{Percent: 62, Running: true})
		assert.Regexp(t, `^╭─ Local ─ files ─+ ● scanning 62% ─╮$`, localCard(t, r)[0])
		assert.Equal(t, "3 albums · in search", localCard(t, r)[1])

		r.Send(ask.ScanProgressMsg{Percent: 100, Running: false})
		r.Send(ask.WatchMsg{Status: source.WatchStatus{PollEvery: 15 * time.Minute, Watching: false, Missing: true}})
		assert.Regexp(t, `^╭─ Local ─ files ─+ ● ready ─╮$`, localCard(t, r)[0])
		assert.Equal(t, "3 albums · folder missing · tracks kept · in search", localCard(t, r)[1])

		r.Send(ask.WatchMsg{Status: source.WatchStatus{PollEvery: 0, Watching: true, Missing: false}})
		assert.Regexp(t, `^╭─ Local ─ files ─+ ● ready ─╮$`, localCard(t, r)[0])
		assert.Equal(t, "3 albums · watching for changes · in search", localCard(t, r)[1])

		watching := localCard(t, r)

		r.Send(ask.ChangedMsg{Kind: changes.KindStations})
		assert.Equal(t, watching, localCard(t, r), "a change to the stations leaves the Local card alone")
	})
}
