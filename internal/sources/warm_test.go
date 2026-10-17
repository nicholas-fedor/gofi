// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// warmingSource is a source that knows which of its items cannot play, as the YouTube source
// knows a removed video.
type warmingSource struct {
	plainSource

	// gone names the refs known to be unavailable.
	gone map[string]bool
}

// The warming source warms and knows its unavailable items.
var _ Warmer = warmingSource{}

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

// TestRegistryUnavailable covers the registry telling the controller which items to pass over:
// an item a warming source knows is unavailable, one it can play, an item of a source that
// knows nothing of its items, and one of no source.
func TestRegistryUnavailable(t *testing.T) {
	t.Parallel()

	reg := NewRegistry()
	reg.Register("youtube", warmingSource{plainSource: plainSource{}, gone: map[string]bool{"removed": true}})
	reg.Register("local", plainSource{})

	// cases pairs an item with whether it is unavailable.
	cases := []struct {
		name string
		item playback.Item
		want bool
	}{
		{name: "known unavailable", item: playback.Item{Source: "youtube", Ref: "removed"}, want: true},
		{name: "playable", item: playback.Item{Source: "youtube", Ref: "kept"}, want: false},
		{name: "a source that does not warm", item: playback.Item{Source: "local", Ref: "removed"}, want: false},
		{name: "no source", item: playback.Item{Source: "gone", Ref: "removed"}, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, reg.Unavailable(&tc.item))
		})
	}
}
