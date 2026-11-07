// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestNewConnection covers the local source:
//   - browsing, searching and fetching covers from the index through one catalog.
//   - being listed under the local key, in search.
//   - offering the orders the catalog lists albums in.
//   - opening the files.
func TestNewConnection(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	src := NewConnection(db)

	assert.Equal(t, source.LocalKey, src.Key)
	assert.Equal(t, "Local", src.Name)
	assert.Equal(t, source.LocalKey, src.Kind)
	assert.Equal(t, source.StatusConnected, src.Status)
	assert.True(t, src.InSearch)
	require.NoError(t, src.Err)
	assert.IsType(t, &Catalog{}, src.Browser)
	assert.Same(t, src.Browser, src.Searcher, "one catalog browses and searches")
	assert.Same(t, src.Browser, src.Art, "the catalog fetches the covers")
	assert.Equal(t, AlbumSorts(), src.Sorts)
	assert.Empty(t, src.Host, "the local files have no host")
	assert.IsType(t, &Source{}, src.Open, "the files open from their paths")

	page, err := src.Browser.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10})
	require.NoError(t, err, "the catalog reads the store it was given")
	assert.Empty(t, page.Items)
}
