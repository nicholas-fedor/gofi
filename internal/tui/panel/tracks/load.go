// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// pageMsg delivers one page of a source's tracks, or why it could not be loaded. It is the Tracks
// view's own message, so no other view takes it.
type pageMsg struct {
	list.PageMsg[catalog.Track]
}

// favoriteTracks lists the favorite tracks of one source in the order asked.
type favoriteTracks struct {
	// lister lists the favorites.
	lister view.FavoriteLister
	// articles returns the articles names sort without.
	articles func() catalog.Articles
	// key is the key of the source.
	key string
}

// The favorite tracks list as a source lists its own.
var _ source.TrackBrowser = favoriteTracks{lister: nil, articles: nil, key: ""}

// Update handles the messages of the Tracks view, which are the pages of tracks, Play next, and the
// active source's listing changing behind the view.
//
// The pages arrive whether the view shows or not. Play next has the track under the cursor play
// right after what plays. A changed listing is listed again in place.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
//   - bool: whether the message was the Tracks view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case pageMsg:
		return s.land(&msg), true
	case view.PlayNextMsg:
		return s.enqueue(view.PlayNext), true
	case view.ListingMsg:
		if msg.Why == view.Rescanned {
			s.renew()
		}

		return nil, true
	default:
		return nil, false
	}
}

// Tracks returns one page of the source's favorite tracks in the query's order, either way.
//
// By when they were added, the tracks come by when each was marked a favorite. Disc and track
// numbers are not kept with a favorite, so an album's tracks then come by title.
//
// Parameters:
//   - ctx: bounds the query.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Track]: the tracks, with how many favorite tracks the source has as the
//     total.
//   - error: the failure to list the favorites.
func (b favoriteTracks) Tracks(ctx context.Context, query catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	favs, err := b.lister.From(ctx, favorites.KindTrack, b.key, catalog.ListQuery{Offset: 0, Limit: 0})
	if err != nil {
		return catalog.Page[catalog.Track]{}, fmt.Errorf("list favorite tracks: %w", err)
	}

	dated := catalog.Convert(favs.Items, func(fav *favorites.Favorite) catalog.DatedTrack {
		return catalog.DatedTrack{Added: fav.Added, SortTitle: "", Track: fav.AsTrack(), Unplayable: false}
	})

	return catalog.SortedTracks(dated, query, b.articles()), nil
}

// land takes in a page of tracks, unless it is stale, and asks for the pages still missing.
//
// The outcome of a page that counts sets the source's status.
//
// Once the total of every track the source lists, not that of the favorites alone, is known, it is
// the source's track count.
//
// A source that turns out to list no tracks, such as a plain Subsonic server answering
// [errors.ErrUnsupported], shows the note that says so rather than a failure. Any other failure
// shows where it happened.
//
// Every outcome goes to the lineup, which keeps the source's status.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
func (s *State) land(msg *pageMsg) tea.Cmd {
	ctx, gen := s.rt.Lineup.Generation()
	if !s.list.Land(&msg.PageMsg, gen) {
		return nil
	}

	s.rt.Lineup.Report(msg.Gen, msg.Key, msg.Err)

	switch {
	case errors.Is(msg.Err, errors.ErrUnsupported):
		s.list.Reset(msg.Key, msg.Gen, nil, catalog.Paging{Rows: 0, Local: false})

		return nil
	case msg.Err != nil:
		return nil
	default:
		if total, more := s.list.Length(); !more && !s.favorites {
			s.rt.Lineup.Tallied(msg.Key, total)
		}

		return s.list.Load(ctx, gen)
	}
}
