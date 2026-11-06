// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestScrobbleRefusedMigration covers migrating a database from the version before scrobble links
// record a refused sign-in. A link keeps its account, and no link counts as refused.
func TestScrobbleRefusedMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_scrobble_refused.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO scrobble_links (service, username, linked) VALUES ('lastfm', 'nick', 100)`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version)})
	require.NoError(t, err)

	defer db.Close()

	assert.Equal(t, []string{"service", "username", "linked", "refused"}, columns(t, db, "scrobble_links"))

	var (
		user    string
		refused bool
	)

	require.NoError(t, db.Read().QueryRowContext(ctx,
		`SELECT username, refused IS NOT NULL FROM scrobble_links WHERE service = 'lastfm'`).Scan(&user, &refused))
	assert.Equal(t, "nick", user)
	assert.False(t, refused)
}
