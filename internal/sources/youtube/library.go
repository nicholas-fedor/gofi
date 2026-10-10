// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// library remembers the account's last listing of playlists, read for its first page, so the
// later pages of a listing come from the same one, and which of its playlists the Data API
// lists.
type library struct {
	// api holds the refs of a Google account's last listing, whose videos the Data API reads.
	api map[string]bool
	// channel is the channel name a Google account's last listing read, or "".
	channel string
	// listed is the last listing, or nil before one.
	listed []sources.Playlist
	// mu guards every field.
	mu sync.Mutex
	// read reports whether a Google account's listing read the channel.
	read bool
}

// The playlists every signed-in account has, which a listing of its playlists starts with.
const (
	// LikedMusic is the ID of the songs the user liked in YouTube Music.
	LikedMusic = "LM"
	// LikedVideos is the ID of the videos the user liked on YouTube.
	LikedVideos = "LL"
	// likedMusicTitle is what the listing calls LikedMusic.
	likedMusicTitle = "Liked Music"
	// likedVideosTitle is what the listing calls LikedVideos.
	likedVideosTitle = "Liked Videos"
	// browsePrefix starts the IDs YouTube's listing of the user's playlists may give, VLPL… for
	// PL….
	browsePrefix = "VL"
	// libraryLimit is the most playlists, and the most videos of a playlist, a listing reads.
	libraryLimit = 1000
)

var (
	// ErrBadListQuery is returned for a page of playlists that starts before the first or holds
	// none.
	ErrBadListQuery = errors.New("a page of playlists starts at 0 or later and holds 1 or more")
	// hiddenTitles are the titles the Data API gives a video of a playlist that no one can play.
	hiddenTitles = []string{"Private video", "Deleted video"}
)

// Playlists returns one page of the playlists of the account: Liked Music and Liked Videos
// first, as YouTube Music and cliamp list them, then the playlists the user made or saved, in
// the order YouTube lists them. The first page reads the listing afresh, and the later pages
// read the same listing. A source with no account lists none.
//
// Parameters:
//   - ctx: bounds the run or the calls.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Playlist]: the playlists, with the listing's full count.
//   - error: [ErrBadListQuery], or the listing's failure, which matches [remote.ErrSignIn] when
//     signing in again fixes it.
func (s *Source) Playlists(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Playlist], error) {
	if query.Offset < 0 || query.Limit < 1 {
		return sources.Page[sources.Playlist]{}, fmt.Errorf("%w: offset %d, limit %d", ErrBadListQuery,
			query.Offset, query.Limit)
	}

	if s.login.Mode == ModeNone {
		return sources.Page[sources.Playlist]{Items: nil, Total: 0}, nil
	}

	listed := s.keptListing
	if query.Offset == 0 {
		listed = s.listing
	}

	all, err := listed(ctx)
	if err != nil {
		return sources.Page[sources.Playlist]{}, err
	}

	from := min(query.Offset, len(all))
	to := min(from+query.Limit, len(all))

	return sources.Page[sources.Playlist]{Items: slices.Clone(all[from:to]), Total: len(all)}, nil
}

// PlaylistTracks lists the videos of a playlist, a mix or a YouTube Music album, up to its first
// thousand: through the Data API for a Google account's own and liked playlists, and through
// yt-dlp for the rest, with the user's browser cookies in cookies mode.
//
// Parameters:
//   - ctx: bounds the run or the calls.
//   - playlist: the playlist ID.
//
// Returns:
//   - []sources.Track: the playable videos, in playlist order.
//   - error: [ErrBadRef], or the listing's failure, which matches [remote.ErrSignIn] when
//     signing in again fixes it.
func (s *Source) PlaylistTracks(ctx context.Context, playlist string) ([]sources.Track, error) {
	if s.session != nil && (playlist == LikedMusic || playlist == LikedVideos || s.library.byAPI(playlist)) {
		return s.googleTracks(ctx, playlist)
	}

	page, err := playlistPage(playlist)
	if err != nil {
		return nil, err
	}

	listing, err := s.list(ctx, s.args.playlist(page))
	if err != nil {
		return nil, fmt.Errorf("list playlist %s: %w", playlist, err)
	}

	return listing.tracks(s.key, s.locked()), nil
}

// keptListing returns the account's listing of playlists read last, or reads one when none was
// read yet.
//
// Parameters:
//   - ctx: bounds the run or the calls of a new listing.
//
// Returns:
//   - []sources.Playlist: the listing, which the caller does not change.
//   - error: as [Source.listing] returns.
func (s *Source) keptListing(ctx context.Context) ([]sources.Playlist, error) {
	if kept, ok := s.library.kept(); ok {
		return kept, nil
	}

	return s.listing(ctx)
}

