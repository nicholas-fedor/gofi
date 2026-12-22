// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// warmingSource is a source that knows which of its items cannot play.
type warmingSource struct {
	plainSource

	// gone names the refs known to be unavailable.
	gone map[string]bool
}

// The warming source warms and knows its unavailable items.
var _ source.Warmer = warmingSource{}

// Warm readies nothing.
//
// Returns:
//   - error: nil.
func (warmingSource) Warm(context.Context, string) error {
	return nil
}

// Unavailable reports whether gone names ref.
//
// Parameters:
//   - ref: the item.
//
// Returns:
//   - bool: whether the item is known to be unavailable.
func (s warmingSource) Unavailable(ref string) bool {
	return s.gone[ref]
}

// TestOpenerUnavailable covers the registry telling the controller which items to pass over. The
// items are one a warming source reports as unavailable, one it can play, one of a source without a
// warmer, and one of no source.
func TestOpenerUnavailable(t *testing.T) {
	t.Parallel()

	reg := source.NewRegistry()
	videos := warmingSource{plainSource: plainSource{}, gone: map[string]bool{"removed": true}}
	reg.Register("youtube", source.Player{Open: videos, Warm: videos})
	reg.Register("local", source.Player{Open: plainSource{}})

	// cases pairs an item with whether it is unavailable.
	cases := []struct {
		name string
		item queue.Item
		want bool
	}{
		{name: "known unavailable", item: queue.Item{Source: "youtube", Ref: "removed"}, want: true},
		{name: "playable", item: queue.Item{Source: "youtube", Ref: "kept"}, want: false},
		{name: "a source that does not warm", item: queue.Item{Source: "local", Ref: "removed"}, want: false},
		{name: "no source", item: queue.Item{Source: "gone", Ref: "removed"}, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, New(reg, nil, nil).Unavailable(&tc.item))
		})
	}
}

// recorder keeps what the opener records of live streams.
type recorder struct {
	// refs are the refs of the items recorded, in order.
	refs []string
	// lives are what their streams said, in order.
	lives []audio.Live
}

// Record keeps the record.
//
// Parameters:
//   - item: the item.
//   - live: what its stream says about itself.
func (r *recorder) Record(_ context.Context, item *queue.Item, live audio.Live) {
	r.refs = append(r.refs, item.Ref)
	r.lives = append(r.lives, live)
}

// TestOpenerLive covers the opener saying an item is live as its source's player does. An item of
// an unknown source is not.
func TestOpenerLive(t *testing.T) {
	t.Parallel()

	reg := source.NewRegistry()
	reg.Register("radio", source.Player{Open: plainSource{}, Live: true})
	reg.Register("plain", source.Player{Open: plainSource{}})

	opener := New(reg, nil, nil)

	assert.True(t, opener.Live(&queue.Item{Source: "radio", Ref: "station"}))
	assert.False(t, opener.Live(&queue.Item{Source: "plain", Ref: "song"}))
	assert.False(t, opener.Live(&queue.Item{Source: "nowhere", Ref: "song"}))
}

// TestOpenerRecordsLive covers a live stream's info recorded as it opens, with its feed on the
// decoder. A stream that says nothing is not recorded, and its decoder has no feed.
func TestOpenerRecordsLive(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		feed := &audio.LiveFeed{Info: audio.Live{Name: "SomaFM: Groove Salad"}}
		reg := source.NewRegistry()
		reg.Register("radio", source.Player{Open: &liveSource{redials: make(chan []byte), first: wavFrom(0, 50), feed: feed}})
		reg.Register("plain", source.Player{Open: plainSource{}})

		rec := &recorder{refs: nil, lives: nil}
		opener := New(reg, nil, rec)

		dec, err := opener.Open(t.Context(), &queue.Item{Source: "radio", Ref: "station"})
		require.NoError(t, err)

		defer func() { _ = dec.Stream.Close() }()

		assert.Same(t, feed, dec.Live)
		assert.Equal(t, []string{"station"}, rec.refs)
		assert.Equal(t, []audio.Live{feed.Info}, rec.lives)

		plain, err := opener.Open(t.Context(), &queue.Item{Source: "plain", Ref: "song"})
		require.NoError(t, err)

		defer func() { _ = plain.Stream.Close() }()

		assert.Nil(t, plain.Live)
		assert.Len(t, rec.refs, 1, "a stream that says nothing is not recorded")
	})
}
