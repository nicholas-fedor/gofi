// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestEntryChecker covers the entries of a source that is gone, which cannot play, beside the
// entries of the sources gofi has.
func TestEntryChecker(t *testing.T) {
	t.Parallel()

	found, err := EntryChecker{Gone: []string{GoneServerKey}}.Check(t.Context(), []queue.Item{
		{Source: source.LocalKey, Ref: "/music/a.flac"}, {Source: GoneServerKey, Ref: "tr-1"},
	})
	require.NoError(t, err)
	assert.Equal(t, []availability.Availability{availability.Available, availability.SourceGone}, found)
}

// TestFavoriteChecker covers a favorite of a source that is gone and one its source does not hold
// anymore, beside one that plays.
func TestFavoriteChecker(t *testing.T) {
	t.Parallel()

	checker := FavoriteChecker{Gone: []string{GoneServerKey}, Missing: []string{"fav-2"}}
	found, err := checker.Check(t.Context(), []favorites.Favorite{
		{Source: source.LocalKey, Ref: "fav-1"}, {Source: GoneServerKey, Ref: "fav-3"}, {Source: source.LocalKey, Ref: "fav-2"},
	})
	require.NoError(t, err)
	assert.Equal(t, []availability.Availability{availability.Available, availability.SourceGone, availability.Missing}, found)
}

// TestRefChecker covers the entries told apart by their refs alone: a ref that starts with gone, one
// that starts with missing, and any other.
func TestRefChecker(t *testing.T) {
	t.Parallel()

	found, err := RefChecker{}.Check(t.Context(), []queue.Item{
		{Source: source.LocalKey, Ref: "gone-1"},
		{Source: source.LocalKey, Ref: "missing-2"},
		{Source: source.LocalKey, Ref: "/music/a.flac"},
	})
	require.NoError(t, err)
	assert.Equal(t, []availability.Availability{availability.SourceGone, availability.Missing, availability.Available}, found)
}
