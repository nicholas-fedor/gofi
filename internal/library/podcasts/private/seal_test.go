// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package private

import (
	"bytes"
	"database/sql"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// sealedRow is what a podcast's row and its episodes' rows hold after a seal.
type sealedRow struct {
	// feedURL is the podcast's feed_url column.
	feedURL string
	// imageURL is the podcast's image_url column.
	imageURL string
	// guids are the episodes' GUIDs, oldest row first.
	guids []string
	// enclosures are the episodes' audio addresses, oldest row first.
	enclosures []string
	// positions are how far the episodes played in milliseconds, oldest row first.
	positions []int64
	// private is the podcast's private column.
	private bool
}

// TestSeal covers sealing a podcast whose row holds its feed's full address:
//   - the secrets store keeps the address under the podcast's item.
//   - the row keeps the address as shown with a fragment, the private mark and an empty address
//     for its cover art.
//   - the episodes lose their audio addresses and keep how far they played.
//   - a GUID that is an address becomes its hash, and another GUID stays.
//   - secure_delete is off again once the write ends.
//   - a podcast whose address the store cannot keep stays as it was and counts as left.
func TestSeal(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := newStore(t), secretstest.NewMemory()

	full := "https://feeds.example/show?auth=" + testToken
	audio := "https://cdn.example/1.mp3?sig=" + testToken
	id := insertFeed(t, db, full, audio, "plain-guid")

	long := "https://feeds.example/long?auth=" + strings.Repeat("x", maxSecretURL)
	longID := insertFeed(t, db, long)

	sealed, err := Seal(ctx, db, creds, []Feed{{ID: id, Title: "Members", FeedURL: full}, {ID: longID, Title: "Long", FeedURL: long}})
	require.ErrorIs(t, err, ErrTooLong)
	assert.Contains(t, err.Error(), "Long")
	assert.NotContains(t, err.Error(), testToken)
	assert.Equal(t, Sealed{Moved: 1, Left: 1}, sealed)

	assert.Equal(t, map[string]string{FeedItem(id): full}, revealed(creds))
	assert.Equal(t, sealedRow{
		feedURL: Kept(full), imageURL: "", private: true,
		guids: []string{SealGUID(audio), "plain-guid"}, enclosures: []string{"", ""}, positions: []int64{5000, 5000},
	}, readRow(t, db, id))

	left := readRow(t, db, longID)
	assert.Equal(t, long, left.feedURL, "the row the store cannot keep stays")
	assert.False(t, left.private)

	assert.Equal(t, "0", secureDelete(t, db), "secure_delete is off again")
}

// TestSealSecureDelete covers the rewrite of the rows with secure_delete on. The database is
// checkpointed first, which leaves in its log only the pages the rewrite writes. The feed's address
// has the token in its user info, near the start of the old row, where the shorter new row does not
// cover it. Without secure_delete the token would remain in the page's free space and be written to
// the log.
func TestSealSecureDelete(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)

	full := "https://member:" + testToken + "@feeds.example/show.xml"
	id := insertFeed(t, db, full, "https://cdn.example/1.mp3?sig="+testToken)

	require.NoError(t, db.Rewrite(ctx))
	require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error {
		return sealRows(ctx, tx, []Feed{{ID: id, Title: "Members", FeedURL: full}})
	}))

	wal, err := os.ReadFile(storetest.File(t, db) + "-wal")
	require.NoError(t, err)
	assert.NotEmpty(t, wal, "the rewrite is in the log")
	assert.False(t, bytes.Contains(wal, []byte(testToken)), "the log holds no address")
	assert.Equal(t, "0", secureDelete(t, db), "secure_delete is off again")
}

// TestSealSameGUID covers episodes whose sealed GUIDs meet, which a private feed's GUIDs do not
// tell apart. The earliest row with a GUID keeps it and the others' rows go:
//   - two addresses that differ only in their query strings keep the older row.
//   - a GUID that is already sealed stays, and an older address that seals to it goes.
func TestSealSameGUID(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := newStore(t), secretstest.NewMemory()

	first := "https://cdn.example/play?episode=1&sig=" + testToken
	second := "https://cdn.example/play?episode=2&sig=" + testToken
	other := "https://cdn.example/other?sig=" + testToken
	full := "https://feeds.example/show?auth=" + testToken
	id := insertFeed(t, db, full, first, second, other, SealGUID(other))

	sealed, err := Seal(ctx, db, creds, []Feed{{ID: id, Title: "Members", FeedURL: full}})
	require.NoError(t, err)
	assert.Equal(t, Sealed{Moved: 1, Left: 0}, sealed)

	assert.Equal(t, []string{SealGUID(first), SealGUID(other)}, readRow(t, db, id).guids)
	assert.Equal(t, []string{"Old 1", "Old 4"}, episodeTitles(t, db, id))
}

