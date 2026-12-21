// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
)

// refreshingBrowser is a source's browser that keeps answers as a cache does, so ctrl+r has something
// to empty.
//
// It counts the calls to Refresh and serves its calls from the albums browser.
type refreshingBrowser struct {
	*library.AlbumsBrowser

	// Refreshes counts the calls to Refresh.
	Refreshes int
}

// The refreshing browser serves the TUI as a source's browser.
var _ source.Browser = (*refreshingBrowser)(nil)

// Refresh counts the call.
func (r *refreshingBrowser) Refresh() {
	r.Refreshes++
}

// TestOver covers the sources of the browsers. The local files come first and then the servers in
// order, each with the refresh its browser has.
func TestOver(t *testing.T) {
	t.Parallel()

	cached := &refreshingBrowser{AlbumsBrowser: ListingBrowser("server:1", 1, 1), Refreshes: 0}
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
