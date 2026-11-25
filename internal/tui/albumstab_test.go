// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
)

// TestAlbumsSourceSet covers the lineup as the Albums view lists under it: its generation, a
// new one, the status an outcome gives a source, and a source's album count.
func TestAlbumsSourceSet(t *testing.T) {
	t.Parallel()

	m, _ := browsingModel(t, listingBrowser(source.LocalKey, 3, 3))
	set := m.Active.ForTab(sourcelist.CountAlbums, nil, "")

	_, gen := set.Generation()
	set.Bump()

	_, after := set.Generation()
	assert.Equal(t, gen+1, after)

	set.Report(after, source.LocalKey, nil)
	set.Tallied(source.LocalKey, 3)

	src, ok := m.Active.Active()
	require.True(t, ok)
	assert.Equal(t, source.StatusConnected, src.Status)

	count, counted := m.Follower.Total(source.LocalKey)
	assert.True(t, counted)
	assert.Equal(t, 3, count)
}
