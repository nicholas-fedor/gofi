// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
)

// TestSearchSourceSet covers the lineup as the Search view sees it: its participants, its
// generation, and a report that sets a source's status.
func TestSearchSourceSet(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)
	set := m.Active.ForTab(sourcelist.CountAlbums, nil, "")

	members := set.Participants()
	listed := m.Follower.All()
	require.Len(t, members, len(listed))

	for i := range listed {
		want := search.Participant{
			Searcher: listed[i].Searcher, Key: listed[i].Key, Name: listed[i].Name, InSearch: listed[i].InSearch,
		}
		assert.Equal(t, want, members[i])
	}

	_, gen := set.Generation()
	_, want := m.Active.Generation()
	assert.Equal(t, want, gen)

	set.Report(gen, library.SearchNavidromeKey, library.ErrHTTP500)
	assert.Equal(t, source.StatusOffline, statusOfSource(t, m, library.SearchNavidromeKey))
}
