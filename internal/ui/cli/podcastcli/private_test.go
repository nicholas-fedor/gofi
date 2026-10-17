// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcastcli

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestAddAsks covers podcast add -, which asks for the URL: a private one, with a token in its
// query string, keeps its URL in the secrets store and only the address without it in the
// database, one marked private keeps only its scheme and host there, and a public one is added
// as podcast add URL adds it.
func TestAddAsks(t *testing.T) {
	t.Parallel()

	host := newPrivateFeed(t, "Members Only")
	public := newFeed(t, "Public", &atomic.Bool{})

	tests := []struct {
		// name names the case.
		name string
		// answer is the URL typed in.
		answer string
		// private marks the feed private.
		private bool
		// shown is what the list shows of the address.
		shown string
		// kept reports whether the secrets store keeps the URL.
		kept bool
	}{
		{name: "query", answer: host.URL + "/feed.xml?token=" + testToken, shown: host.URL + "/feed.xml", kept: true},
		{
			name: "marked private", answer: host.URL + "/p/" + testToken + "/feed.xml", private: true, shown: host.URL,
			kept: true,
		},
		{name: "public", answer: "  " + public + "  ", shown: public, kept: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data := t.TempDir()
			used := newOptions(t, tt.answer)

			var out bytes.Buffer

			require.NoError(t, Add(t.Context(), &out, data, Feed{URL: "-", Private: tt.private}, used.opts))
			assert.Contains(t, out.String(), "Added ")
			assert.Equal(t, int64(1), used.asked.Load())

			sess, err := session.OpenReadOnly(t.Context(), data)
			require.NoError(t, err)

			t.Cleanup(func() { _ = sess.Close() })

			out.Reset()
			require.NoError(t, List(t.Context(), &out, sess))
			assert.Contains(t, out.String(), tt.shown+"\n")
			assert.NotContains(t, out.String(), testToken)

			if tt.kept {
				all, listErr := podcasts.List(t.Context(), sess.Store)
				require.NoError(t, listErr)
				require.Len(t, all, 1)
				assert.True(t, all[0].Private)
				assert.Equal(t, map[string]secrets.Secret{podcasts.FeedItem(all[0].ID): secrets.New(tt.answer)},
					used.creds.Items())
			} else {
				assert.Empty(t, used.creds.Items())
				assert.Zero(t, used.opened.Load(), "a public feed never opens the store")
			}
		})
	}
}

// TestAddRefusesPrivateURL covers a private feed's URL on the command line: one with a token in
// its query string or user info, and one marked private, are refused naming podcast add -,
// without repeating the URL, before anything asks, opens or fetches.
func TestAddRefusesPrivateURL(t *testing.T) {
	t.Parallel()

	host := newPrivateFeed(t, "Members Only")

	for _, feed := range []Feed{
		{URL: host.URL + "/feed.xml?token=" + testToken, Private: false},
		{URL: strings.Replace(host.URL, "http://", "http://u:"+testToken+"@", 1) + "/feed.xml", Private: false},
		{URL: host.URL + "/p/" + testToken + "/feed.xml", Private: true},
	} {
		data := t.TempDir()
		used := newOptions(t)

		err := Add(t.Context(), &bytes.Buffer{}, data, feed, used.opts)
		require.ErrorIs(t, err, ErrPrivateArg)
		assert.Contains(t, err.Error(), "gofi podcast add -")
		assert.NotContains(t, err.Error(), testToken)
		assert.Zero(t, used.asked.Load())
		assert.Zero(t, used.opened.Load())

		_, statErr := os.Stat(filepath.Join(data, "gofi.db"))
		require.ErrorIs(t, statErr, os.ErrNotExist, "no database is opened")
	}
}

