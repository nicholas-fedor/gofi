// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/importer"
)

// errFake is the failure the fakes are set to return.
var errFake = errors.New("fake failure")

// TestThemeKeeper covers the keeper recording each theme and path it is handed and answering with
// what it is set to give, or with the failure it is set to return.
func TestThemeKeeper(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	th := &theme.Theme{ID: "kept"}
	imported := &importer.Imported{}
	keeper := &ThemeKeeper{
		Imported: imported, SavePath: "saved.toml", ExportPath: "exported.toml", Loaded: []*theme.Theme{th},
	}

	read, err := keeper.ReadTheme(ctx, "in.toml", nil)
	require.NoError(t, err)
	assert.Same(t, imported, read)

	require.NoError(t, keeper.KeepTheme(ctx, th))

	path, err := keeper.CreateTheme(ctx, th)
	require.NoError(t, err)
	assert.Equal(t, "saved.toml", path)

	path, err = keeper.ReplaceTheme(ctx, th)
	require.NoError(t, err)
	assert.Equal(t, "saved.toml", path)

	path, err = keeper.ExportTheme(ctx, th)
	require.NoError(t, err)
	assert.Equal(t, "exported.toml", path)

	loaded, err := keeper.LoadThemes(ctx)
	require.NoError(t, err)
	assert.Equal(t, []*theme.Theme{th}, loaded)

	keeper.ReadErr, keeper.SaveErr, keeper.KeepErr = errFake, errFake, errFake
	keeper.ExportErr, keeper.LoadErr = errFake, errFake

	_, err = keeper.ReadTheme(ctx, "other.toml", nil)
	require.ErrorIs(t, err, errFake)
	require.ErrorIs(t, keeper.KeepTheme(ctx, th), errFake)

	_, err = keeper.CreateTheme(ctx, th)
	require.ErrorIs(t, err, errFake)

	_, err = keeper.ReplaceTheme(ctx, th)
	require.ErrorIs(t, err, errFake)

	_, err = keeper.ExportTheme(ctx, th)
	require.ErrorIs(t, err, errFake)

	_, err = keeper.LoadThemes(ctx)
	require.ErrorIs(t, err, errFake)

	assert.Equal(t, []string{"in.toml", "other.toml"}, keeper.Reads)
	assert.Len(t, keeper.Kept, 2)
	assert.Len(t, keeper.Created, 2)
	assert.Len(t, keeper.Replaced, 2)
	assert.Len(t, keeper.Exported, 2)
	assert.Equal(t, 2, keeper.Loads)
}

// TestOver covers the sources of the browsers: the local files first, then the servers in order,
// each with the refresh its browser has.
func TestOver(t *testing.T) {
	t.Parallel()

	cached := &RefreshingBrowser{AlbumsBrowser: ListingBrowser("server:1", 1, 1), Refreshes: 0}
	srcs := Over(ListingBrowser(source.LocalKey, 1, 1), cached)

	require.Len(t, srcs, 2)
	assert.Equal(t, source.LocalKey, srcs[0].Key)
	assert.Equal(t, "Local", srcs[0].Name)
	assert.Nil(t, srcs[0].Refresh)
	assert.Equal(t, "server:1", srcs[1].Key)
	assert.Equal(t, "server 1", srcs[1].Name)

	require.NotNil(t, srcs[1].Refresh)
	srcs[1].Refresh()
	assert.Equal(t, 1, cached.Refreshes)
}
