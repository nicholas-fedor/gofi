// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package availability

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/accountstest"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
)

// TestAvailabilityString covers the names the CLI shows.
func TestAvailabilityString(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "available", Available.String())
	assert.Equal(t, "source removed", SourceGone.String())
	assert.Equal(t, "missing", Missing.String())
	assert.Equal(t, "unknown", Availability(9).String())
}

// TestCheck covers telling which tracks can still play from the database and the local files:
//   - a server's song while its account is there and after it is removed.
//   - a podcast episode that gofi keeps and one that it does not keep anymore.
//   - a local file, a moved one, a folder, and a relative path.
//   - an entry of a source gofi does not know.
//   - a station's play while the user keeps the station, after it is removed, and with no station.
func TestCheck(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	dir := t.TempDir()
	creds := secretstest.NewMemory()

	kept := accountstest.Add(t, db, creds, &accounts.Account{
		Added: testNow, Kind: "subsonic", Name: "home", URL: "https://music.example", User: "nick",
		Server: "navidrome", Extra: nil, Fields: nil, ID: 0, InSearch: true,
	}, nil)

	removed := accountstest.Add(t, db, creds, &accounts.Account{
		Added: testNow, Kind: "jellyfin", Name: "old", URL: "https://jf.example", User: "nick",
		Server: "", Extra: nil, Fields: nil, ID: 0, InSearch: true,
	}, nil)
	require.NoError(t, accounts.Remove(ctx, db, creds, &removed))

	exec(t, db, `INSERT INTO podcasts (id, feed_url, title, added) VALUES (1, 'https://feeds.example/a', 'A', 1);
		INSERT INTO episodes (id, podcast_id, guid, title, enclosure_url) VALUES (7, 1, 'g', 'Seven', '');
		INSERT INTO radio_stations (id, name, url, added) VALUES (3, 'FIP', 'https://fip.example/live', 1)`)

	file := writeFile(t, dir, "a.flac")

	checker := New(db, os.Stat)

	// cases lists each entry's source and ref and its availability.
	cases := []struct {
		// source is the entry's source key.
		source string
		// ref identifies the entry in its source.
		ref string
		// want is its availability.
		want Availability
	}{
		{source: kept.Key(), ref: "tr-1", want: Available},
		{source: removed.Key(), ref: "tr-2", want: SourceGone},
		{source: "podcast", ref: "7", want: Available},
		{source: "podcast", ref: "8", want: Missing},
		{source: "podcast", ref: "not-an-id", want: Missing},
		{source: "local", ref: file, want: Available},
		{source: "local", ref: filepath.Join(dir, "moved.flac"), want: Missing},
		{source: "local", ref: dir, want: Missing},
		{source: "local", ref: "a.flac", want: Missing},
		{source: "plex:99", ref: "1", want: SourceGone},
		{source: "radio", ref: "3", want: Available},
		{source: "radio", ref: "4", want: Missing},
		{source: "radio", ref: "", want: Missing},
	}

	items := make([]queue.Item, 0, len(cases))
	want := make([]Availability, 0, len(cases))

	for _, c := range cases {
		item := song(c.ref)
		item.Source, item.Ref = c.source, c.ref
		items = append(items, item)
		want = append(want, c.want)
	}

	found, err := checker.Check(ctx, items)
	require.NoError(t, err)
	assert.Equal(t, want, found)

	found, err = checker.Check(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, found)
}

// TestCheckFails covers checks whose database is closed.
func TestCheckFails(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	require.NoError(t, db.Close())

	checker := New(db, os.Stat)

	_, err := checker.Check(t.Context(), []queue.Item{song("A")})
	require.Error(t, err)

	_, err = checker.Sources(t.Context())
	require.Error(t, err)

	_, err = checker.Stations(t.Context())
	require.Error(t, err)
}

// TestSourcesAndStations covers the sources gofi has, which are the local files and each account.
// It also covers the stations the user keeps, by ID.
func TestSourcesAndStations(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)

	kept := accountstest.Add(t, db, secretstest.NewMemory(), &accounts.Account{
		Added: testNow, Kind: "subsonic", Name: "home", URL: "https://music.example", User: "nick",
		Server: "navidrome", Extra: nil, Fields: nil, ID: 0, InSearch: true,
	}, nil)

	exec(t, db, `INSERT INTO radio_stations (id, name, url, added) VALUES (3, 'FIP', 'https://fip.example/live', 1)`)

	checker := New(db, os.Stat)

	keys, err := checker.Sources(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"local": true, kept.Key(): true}, keys)

	stations, err := checker.Stations(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"3": true}, stations)
}
