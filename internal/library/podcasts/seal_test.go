// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestSeal covers moving a private feed's address out of a row that still holds it:
//   - the secrets store keeps the full address.
//   - the row keeps what a private podcast's does.
//   - the episode keeps its details and how far it played, with a hash for its GUID.
//   - a public podcast stays as it is.
//   - the episode still plays, found in a fresh fetch of the feed.
//   - neither the database file nor its log holds the token, while the store is still open.
//
// Sealing again moves nothing.
func TestSeal(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, host := newStore(t), newPrivateHost(t)
	lib, public := addFeed(t, db, newFeedServer(t, rssWith("Public", "A=a")))
	creds := useMemory(lib)

	oldAudio := host.server.URL + "/audio/1.mp3?sig=" + testToken
	id := insertLegacy(t, db, host.QueryURL(), oldAudio)

	require.True(t, filesHold(t, db, testToken), "the files hold the token before the move")

	sealed, err := lib.Seal(ctx)
	require.NoError(t, err)
	assert.Equal(t, Sealed{Moved: 1, Left: 0}, sealed)

	podcast, err := Get(ctx, db, id)
	require.NoError(t, err)
	assert.True(t, podcast.Private)
	assert.Equal(t, keptAddress(host.QueryURL()), podcast.FeedURL)
	assert.Empty(t, podcast.ImageURL)
	assert.Equal(t, "Legacy", podcast.Title)
	assert.Equal(t, host.QueryURL(), creds.Items()[FeedItem(id)].Reveal())

	episodes, err := Episodes(ctx, db, id, 0)
	require.NoError(t, err)
	require.Len(t, episodes, 1)
	assert.Empty(t, episodes[0].EnclosureURL)
	assert.Equal(t, sealGUID(oldAudio), episodes[0].GUID)
	assert.Equal(t, 5*time.Second, episodes[0].Position)
	assert.Equal(t, "Old 1", episodes[0].Title)

	kept, err := Get(ctx, db, public.ID)
	require.NoError(t, err)
	assert.Equal(t, public.FeedURL, kept.FeedURL, "a public podcast stays")
	assert.False(t, kept.Private)

	assert.False(t, rowsHold(t, db, testToken))
	assert.False(t, filesHold(t, db, testToken), "the files no longer hold the token")
	assert.Equal(t, "0", secureDelete(t, db), "secure_delete is off again")

	address, err := lib.Enclosure(ctx, &episodes[0])
	require.NoError(t, err)
	assert.Equal(t, oldAudio, address)

	sealed, err = lib.Seal(ctx)
	require.NoError(t, err)
	assert.Equal(t, Sealed{Moved: 0, Left: 0}, sealed)
}

// TestSealWithoutStore covers rows to move with no secrets store. They are left as they are and
// still work. The failure counts them.
func TestSealWithoutStore(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	lib := NewLibrary(db, httpx.NewClient())
	useMemory(lib).SetDown(true)

	full := "https://feeds.example/show?auth=" + testToken
	id := insertLegacy(t, db, full, "https://cdn.example/1.mp3?sig="+testToken)

	sealed, err := lib.Seal(ctx)
	require.ErrorIs(t, err, ErrNoSecrets)
	assert.Equal(t, Sealed{Moved: 0, Left: 1}, sealed)
	assert.NotContains(t, err.Error(), testToken)

	podcast, err := Get(ctx, db, id)
	require.NoError(t, err)
	assert.False(t, podcast.Private)
	assert.Equal(t, full, podcast.FeedURL, "the row is left as it was")
}

// TestSealWritesOnce covers sealing several podcasts at once, whose addresses the secrets store
// takes in one write, so the secrets file seals itself once rather than once a podcast.
func TestSealWritesOnce(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	lib := NewLibrary(db, httpx.NewClient())
	creds := useMemory(lib)

	first := insertLegacy(t, db, "https://feeds.example/one?auth="+testToken)
	second := insertLegacy(t, db, "https://feeds.example/two?auth="+testToken)

	sealed, err := lib.Seal(ctx)
	require.NoError(t, err)
	assert.Equal(t, Sealed{Moved: 2, Left: 0}, sealed)
	assert.Equal(t, 1, creds.Writes(), "the store takes both addresses in one write")
	assert.Equal(t, []string{FeedItem(first), FeedItem(second)}, slices.Sorted(maps.Keys(creds.Items())))
}

