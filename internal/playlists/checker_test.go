// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// TestStoreChecker covers telling which entries can still play from the database and the local
// files: a server's song while its account is there and after it is removed, a podcast episode
// gofi keeps and one it no longer does, a local file, a moved one, a folder and a relative
// path, and an entry of a source gofi does not know.
func TestStoreChecker(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	dir := t.TempDir()
	creds := secretstest.NewMemory()

	kept, err := accounts.Add(ctx, db, creds, &accounts.Account{
		Added: testNow, Kind: "subsonic", Name: "home", URL: "https://music.example", User: "nick",
		Server: "navidrome", Extra: nil, Fields: nil, ID: 0, InSearch: true,
	}, nil)
	require.NoError(t, err)

	removed, err := accounts.Add(ctx, db, creds, &accounts.Account{
		Added: testNow, Kind: "jellyfin", Name: "old", URL: "https://jf.example", User: "nick",
		Server: "", Extra: nil, Fields: nil, ID: 0, InSearch: true,
	}, nil)
	require.NoError(t, err)
	require.NoError(t, accounts.Remove(ctx, db, creds, &removed))

	exec(t, db, `INSERT INTO podcasts (id, feed_url, title, added) VALUES (1, 'https://feeds.example/a', 'A', 1);
		INSERT INTO episodes (id, podcast_id, guid, title, enclosure_url) VALUES (7, 1, 'g', 'Seven', '')`)

	file := writeFile(t, dir, "a.flac")

	checker := NewChecker(db, os.Stat)

	// cases lists each entry's source and ref and its availability.
	cases := []struct {
		// source is the entry's source key.
		source string
		// ref is its ref.
		ref string
		// want is its availability.
		want Availability
	}{
		{source: remote.Key(&kept), ref: "tr-1", want: Available},
		{source: remote.Key(&removed), ref: "tr-2", want: SourceGone},
		{source: "podcast", ref: "7", want: Available},
		{source: "podcast", ref: "8", want: Missing},
		{source: "podcast", ref: "not-an-id", want: Missing},
		{source: "local", ref: file, want: Available},
		{source: "local", ref: filepath.Join(dir, "moved.flac"), want: Missing},
		{source: "local", ref: dir, want: Missing},
		{source: "local", ref: "a.flac", want: Missing},
		{source: "plex:99", ref: "1", want: SourceGone},
	}

	items := make([]playback.Item, 0, len(cases))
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

// TestStoreCheckerFails covers a check whose database is closed, which fails.
func TestStoreCheckerFails(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	require.NoError(t, db.Close())

	_, err := NewChecker(db, os.Stat).Check(t.Context(), []playback.Item{song("A")})
	require.Error(t, err)
}

// TestAvailabilityString covers the names the CLI shows.
func TestAvailabilityString(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "available", Available.String())
	assert.Equal(t, "source removed", SourceGone.String())
	assert.Equal(t, "missing", Missing.String())
	assert.Equal(t, "unknown", Availability(9).String())
}
