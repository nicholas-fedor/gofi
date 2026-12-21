// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// privateFeed is a private podcast's feed, whose cover art and episode addresses include the token.
// %[1]s becomes the host's address and %[2]s the token.
const privateFeed = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel>
  <title>Members Only</title><itunes:author>Gofi Radio</itunes:author>
  <itunes:image href="%[1]s/cover.jpg?sig=%[2]s"/>
  <item><title>Bonus</title><guid>%[1]s/audio/1.mp3?sig=%[2]s</guid>
    <pubDate>Fri, 09 Oct 2026 07:00:00 GMT</pubDate>
    <enclosure url="%[1]s/audio/1.mp3?sig=%[2]s" type="audio/mpeg"/></item>
</channel></rss>`

// TestPrivateEpisodeStoresNoAddress covers rule 9 for a playlist holding a private podcast's
// episode:
//   - the entry keeps the episode's ID as its ref.
//   - a radio station and an address ref that includes the token are left out.
//   - once the database is closed, the token is in none of the files in its directory. Those are
//     the database, its WAL, its shared memory, and a backup.
func TestPrivateEpisodeStoresNoAddress(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	token := randomToken(t)
	dir := t.TempDir()

	db, err := store.Open(ctx, filepath.Join(dir, "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != token {
			w.WriteHeader(http.StatusForbidden)

			return
		}

		_, _ = fmt.Fprintf(w, privateFeed, "http://"+r.Host, token)
	}))
	t.Cleanup(host.Close)

	pods := podcasts.NewLibrary(db, httpx.NewClient())
	creds := secretstest.NewMemory()
	pods.UseSecrets(func(context.Context) (secrets.Store, error) { return creds, nil })

	podcast, err := pods.Add(ctx, host.URL+"/feed.xml?token="+token)
	require.NoError(t, err)
	require.True(t, podcast.Private)

	episodes, err := podcasts.Episodes(ctx, db, podcast.ID, 1)
	require.NoError(t, err)
	require.Len(t, episodes, 1)

	episode := episodes[0]

	lib := playlists.NewLibrary(db, queuetest.Empty, availability.New(db, os.Stat))

	_, err = lib.Create(ctx, "Members")
	require.NoError(t, err)

	played := ipctest.Played(t, db, podcast.Title, "1")
	addressed := played
	addressed.Source, addressed.Ref = "youtube:4", host.URL+"/audio/1.mp3?sig="+token
	radio := queue.Item{
		Source: "radio", Ref: host.URL + "/live?token=" + token, Title: "Live", Artist: "", Album: "", AlbumRef: "",
		Format: audio.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0}, Gain: audio.Gain{}, Year: 0,
		Disc: 0, Number: 0, TrackCount: 0, Duration: 0,
	}

	added, err := lib.Add(ctx, "Members", []queue.Item{played, addressed, radio})
	require.NoError(t, err)
	assert.Equal(t, 1, added.Added)
	assert.Equal(t, 2, added.Skipped)

	page, err := lib.Entries(ctx, added.Playlist.ID, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Equal(t, source.PodcastKey, page.Items[0].Item.Source)
	assert.Equal(t, strconv.FormatInt(episode.ID, 10), page.Items[0].Item.Ref, "the entry keeps the episode's ID")
	assert.Equal(t, availability.Available, page.Items[0].Availability)

	require.NoError(t, db.Close())
	assert.Empty(t, holding(t, dir, token), "no file of the database holds the token")
}

// TestRemovedPodcastLeavesEntries covers an entry whose podcast the user removed, which stays and
// is listed as missing, and which playing the playlist skips.
func TestRemovedPodcastLeavesEntries(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, privateFeed, "http://"+r.Host, "public")
	}))
	t.Cleanup(host.Close)

	pods := podcasts.NewLibrary(db, httpx.NewClient())

	podcast, err := pods.Add(ctx, host.URL+"/feed.xml")
	require.NoError(t, err)

	episodes, err := podcasts.Episodes(ctx, db, podcast.ID, 1)
	require.NoError(t, err)
	require.Len(t, episodes, 1)

	lib := playlists.NewLibrary(db, queuetest.Empty, availability.New(db, os.Stat))

	_, err = lib.Create(ctx, "Talk")
	require.NoError(t, err)

	added, err := lib.Add(ctx, "Talk", []queue.Item{ipctest.Played(t, db, podcast.Title, "1")})
	require.NoError(t, err)

	_, err = pods.Remove(ctx, podcast.Title)
	require.NoError(t, err)

	page, err := lib.Entries(ctx, added.Playlist.ID, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	require.Len(t, page.Items, 1, "the entry stays")
	assert.Equal(t, availability.Missing, page.Items[0].Availability)

	items, skipped, err := lib.Items(ctx, added.Playlist.ID)
	require.NoError(t, err)
	assert.Empty(t, items)
	assert.Equal(t, 1, skipped)
}

// randomToken returns a random token, too long to appear in a test's text by chance.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the token.
func randomToken(t *testing.T) string {
	t.Helper()

	raw := make([]byte, 16)
	_, err := rand.Read(raw)
	require.NoError(t, err)

	return "tok" + hex.EncodeToString(raw)
}

// holding returns the files under dir whose bytes hold text.
//
// Parameters:
//   - t: the test.
//   - dir: the directory.
//   - text: the text.
//
// Returns:
//   - []string: the files that hold it.
func holding(t *testing.T, dir, text string) []string {
	t.Helper()

	var found []string

	files := 0

	require.NoError(t, filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		files++

		if bytes.Contains(body, []byte(text)) {
			found = append(found, path)
		}

		return nil
	}))
	require.Positive(t, files, "the directory holds the database")

	return found
}
