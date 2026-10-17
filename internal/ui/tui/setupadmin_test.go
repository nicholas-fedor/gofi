// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// setupFixture returns a library admin over a fresh database, and a music folder in the test
// home holding the library package's fixture tree, removed when the test ends. It is called
// once per top-level test.
func setupFixture(t *testing.T) (*libraryAdmin, *store.Store, string) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	// The folder sits in the test home, where t.TempDir does not, so a ~ path names it. Each test
	// gets its own.
	music := filepath.Join(xdg.Home, "music-"+t.Name())
	t.Cleanup(func() { _ = os.RemoveAll(music) })

	tree := filepath.Join(music, "tree")
	require.NoError(t, os.CopyFS(tree, os.DirFS(filepath.Join("..", "..", "sources", "local", "testdata", "music"))))

	return newLibraryAdmin(db, settings.New(db, settings.Builtin()), nil), db, tree
}

// TestLibraryAdminCountFiles covers counting a folder given under ~, as the first run shows
// it, and a folder that is not there counting as missing.
func TestLibraryAdminCountFiles(t *testing.T) {
	t.Parallel()

	admin, _, tree := setupFixture(t)
	short := format.HomePath(tree)
	require.NotEqual(t, tree, short, "the folder is under the home")

	found, err := admin.CountFiles(t.Context(), []string{short, "/no/such/folder", ""})
	require.NoError(t, err)
	assert.Equal(t, 5, found.Files)
	assert.Equal(t, []string{"", "/no/such/folder"}, found.Missing)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = admin.CountFiles(ctx, []string{short})
	require.ErrorIs(t, err, context.Canceled)
}

// TestLibraryAdminKeepAndScan covers keeping the folders, which the setting stores expanded, and
// scanning them, which indexes their albums for the local files.
func TestLibraryAdminKeepAndScan(t *testing.T) {
	t.Parallel()

	admin, db, tree := setupFixture(t)
	ctx := t.Context()

	require.NoError(t, admin.KeepFolders(ctx, []string{format.HomePath(tree)}))

	kept, err := admin.cfg.Paths(ctx, libraryPathsKey)
	require.NoError(t, err)
	assert.Equal(t, []string{tree}, kept)

	res, err := admin.Scan(ctx)
	require.NoError(t, err)
	assert.Positive(t, res.Added)

	page, err := local.NewCatalog(db, sources.LocalKey).Albums(ctx, sources.AlbumQuery{
		Sort: sources.SortAdded, Artist: "", Offset: 0, Limit: 10,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, page.Items)

	require.Error(t, admin.KeepFolders(ctx, []string{""}))

	require.NoError(t, db.Close())

	_, err = admin.Scan(ctx)
	require.Error(t, err)
}

// TestLibraryAdminAddStation covers adding a station with the genre and country the user gave,
// which the Radio view then lists, and refusing a stream address that is not http or https.
func TestLibraryAdminAddStation(t *testing.T) {
	t.Parallel()

	admin, db, _ := setupFixture(t)
	ctx := t.Context()

	require.NoError(t, admin.AddStation(ctx, "FIP", "https://icecast.radiofrance.fr/fip-hifi.aac",
		stations.Details{Genre: "Jazz / eclectic", Country: "fr"}))
	require.ErrorIs(t, admin.AddStation(ctx, "Bad", "ftp://radio", stations.Details{}), stations.ErrBadURL)

	all, err := stations.List(ctx, db)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, "FIP", all[0].Name)
	assert.Equal(t, "Jazz / eclectic", all[0].Genre)
	assert.Equal(t, "FR", all[0].Country)
}
