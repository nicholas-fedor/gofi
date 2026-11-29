// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
)

// Remote keeps the podcasts of the running gofi over its socket, which a private feed's address
// never crosses. Each call that would send one is refused before anything is sent. A name that is
// a feed address with credentials is sent as [private.SafeName] gives it. Each call's failure is one of
// these:
//   - [private.ErrPrivateFeed].
//   - the running gofi's failure, an [*ipc.Error] that is [ipc.CodeInvalidParams] for the
//     caller's mistake.
//   - the connection's failure.
type Remote struct {
	// Client is the connection to the running gofi.
	Client *ipc.Client
}

// Add subscribes the running gofi to a public podcast. It refuses a private feed, which [private.Is]
// tells by its credentials.
//
// Parameters:
//   - ctx: bounds the call, which waits for the running gofi to fetch the feed.
//   - rawURL: the feed's address.
//
// Returns:
//   - Podcast: the podcast's title, author and episode count.
//   - error: [private.ErrPrivateFeed], the call failure, or a [ipc.CodeInvalidParams] error for a feed
//     added already or one that is not a podcast feed.
func (r Remote) Add(ctx context.Context, rawURL string) (Podcast, error) {
	if private.Is(rawURL) {
		return Podcast{}, private.ErrPrivateFeed
	}

	result, err := ipc.Call(ctx, r.Client, addMethod, urlParams{URL: rawURL})
	if err != nil {
		return Podcast{}, err //nolint:wrapcheck // The running gofi says what failed.
	}

	return podcastOf(&result), nil
}

// AddPrivate refuses, since a private feed's address never crosses gofi's socket.
//
// Parameters:
//   - _: the context, which a refusal does not need.
//   - _: the feed's address, which is not sent.
//
// Returns:
//   - Podcast: the zero podcast.
//   - error: [private.ErrPrivateFeed].
func (Remote) AddPrivate(context.Context, string) (Podcast, error) {
	return Podcast{}, private.ErrPrivateFeed
}

// Import adds the feeds of a subscription list to the running gofi. It refuses a list with a
// private feed before sending any of it.
//
// Parameters:
//   - ctx: bounds the call, which waits for the running gofi to fetch the feeds.
//   - feeds: the list's feeds, as [feed.ReadOPMLFile] returns them.
//
// Returns:
//   - Tally: how many were added and left out, and the failures.
//   - error: [private.ErrPrivateFeed], or the call failure.
func (r Remote) Import(ctx context.Context, feeds []feed.Outline) (Tally, error) {
	if slices.ContainsFunc(feeds, func(listed feed.Outline) bool { return private.Is(listed.URL) }) {
		return Tally{}, private.ErrPrivateFeed
	}

	sent := make([]listedFeed, 0, len(feeds))
	for _, listed := range feeds {
		sent = append(sent, listedFeed{Title: listed.Title, URL: listed.URL})
	}

	result, err := ipc.Call(ctx, r.Client, importMethod, importParams{Feeds: sent})
	if err != nil {
		return Tally{}, err //nolint:wrapcheck // The running gofi says what failed.
	}

	tally := Tally{Failed: nil, Added: result.Added, Skipped: result.Skipped}
	for _, failure := range result.Failed {
		tally.Failed = append(tally.Failed, errors.New(failure)) //nolint:err113 // The running gofi's own message.
	}

	return tally, nil
}

// Play replaces the running gofi's queue with an episode and plays it where it stopped.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the podcast's title, part of it, or its feed's address.
//   - episode: the episode, by its number from the newest or its title, or "" for the one to
//     play next.
//
// Returns:
//   - Played: the episode, its podcast and where it resumed.
//   - error: the call failure, or a [ipc.CodeInvalidParams] error for a name nothing matches.
func (r Remote) Play(ctx context.Context, name, episode string) (Played, error) {
	result, err := ipc.Call(ctx, r.Client, playMethod, playParams{Name: private.SafeName(name), Episode: episode})
	if err != nil {
		return Played{}, err //nolint:wrapcheck // The running gofi says what failed.
	}

	return Played{
		Title: result.Title, Podcast: result.Podcast, Resumed: time.Duration(result.ResumedMs) * time.Millisecond,
	}, nil
}

// Refresh has the running gofi fetch its feeds.
//
// Parameters:
//   - ctx: bounds the call, which waits for the running gofi to fetch the feeds.
//   - name: the podcast, or "" for every podcast.
//
// Returns:
//   - []Refreshed: what each refresh did, with its failure.
//   - error: the call failure, or a [ipc.CodeInvalidParams] error for a name nothing matches.
func (r Remote) Refresh(ctx context.Context, name string) ([]Refreshed, error) {
	result, err := ipc.Call(ctx, r.Client, refreshMethod, nameParams{Name: private.SafeName(name)})
	if err != nil {
		return nil, err //nolint:wrapcheck // The running gofi says what failed.
	}

	refreshed := make([]Refreshed, 0, len(result.Podcasts))

	for i := range result.Podcasts {
		got := &result.Podcasts[i]
		entry := Refreshed{Err: nil, Podcast: podcastOf(&got.Podcast), New: got.New, Changed: got.Changed}

		if got.Error != "" {
			entry.Err = errors.New(got.Error) //nolint:err113 // The running gofi's own message.
		}

		refreshed = append(refreshed, entry)
	}

	return refreshed, nil
}

// Remove unsubscribes the running gofi from a podcast, which forgets a private feed's address
// itself.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the podcast's title, part of it, or its feed's address.
//
// Returns:
//   - Podcast: the podcast removed.
//   - error: the call failure, or a [ipc.CodeInvalidParams] error for a name nothing matches.
func (r Remote) Remove(ctx context.Context, name string) (Podcast, error) {
	result, err := ipc.Call(ctx, r.Client, removeMethod, nameParams{Name: private.SafeName(name)})
	if err != nil {
		return Podcast{}, err //nolint:wrapcheck // The running gofi says what failed.
	}

	return podcastOf(&result), nil
}

// podcastOf turns a podcast's wire form into a podcast.
//
// Parameters:
//   - result: the wire form.
//
// Returns:
//   - Podcast: the podcast, with its title, author and episode count.
func podcastOf(result *podcastResult) Podcast {
	return Podcast{
		Added: time.Time{}, Refreshed: time.Time{}, FeedURL: "", Title: result.Title, Author: result.Author,
		ImageURL: "", ETag: "", LastModified: "", ID: 0, Episodes: result.Episodes, Private: false,
	}
}
