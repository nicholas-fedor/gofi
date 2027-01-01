// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcelist

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/mocks"
)

// goneWarmer warms nothing and knows the item gone cannot play.
type goneWarmer struct{}

// heldChecker says the item preview plays only a preview.
type heldChecker struct{}

// The fakes implement a source's warmer and its availability checker.
var (
	_ source.Warmer              = goneWarmer{}
	_ source.AvailabilityChecker = heldChecker{}
)

// Warm warms nothing.
//
// Returns:
//   - error: always nil.
func (goneWarmer) Warm(context.Context, string) error { return nil }

// Unavailable reports whether the item is gone.
//
// Parameters:
//   - ref: the item's ref.
//
// Returns:
//   - bool: whether it is gone.
func (goneWarmer) Unavailable(ref string) bool { return ref == "gone" }

// Availability says the item preview plays a preview.
//
// Parameters:
//   - ref: the item's ref.
//
// Returns:
//   - catalog.Availability: whether it plays in full or as a preview.
func (heldChecker) Availability(ref string) catalog.Availability {
	if ref == "preview" {
		return catalog.PreviewOnly
	}

	return catalog.Available
}

// TestAvailability covers what the follower says of a track. It is unavailable when its source
// found it cannot play, and otherwise what the source's listings say. A track is available on a
// source that knows nothing or is not listed. Only a source that warms is a warmer.
func TestAvailability(t *testing.T) {
	t.Parallel()

	tube := source.Connection{
		Key: "tube:1", Name: "YouTube",
		Warm: goneWarmer{},
	}
	cloud := source.Connection{Key: "cloud:1", Name: "SoundCloud"}
	cloud.Avail = heldChecker{}
	local := source.Connection{Key: source.LocalKey, Name: "Local"}

	listed := NewFollower([]source.Connection{local, tube, cloud})

	assert.Equal(t, catalog.Unavailable, listed.Availability("tube:1", "gone"))
	assert.Equal(t, catalog.Available, listed.Availability("tube:1", "here"))
	assert.Equal(t, catalog.PreviewOnly, listed.Availability("cloud:1", "preview"))
	assert.Equal(t, catalog.Available, listed.Availability(source.LocalKey, "a.flac"))
	assert.Equal(t, catalog.Available, listed.Availability("nowhere:1", "gone"))

	_, ok := listed.Warmer("tube:1")
	assert.True(t, ok)

	_, ok = listed.Warmer(source.LocalKey)
	assert.False(t, ok)

	assert.Nil(t, artOf(listed, "nowhere:1"), "a source the follower does not hold fetches no covers")
	assert.Nil(t, artOf(listed, source.LocalKey), "a source with no fetcher fetches none")
}

// artOf returns what fetches the covers of a source.
//
// Parameters:
//   - f: the follower.
//   - key: the source's key.
//
// Returns:
//   - source.ArtFetcher: the fetcher, or nil.
func artOf(f *Follower, key string) source.ArtFetcher {
	fetcher, _ := f.ArtFetcher(key)

	return fetcher
}

// TestArtOrigin covers the origin a source's covers are kept by. It has the source's revision, and a source
// the lists leave out is at revision 0.
func TestArtOrigin(t *testing.T) {
	t.Parallel()

	listed := NewFollower([]source.Connection{{Key: "subsonic:3", Revision: 2}})

	_, from := listed.ArtFetcher("subsonic:3")
	assert.Equal(t, source.Origin{Key: "subsonic:3", Revision: 2}, from)

	_, from = listed.ArtFetcher(source.RadioKey)
	assert.Equal(t, source.Origin{Key: source.RadioKey, Revision: 0}, from)
}

// TestKeepArt covers the art of a source the lists leave out, such as internet radio's, which is
// kept and then dropped by keeping none.
func TestKeepArt(t *testing.T) {
	t.Parallel()

	listed := NewFollower(nil)
	art := mocks.NewMockArtFetcher(t)

	assert.Nil(t, artOf(listed, source.RadioKey), "no art until it is kept")

	listed.KeepArt(source.RadioKey, art)
	assert.Same(t, art, artOf(listed, source.RadioKey))

	listed.KeepArt(source.RadioKey, nil)
	assert.Nil(t, artOf(listed, source.RadioKey))
}
