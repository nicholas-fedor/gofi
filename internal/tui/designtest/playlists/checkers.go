// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// EntryChecker tells which entries of gofi's playlists and which plays can still play, from memory,
// as the store and the files tell it.
type EntryChecker struct {
	// Gone lists the keys of the sources gofi does not have anymore.
	//
	// An item of one is [availability.SourceGone], and every other item is [availability.Available].
	Gone []string
}

// FavoriteChecker tells which favorites can still play, from memory, as the store and the files
// tell it.
type FavoriteChecker struct {
	// Gone lists the keys of the sources gofi does not have anymore, whose favorites are
	// [availability.SourceGone].
	Gone []string
	// Missing lists the refs of the favorites their sources do not hold anymore, which are
	// [availability.Missing].
	Missing []string
}

// RefChecker tells which entries of gofi's playlists can still play by their refs alone.
//
// An entry whose ref starts with gone is [availability.SourceGone], one whose ref starts with
// missing is [availability.Missing], and every other entry is [availability.Available].
type RefChecker struct{}

// The fakes tell the playlists library and the favorites library what can still play.
var (
	_ playlists.Checker = EntryChecker{Gone: nil}
	_ favorites.Checker = FavoriteChecker{Gone: nil, Missing: nil}
	_ playlists.Checker = RefChecker{}
)

// Check returns whether each item can still play, in the order of items.
//
// Parameters:
//   - items: the entries' items.
//
// Returns:
//   - []availability.Availability: one per item.
//   - error: always nil.
func (c EntryChecker) Check(_ context.Context, items []queue.Item) ([]availability.Availability, error) {
	found := make([]availability.Availability, 0, len(items))

	for i := range items {
		found = append(found, availableUnless(slices.Contains(c.Gone, items[i].Source), false))
	}

	return found, nil
}

// Check returns whether each favorite can still play, in the favorites' order.
//
// Parameters:
//   - favs: the favorites.
//
// Returns:
//   - []availability.Availability: one per favorite.
//   - error: always nil.
func (c FavoriteChecker) Check(_ context.Context, favs []favorites.Favorite) ([]availability.Availability, error) {
	found := make([]availability.Availability, 0, len(favs))

	for i := range favs {
		gone, missing := slices.Contains(c.Gone, favs[i].Source), slices.Contains(c.Missing, favs[i].Ref)

		found = append(found, availableUnless(gone, missing))
	}

	return found, nil
}

// Check returns whether each item can still play by its ref, in the order of items.
//
// Parameters:
//   - items: the entries' items.
//
// Returns:
//   - []availability.Availability: one per item.
//   - error: always nil.
func (RefChecker) Check(_ context.Context, items []queue.Item) ([]availability.Availability, error) {
	found := make([]availability.Availability, 0, len(items))

	for i := range items {
		ref := items[i].Ref

		found = append(found, availableUnless(strings.HasPrefix(ref, "gone"), strings.HasPrefix(ref, "missing")))
	}

	return found, nil
}

// availableUnless returns what can play of an item whose source may be gone or whose source may not
// hold it anymore.
//
// Parameters:
//   - gone: whether its source is gone.
//   - missing: whether its source does not hold it anymore.
//
// Returns:
//   - availability.Availability: [availability.SourceGone], [availability.Missing], or
//     [availability.Available].
func availableUnless(gone, missing bool) availability.Availability {
	switch {
	case gone:
		return availability.SourceGone
	case missing:
		return availability.Missing
	default:
		return availability.Available
	}
}