// TestSealWriteFails covers a row write that fails once the secrets store took the addresses.
// The store gets back what it had before. An item that had a value has it again, and an item that
// had none is removed. The store then keeps no address of a podcast whose row still has it. The
// rows stay as they were, and secure_delete is off again.
func TestSealWriteFails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := newStore(t), secretstest.NewMemory()

	first, second := "https://feeds.example/one?auth="+testToken, "https://feeds.example/two?auth="+testToken
	firstID, secondID := insertFeed(t, db, first, "guid"), insertFeed(t, db, second)

	require.NoError(t, creds.Set(ctx, map[string]secrets.Secret{FeedItem(firstID): secrets.New("earlier")}))
	require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `CREATE TRIGGER refuse BEFORE UPDATE ON episodes
			BEGIN SELECT RAISE(ABORT, 'refused'); END`)

		return err
	}))

	sealed, err := Seal(ctx, db, creds, []Feed{
		{ID: secondID, Title: "Two", FeedURL: second}, {ID: firstID, Title: "One", FeedURL: first},
	})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), testToken)
	assert.Equal(t, Sealed{Moved: 0, Left: 2}, sealed)
	assert.Equal(t, map[string]string{FeedItem(firstID): "earlier"}, revealed(creds))

	for id, full := range map[int64]string{firstID: first, secondID: second} {
		row := readRow(t, db, id)
		assert.Equal(t, full, row.feedURL, "the updates before the failure roll back")
		assert.False(t, row.private)
	}

	assert.Equal(t, "0", secureDelete(t, db), "secure_delete is off again")
}

// TestSealStoreDown covers a secrets store that cannot take the addresses. The rows do not
// change.
func TestSealStoreDown(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := newStore(t), secretstest.NewMemory()
	creds.SetDown(true)

	full := "https://feeds.example/show?auth=" + testToken
	id := insertFeed(t, db, full)

	sealed, err := Seal(ctx, db, creds, []Feed{{ID: id, Title: "Members", FeedURL: full}})
	require.ErrorIs(t, err, secrets.ErrUnavailable)
	assert.Equal(t, Sealed{Moved: 0, Left: 1}, sealed)
	assert.Equal(t, full, readRow(t, db, id).feedURL)
}

// TestSealNothing covers no podcast to seal, which writes nothing to the secrets store.
func TestSealNothing(t *testing.T) {
	t.Parallel()

	creds := secretstest.NewMemory()

	sealed, err := Seal(t.Context(), newStore(t), creds, nil)
	require.NoError(t, err)
	assert.Equal(t, Sealed{Moved: 0, Left: 0}, sealed)
	assert.Zero(t, creds.Writes())
}

// newStore opens an empty database in a temporary directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func newStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	return db
}

// insertFeed adds a podcast whose row holds its feed's full address and cover art with the token.
// Each GUID adds an episode with that GUID as its audio address, titled Old 1, Old 2 and on, that
// played for 5 seconds.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - rawURL: the feed's full address.
//   - guids: the episodes' GUIDs, oldest first.
//
// Returns:
//   - int64: the podcast's ID.
func insertFeed(t *testing.T, db *store.Store, rawURL string, guids ...string) int64 {
	t.Helper()

	var id int64

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		err := tx.QueryRowContext(t.Context(), `INSERT INTO podcasts (feed_url, title, image_url, added)
			VALUES (?, 'Members', 'https://cdn.example/cover.jpg?sig=`+testToken+`', 1) RETURNING id`, rawURL).Scan(&id)
		if err != nil {
			return err
		}

		for i, guid := range guids {
			_, err = tx.ExecContext(t.Context(), `INSERT INTO episodes (podcast_id, guid, title, enclosure_url,
				position_ms) VALUES (?, ?, ?, ?, 5000)`, id, guid, fmt.Sprintf("Old %d", i+1), guid)
			if err != nil {
				return err
			}
		}

		return nil
	}))

	return id
}

// readRow reads what a podcast's row and its episodes' rows hold.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - id: the podcast's ID.
//
// Returns:
//   - sealedRow: the rows' columns.
func readRow(t *testing.T, db *store.Store, id int64) sealedRow {
	t.Helper()

	var row sealedRow

	require.NoError(t, db.Read().QueryRowContext(t.Context(),
		`SELECT feed_url, image_url, private FROM podcasts WHERE id = ?`, id).Scan(&row.feedURL, &row.imageURL, &row.private))

	rows, err := db.Read().QueryContext(t.Context(),
		`SELECT guid, enclosure_url, position_ms FROM episodes WHERE podcast_id = ? ORDER BY id`, id)
	require.NoError(t, err)

	defer func() { assert.NoError(t, rows.Close()) }()

	for rows.Next() {
		var (
			guid, enclosure string
			position        int64
		)

		require.NoError(t, rows.Scan(&guid, &enclosure, &position))

		row.guids = append(row.guids, guid)
		row.enclosures = append(row.enclosures, enclosure)
		row.positions = append(row.positions, position)
	}

	require.NoError(t, rows.Err())

	return row
}

// episodeTitles reads the titles of a podcast's episodes, oldest row first.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - id: the podcast's ID.
//
// Returns:
//   - []string: the titles.
func episodeTitles(t *testing.T, db *store.Store, id int64) []string {
	t.Helper()

	titles, err := store.Rows(t.Context(), db.Read(), func(rows *sql.Rows) (string, error) {
		var title string

		return title, rows.Scan(&title)
	}, `SELECT title FROM episodes WHERE podcast_id = ? ORDER BY id`, id)
	require.NoError(t, err)

	return titles
}

// revealed returns the values in a secrets store, by item name.
//
// Parameters:
//   - creds: the store.
//
// Returns:
//   - map[string]string: the values.
func revealed(creds *secretstest.Memory) map[string]string {
	items := creds.Items()
	values := make(map[string]string, len(items))

	for _, name := range slices.Sorted(maps.Keys(items)) {
		values[name] = items[name].Reveal()
	}

	return values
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
