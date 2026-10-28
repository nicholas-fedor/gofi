// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	remotemocks "github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// insertRow writes a podcast whose row holds a private feed's full address into a data
// directory's database.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//   - rawURL: the feed's full address.
func insertRow(t *testing.T, data, rawURL string) {
	t.Helper()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	require.NoError(t, sess.Store.Write(t.Context(), func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(t.Context(), `INSERT INTO podcasts (feed_url, title, added) VALUES (?, 'Legacy', 1)`,
			rawURL)

		return execErr
	}))
	require.NoError(t, sess.Close())
}

// TestPrivateWhileRunning covers private feeds while gofi runs: podcast add - with a private URL,
// one marked private, and an import of a list with one are refused before anything reaches the
// running gofi, which keeps no podcast, while a public feed is still added through it.
func TestPrivateWhileRunning(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	host := newPrivateFeed(t, "Members Only")
	running := ipctest.ServePodcasts(t, data, ipcmocks.NewMockKeeper(t), remotemocks.NewMockController(t),
		httpx.NewClient())

	used := newOptions(t, host.URL+"/feed.xml?token="+testToken, host.URL+"/p/"+testToken+"/feed.xml")

	err := addPodcast(t.Context(), &bytes.Buffer{}, data, feedArg{url: "-", private: false}, used.opts)
	require.ErrorIs(t, err, podcasts.ErrPrivateFeed)
	assert.Equal(t, "already running: quit it first to add a private feed", err.Error())

	err = addPodcast(t.Context(), &bytes.Buffer{}, data, feedArg{url: "-", private: true}, used.opts)
	require.ErrorIs(t, err, podcasts.ErrPrivateFeed)

	list := filepath.Join(t.TempDir(), "list.opml")
	require.NoError(t, os.WriteFile(list, []byte(`<opml version="2.0"><body>`+
		`<outline text="Public" xmlUrl="`+newFeed(t, "Public", &atomic.Bool{})+`"/>`+
		`<outline text="Private" xmlUrl="`+host.URL+"/feed.xml?token="+testToken+`"/>`+
		`</body></opml>`), 0o600))

	require.ErrorIs(t, importPodcasts(t.Context(), &bytes.Buffer{}, data, list, used.opts), podcasts.ErrPrivateFeed)

	all, err := podcasts.List(t.Context(), running.Store)
	require.NoError(t, err)
	assert.Empty(t, all, "the running gofi heard of none of them")
	assert.Zero(t, used.opened.Load())

	require.NoError(t, addURL(t, &bytes.Buffer{}, data, newFeed(t, "Public", &atomic.Bool{})))

	all, err = podcasts.List(t.Context(), running.Store)
	require.NoError(t, err)
	assert.Len(t, all, 1)
}

// TestSessionMovesPrivateRows covers a command of its own on a database whose row still holds a
// private feed's address: the command moves it into the secrets store, and with no store it says
// how many stay, without the address, and goes on.
func TestSessionMovesPrivateRows(t *testing.T) {
	t.Parallel()

	for name, down := range map[string]bool{"store": false, "no store": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			data := t.TempDir()
			full := "https://feeds.example/show.xml?auth=" + testToken
			insertRow(t, data, full)

			used := newOptions(t)
			used.creds.SetDown(down)

			var out bytes.Buffer

			require.ErrorIs(t, refreshPodcasts(t.Context(), &out, data, "nothing at all", used.opts),
				podcasts.ErrNoPodcast)

			sess, err := session.OpenReadOnly(t.Context(), data)
			require.NoError(t, err)

			t.Cleanup(func() { _ = sess.Close() })

			all, err := podcasts.List(t.Context(), sess.Store)
			require.NoError(t, err)
			require.Len(t, all, 1)

			if down {
				assert.False(t, all[0].Private)
				assert.Contains(t, used.warned.String(), "1 private podcast feeds stay in the database")
				assert.NotContains(t, used.warned.String(), testToken)

				return
			}

			assert.True(t, all[0].Private)
			assert.NotContains(t, all[0].FeedURL, testToken)
			assert.Equal(t, full, used.creds.Items()[podcasts.FeedItem(all[0].ID)].Reveal())
			assert.Empty(t, used.warned.String())
		})
	}
}