// TestAddPrivateFailsClosed covers a private feed with no secrets store: the add is refused,
// and no podcast is kept.
func TestAddPrivateFailsClosed(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	host := newPrivateFeed(t, "Members Only")
	used := newOptions(t, host.URL+"/feed.xml?token="+testToken)
	used.creds.SetDown(true)

	err := Add(t.Context(), &bytes.Buffer{}, data, Feed{URL: "-", Private: false}, used.opts)
	require.ErrorIs(t, err, podcasts.ErrNoSecrets)
	assert.NotContains(t, err.Error(), testToken)

	sess, err := session.OpenReadOnly(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	all, err := podcasts.List(t.Context(), sess.Store)
	require.NoError(t, err)
	assert.Empty(t, all)
}

// TestPrivateWhileRunning covers private feeds while gofi runs: podcast add - with a private URL,
// one marked private, and an import of a list with one are refused before anything reaches the
// running gofi, which keeps no podcast, while a public feed is still added through it.
func TestPrivateWhileRunning(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	host := newPrivateFeed(t, "Members Only")
	running := ipctest.ServePodcasts(t, data, ipcmocks.NewMockKeeper(t), ipcmocks.NewMockController(t),
		httpx.NewClient())

	used := newOptions(t, host.URL+"/feed.xml?token="+testToken, host.URL+"/p/"+testToken+"/feed.xml")

	err := Add(t.Context(), &bytes.Buffer{}, data, Feed{URL: "-", Private: false}, used.opts)
	require.ErrorIs(t, err, ErrPrivateWhileRunning)
	assert.Equal(t, "already running: quit it first to add a private feed", err.Error())

	err = Add(t.Context(), &bytes.Buffer{}, data, Feed{URL: "-", Private: true}, used.opts)
	require.ErrorIs(t, err, ErrPrivateWhileRunning)

	list := filepath.Join(t.TempDir(), "list.opml")
	require.NoError(t, os.WriteFile(list, []byte(`<opml version="2.0"><body>`+
		`<outline text="Public" xmlUrl="`+newFeed(t, "Public", &atomic.Bool{})+`"/>`+
		`<outline text="Private" xmlUrl="`+host.URL+"/feed.xml?token="+testToken+`"/>`+
		`</body></opml>`), 0o600))

	require.ErrorIs(t, Import(t.Context(), &bytes.Buffer{}, data, list, used.opts), ErrPrivateWhileRunning)

	all, err := podcasts.List(t.Context(), running.Store)
	require.NoError(t, err)
	assert.Empty(t, all, "the running gofi heard of none of them")
	assert.Zero(t, used.opened.Load())

	require.NoError(t, addURL(t, &bytes.Buffer{}, data, newFeed(t, "Public", &atomic.Bool{})))

	all, err = podcasts.List(t.Context(), running.Store)
	require.NoError(t, err)
	assert.Len(t, all, 1)
}

// TestImportPrivate covers importing a list with a private feed while gofi is closed: the
// private feed keeps its URL in the secrets store, and the public one is added as it is.
func TestImportPrivate(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	host := newPrivateFeed(t, "Members Only")
	private := host.URL + "/feed.xml?token=" + testToken

	list := filepath.Join(t.TempDir(), "list.opml")
	require.NoError(t, os.WriteFile(list, []byte(`<opml version="2.0"><body>`+
		`<outline text="Public" xmlUrl="`+newFeed(t, "Public", &atomic.Bool{})+`"/>`+
		`<outline text="Private" xmlUrl="`+strings.ReplaceAll(private, "&", "&amp;")+`"/>`+
		`</body></opml>`), 0o600))

	used := newOptions(t)

	var out bytes.Buffer

	require.NoError(t, Import(t.Context(), &out, data, list, used.opts))
	assert.Equal(t, "Added 2 podcasts, skipped 0 already added.\n", out.String())

	sess, err := session.OpenReadOnly(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	found, err := podcasts.Find(t.Context(), sess.Store, "Members Only")
	require.NoError(t, err)
	assert.True(t, found.Private)
	assert.NotContains(t, found.FeedURL, testToken)
	assert.Equal(t, private, used.creds.Items()[podcasts.FeedItem(found.ID)].Reveal())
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

			require.ErrorIs(t, Refresh(t.Context(), &out, data, "nothing at all", used.opts), podcasts.ErrNoPodcast)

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
