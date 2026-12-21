// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history_test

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
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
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

// TestNoAddressStored covers rule 9 for the favorites and the history.
//
// A station the user added with a token in its stream address is a favorite by its ID and plays as
// its ID. Its address is stored in its own station row only, and in no row of either table.
//
// Two more leave their tokens in no file of the database once it is closed: a private podcast's
// episode, played and marked, and a station played from a directory and never added. Those files
// are the database, its WAL, its shared memory, and a backup.
func TestNoAddressStored(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	dir := t.TempDir()
	stationToken, podcastToken, browsedToken := randomToken(t), randomToken(t), randomToken(t)

	db, err := store.Open(ctx, filepath.Join(dir, "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	favs, plays := favorites.NewLibrary(db, queuetest.Empty, favorites.NewStoreChecker(db, os.Stat)), history.NewLog(db)

	stream := "https://radio.example/live?token=" + stationToken
	_, err = stations.NewLibrary(db).AddStation(ctx, "Members Radio", stream, stations.Details{})
	require.NoError(t, err)

	station := queue.Item{Source: "radio", Ref: stream, Title: "Members Radio"}
	mark(t, favs, &station)
	require.NoError(t, plays.Record(ctx, &history.Heard{
		Started: time.Now(), StreamTitle: "Air - Alone in Kyoto", Item: station, Heard: 30 * time.Second,
	}))

	browsed := queue.Item{Source: "radio", Ref: "https://dir.example/s?token=" + browsedToken, Title: "Browsed"}
	require.NoError(t, plays.Record(ctx, &history.Heard{
		Started: time.Now(), StreamTitle: "", Item: browsed, Heard: 30 * time.Second,
	}))

	_, err = favs.Current(ctx, &browsed, favorites.KindStation)
	require.ErrorIs(t, err, stations.ErrNotAdded)

	episode := privateEpisode(t, db, podcastToken)
	mark(t, favs, &episode)
	require.NoError(t, plays.Record(ctx, &history.Heard{
		Started: time.Now(), StreamTitle: "", Item: episode, Heard: 30 * time.Second,
	}))

	for _, table := range []string{"favorites", "plays"} {
		for _, text := range []string{"://", stationToken, podcastToken, browsedToken} {
			assert.Zero(t, rowsHolding(t, db, table, text), "no row of %s holds %s", table, text)
		}
	}

	require.NoError(t, db.Backup(ctx, filepath.Join(dir, "gofi.db.bak")))
	require.NoError(t, db.Close())

	assert.Empty(t, holding(t, dir, podcastToken), "no file of the database holds the podcast's token")
	assert.Empty(t, holding(t, dir, browsedToken), "no file of the database holds the browsed station's token")
}

// mark marks an item as a favorite, as the current item, failing the test on error.
//
// Parameters:
//   - t: the test.
//   - favs: the favorites.
//   - item: the item.
func mark(t *testing.T, favs *favorites.Library, item *queue.Item) {
	t.Helper()

	fav, err := favs.Current(t.Context(), item, favorites.KindTrack)
	require.NoError(t, err)

	marked, err := favs.Toggle(t.Context(), []favorites.Favorite{fav})
	require.NoError(t, err)
	require.True(t, marked)
}

// privateEpisode adds a private podcast, served by a test server, whose feed and episode addresses
// include the token, and returns its episode's queue item.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - token: the feed's token.
//
// Returns:
//   - queue.Item: the episode's item, whose ref is its ID.
func privateEpisode(t *testing.T, db *store.Store, token string) queue.Item {
	t.Helper()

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

	podcast, err := pods.Add(t.Context(), host.URL+"/feed.xml?token="+token)
	require.NoError(t, err)
	require.True(t, podcast.Private)

	episodes, err := podcasts.Episodes(t.Context(), db, podcast.ID, 1)
	require.NoError(t, err)
	require.Len(t, episodes, 1)

	item := ipctest.Played(t, db, podcast.Title, "1")
	require.Equal(t, strconv.FormatInt(episodes[0].ID, 10), item.Ref, "the item names the episode by its ID")
	require.NotContains(t, item.Ref, token)

	return item
}

// rowsHolding counts the rows of a table any of whose columns holds text.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - table: the table, a constant.
//   - text: the text.
//
// Returns:
//   - int: how many rows hold it.
func rowsHolding(t *testing.T, db *store.Store, table, text string) int {
	t.Helper()

	rows, err := db.Read().QueryContext(t.Context(), `SELECT name FROM pragma_table_info(?)`, table)
	require.NoError(t, err)

	var columns []string

	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		columns = append(columns, "instr(CAST("+name+" AS TEXT), ?1) > 0")
	}

	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	require.NotEmpty(t, columns)

	var count int
	require.NoError(t, db.Read().QueryRowContext(t.Context(),
		`SELECT count(*) FROM `+table+` WHERE `+strings.Join(columns, " OR "), text).Scan(&count))

	return count
}

// holding returns the files under dir whose bytes hold text.
//
// Parameters:
//   - t: the test.
//   - dir: the directory.
//   - text: the text.
//
// Returns:
//   - []string: the files.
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

// randomToken returns a random token, too long to appear in a fixture by chance.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: 32 hex digits.
func randomToken(t *testing.T) string {
	t.Helper()

	raw := make([]byte, 16)
	_, err := rand.Read(raw)
	require.NoError(t, err)

	return hex.EncodeToString(raw)
}
