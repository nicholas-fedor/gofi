// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Shareable returns the feeds a subscription list holds by default: the public ones. A private
// feed's address is either in the secrets store or still carries its credentials, so the list
// leaves it out.
//
// Parameters:
//   - all: the podcasts.
//
// Returns:
//   - []feed.Outline: the public podcasts' feeds, in the order of all.
//   - int: how many private ones were left out.
func Shareable(all []Podcast) ([]feed.Outline, int) {
	public := make([]feed.Outline, 0, len(all))

	for i := range all {
		if !all[i].Private && !private.Is(all[i].FeedURL) {
			public = append(public, feed.Outline{Title: all[i].Title, URL: all[i].FeedURL})
		}
	}

	return public, len(all) - len(public)
}

// Revealed returns the feeds of the podcasts with each private feed's full address from the
// secrets store. It serves a subscription list the user asks to hold those addresses.
//
// Parameters:
//   - ctx: bounds the store's calls.
//   - creds: the secrets store.
//   - all: the podcasts.
//
// Returns:
//   - []feed.Outline: the feeds, in the order of all.
//   - error: the store failure, which names the podcast by title.
func Revealed(ctx context.Context, creds secrets.Store, all []Podcast) ([]feed.Outline, error) {
	revealed := make([]feed.Outline, 0, len(all))

	for i := range all {
		address := all[i].FeedURL

		if all[i].Private {
			full, err := creds.Get(ctx, private.FeedItem(all[i].ID))
			if err != nil {
				return nil, fmt.Errorf("read the feed's address of %s: %w", all[i].Title, err)
			}

			address = full.Reveal()
		}

		revealed = append(revealed, feed.Outline{Title: all[i].Title, URL: address})
	}

	return revealed, nil
}