// TestSealWriteFails covers a row write that fails once the secrets store took the addresses.
// The store gets back what it held: an item that held an address keeps it, and an item that
// held none is removed. So the store never keeps the address of a podcast whose row was not
// sealed. The rows are left as they are and keep working.
func TestSealWriteFails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	lib := NewLibrary(db, httpx.NewClient())
	creds := useMemory(lib)

	first := insertLegacy(t, db, "https://feeds.example/one?auth="+testToken)
	second := insertLegacy(t, db, "https://feeds.example/two?auth="+testToken)

	require.NoError(t, creds.Set(ctx, map[string]secrets.Secret{FeedItem(first): secrets.New("earlier")}))
	require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `CREATE TRIGGER refuse BEFORE UPDATE ON podcasts
			BEGIN SELECT RAISE(ABORT, 'refused'); END`)

		return err
	}))

	sealed, err := lib.Seal(ctx)
	require.Error(t, err)
	assert.Equal(t, Sealed{Moved: 0, Left: 2}, sealed)
	assert.NotContains(t, err.Error(), testToken)
	assert.Equal(t, []string{FeedItem(first)}, slices.Sorted(maps.Keys(creds.Items())))
	assert.Equal(t, "earlier", creds.Items()[FeedItem(first)].Reveal(), "an item keeps what it held")

	podcast, err := Get(ctx, db, second)
	require.NoError(t, err)
	assert.False(t, podcast.Private)
	assert.Equal(t, "https://feeds.example/two?auth="+testToken, podcast.FeedURL, "the row is left as it was")
}

// TestSealNothing covers a database with no row to move, which never opens the secrets store.
func TestSealNothing(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	lib, _ := addFeed(t, db, newFeedServer(t, rssWith("Public", "A=a")))
	lib.UseSecrets(func(context.Context) (secrets.Store, error) {
		t.Error("the store opened")

		return nil, secrets.ErrUnavailable
	})

	sealed, err := lib.Seal(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Sealed{Moved: 0, Left: 0}, sealed)
}

// TestSealSameGUID covers two episodes whose GUIDs differ only in their query strings, which a
// private feed's GUIDs do not tell apart. The first keeps its row and the second's goes, as a
// refresh of the feed would find them.
func TestSealSameGUID(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	lib := NewLibrary(db, httpx.NewClient())
	useMemory(lib)

	id := insertLegacy(t, db, "https://feeds.example/show?auth="+testToken,
		"https://cdn.example/play?episode=1&sig="+testToken, "https://cdn.example/play?episode=2&sig="+testToken)

	sealed, err := lib.Seal(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, sealed.Moved)

	episodes, err := Episodes(ctx, db, id, 0)
	require.NoError(t, err)
	require.Len(t, episodes, 1)
	assert.Equal(t, "Old 1", episodes[0].Title)
}

// filesHold reports whether the database file or its write-ahead log holds text.
//
// Parameters:
//   - t: the test.
//   - db: the database, still open.
//   - text: the text, such as a token.
//
// Returns:
//   - bool: whether either file holds it.
func filesHold(t *testing.T, db *store.Store, text string) bool {
	t.Helper()

	for _, file := range []string{db.Path(), db.Path() + "-wal"} {
		data, err := os.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		require.NoError(t, err, filepath.Base(file))

		if bytes.Contains(data, []byte(text)) {
			return true
		}
	}

	return false
}

// secureDelete reads the secure_delete setting of the database's writer.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//
// Returns:
//   - string: the setting, 0 for off.
func secureDelete(t *testing.T, db *store.Store) string {
	t.Helper()

	var value string

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		return tx.QueryRowContext(t.Context(), `PRAGMA secure_delete`).Scan(&value)
	}))

	return value
}
