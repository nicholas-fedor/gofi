// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestFindOverFind covers a find started while another holds its results, as one an artist was
// opened from does, keeping the scope from before the first, and ending a search that is no
// find changing nothing.
func TestFindOverFind(t *testing.T) {
	t.Parallel()

	s := newState(t, designtest.IdleSearchMembers(t))
	s.setScope(designtest.SearchNavidromeKey)

	s.Find(sources.LocalKey, search.KindAlbums)
	s.Find(sources.LocalKey, search.KindTracks)
	assert.Equal(t, "Local", s.scopeName())
	assert.Equal(t, "tracks", s.kindName())

	s.endFind()
	assert.Equal(t, designtest.SearchNavidromeKey, s.scope)
	assert.Equal(t, search.KindAll, s.kind)

	s.endFind()
	assert.Equal(t, designtest.SearchNavidromeKey, s.scope, "a search that is no find stays")
}