// listing reads the account's whole listing of playlists afresh, and keeps it for the later
// pages.
//
// Parameters:
//   - ctx: bounds the run or the calls.
//
// Returns:
//   - []sources.Playlist: the listing, which the caller does not change.
//   - error: the listing's failure, which matches [remote.ErrSignIn] when signing in again fixes
//     it.
func (s *Source) listing(ctx context.Context) ([]sources.Playlist, error) {
	var (
		all []sources.Playlist
		err error
	)

	switch s.login.Mode {
	case ModeCookies:
		all, err = s.feedPlaylists(ctx)
	case ModeGoogle:
		all, err = s.googlePlaylists(ctx)
	case ModeNone:
		return nil, nil
	default:
		return nil, ErrBadLogin
	}

	if err != nil {
		return nil, signedOut(err)
	}

	api := map[string]bool{}

	if s.session != nil {
		for i := range all {
			api[all[i].Ref] = true
		}
	}

	s.library.keep(all, api)

	return all, nil
}

// feedPlaylists reads the playlists of the user's YouTube session through yt-dlp: Liked Music
// and Liked Videos, with the sizes the listing gives them, then the rest.
//
// Parameters:
//   - ctx: bounds the run.
//
// Returns:
//   - []sources.Playlist: the playlists.
//   - error: the run's failure.
func (s *Source) feedPlaylists(ctx context.Context) ([]sources.Playlist, error) {
	listing, err := s.list(ctx, s.args.feed())
	if err != nil {
		return nil, fmt.Errorf("list your playlists: %w", err)
	}

	liked := []sources.Playlist{s.liked(LikedMusic, ""), s.liked(LikedVideos, "")}
	found := make([]sources.Playlist, 0, len(listing.Entries))
	seen := map[string]bool{}

	for i := range listing.Entries {
		item := &listing.Entries[i]

		id, ok := item.feedID()
		if !ok || seen[id] {
			continue
		}

		seen[id] = true
		s.thumbs.keep(id, item.Thumbnails)

		playlist := item.playlist(s.key)

		playlist.Ref, playlist.Title = id, firstOf(playlist.Title, id)

		if at := slices.IndexFunc(liked, func(one sources.Playlist) bool { return one.Ref == id }); at >= 0 {
			liked[at].Count, liked[at].Owner = playlist.Count, playlist.Owner

			continue
		}

		found = append(found, playlist)
	}

	return slices.Concat(liked, found), nil
}

// liked returns one of the playlists every signed-in account has.
//
// Parameters:
//   - id: [LikedMusic] or [LikedVideos].
//   - owner: the account's name, or "".
//
// Returns:
//   - sources.Playlist: the playlist, of unknown size.
func (s *Source) liked(id, owner string) sources.Playlist {
	title := likedVideosTitle
	if id == LikedMusic {
		title = likedMusicTitle
	}

	return sources.Playlist{Source: s.key, Ref: id, Title: title, Owner: owner, Count: 0, Duration: 0}
}

// byAPI reports whether a Google account's last listing named a playlist, whose videos the Data
// API then reads.
//
// Parameters:
//   - ref: the playlist ID.
//
// Returns:
//   - bool: whether the listing named it.
func (l *library) byAPI(ref string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.api[ref]
}

// channelName returns the channel name a Google account's last listing read.
//
// Returns:
//   - string: the name, or "" for an account without a channel.
//   - bool: whether a listing read it.
func (l *library) channelName() (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.channel, l.read
}

// keep remembers a listing.
//
// Parameters:
//   - all: the listing.
//   - api: the refs of the playlists whose videos the Data API reads, empty for a listing that
//     came from yt-dlp.
func (l *library) keep(all []sources.Playlist, api map[string]bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.listed, l.api = all, api
}

// kept returns the listing read last.
//
// Returns:
//   - []sources.Playlist: the listing.
//   - bool: whether one was read.
func (l *library) kept() ([]sources.Playlist, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.listed, l.listed != nil
}

// setChannel remembers the channel name a Google account's listing read.
//
// Parameters:
//   - name: the name, or "".
func (l *library) setChannel(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.channel, l.read = name, true
}

// newLibrary returns a library that has read no listing.
//
// Returns:
//   - *library: the library.
func newLibrary() *library {
	return &library{listed: nil, api: map[string]bool{}, channel: "", mu: sync.Mutex{}, read: false}
}

// feedID returns the ID of a playlist in the listing of the user's playlists, which may name it
// in its link alone, or with the VL prefix of its browse page.
//
// Returns:
//   - string: the playlist ID, such as PL… or LM.
//   - bool: whether the entry is a playlist.
func (e *entry) feedID() (string, bool) {
	if e.IEKey != "" && e.IEKey != extractorTab {
		return "", false
	}

	id := e.ID

	parsed, err := url.Parse(e.URL)
	if err == nil && parsed.Query().Get("list") != "" {
		id = parsed.Query().Get("list")
	}

	if len(id) > len(browsePrefix) {
		id = strings.TrimPrefix(id, browsePrefix)
	}

	return id, playlistID.MatchString(id) && !videoID.MatchString(id)
}
