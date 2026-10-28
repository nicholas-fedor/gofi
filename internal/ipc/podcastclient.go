// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"errors"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
)

// AddPodcast subscribes the instance to a public podcast. A private feed's address, which
// [podcasts.Private] tells by its credentials, is refused before anything is sent.
//
// Parameters:
//   - ctx: bounds the call, which waits for the instance to fetch the feed.
//   - rawURL: the feed's address.
//
// Returns:
//   - podcasts.Podcast: the podcast's title, author and episode count.
//   - error: [ErrPrivateFeed], the call failure, a [CodeInvalidParams] error for a feed added
//     already or one that is not a podcast feed.
func (c *Client) AddPodcast(ctx context.Context, rawURL string) (podcasts.Podcast, error) {
	if podcasts.Private(rawURL) {
		return podcasts.Podcast{}, ErrPrivateFeed
	}

	var result podcastResult

	err := c.call(ctx, methodPodcastAdd, podcastURLParams{URL: rawURL}, &result)
	if err != nil {
		return podcasts.Podcast{}, err
	}

	return podcastOf(&result), nil
}

// ImportPodcasts adds the feeds of a subscription list to the instance. A list with a private
// feed is refused before anything is sent.
//
// Parameters:
//   - ctx: bounds the call, which waits for the instance to fetch the feeds.
//   - feeds: the list's feeds, as [feed.ReadOPML] returns them.
//
// Returns:
//   - podcasts.Tally: how many were added and left out, and the failures.
//   - error: [ErrPrivateFeed], or the call failure.
func (c *Client) ImportPodcasts(ctx context.Context, feeds []feed.Outline) (podcasts.Tally, error) {
	sent := make([]podcastFeed, 0, len(feeds))

	for _, listed := range feeds {
		if podcasts.Private(listed.URL) {
			return podcasts.Tally{}, ErrPrivateFeed
		}

		sent = append(sent, podcastFeed{Title: listed.Title, URL: listed.URL})
	}

	var result podcastTallyResult

	err := c.call(ctx, methodPodcastImport, podcastImportParams{Feeds: sent}, &result)
	if err != nil {
		return podcasts.Tally{}, err
	}

	tally := podcasts.Tally{Failed: nil, Added: result.Added, Skipped: result.Skipped}
	for _, failure := range result.Failed {
		tally.Failed = append(tally.Failed, errors.New(failure)) //nolint:err113 // The instance's own message.
	}

	return tally, nil
}

// PlayPodcast replaces the instance's queue with an episode and plays it where it stopped. A
// name that is a feed address with credentials is sent as [podcasts.SafeName] gives it.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the podcast's title, part of it, or its feed's address.
//   - episode: the episode, by its number from the newest or its title, or "" for the one to
//     play next.
//
// Returns:
//   - string: the episode's title.
//   - string: the podcast's title.
//   - [time.Duration]: where it resumed, or 0 from its start.
//   - error: the call failure, a [CodeInvalidParams] error for a name nothing matches.
//
//nolint:nonamedreturns // Same-type returns need names.
func (c *Client) PlayPodcast(
	ctx context.Context, name, episode string,
) (title, podcast string, resumed time.Duration, err error) {
	var result playedResult

	err = c.call(ctx, methodPodcastPlay, podcastPlayParams{Name: podcasts.SafeName(name), Episode: episode}, &result)
	if err != nil {
		return "", "", 0, err
	}

	return result.Title, result.Podcast, time.Duration(result.ResumedMs) * time.Millisecond, nil
}

// RefreshPodcasts fetches the feeds of the instance's podcasts. A name that is a feed address
// with credentials is sent as [podcasts.SafeName] gives it.
//
// Parameters:
//   - ctx: bounds the call, which waits for the instance to fetch the feeds.
//   - name: the podcast, or "" for every podcast.
//
// Returns:
//   - []podcasts.Refreshed: what each refresh did, with its failure.
//   - error: the call failure, a [CodeInvalidParams] error for a name nothing matches.
func (c *Client) RefreshPodcasts(ctx context.Context, name string) ([]podcasts.Refreshed, error) {
	var result refreshResult

	err := c.call(ctx, methodPodcastRefresh, podcastNameParams{Name: podcasts.SafeName(name)}, &result)
	if err != nil {
		return nil, err
	}

	refreshed := make([]podcasts.Refreshed, 0, len(result.Podcasts))

	for i := range result.Podcasts {
		got := &result.Podcasts[i]
		entry := podcasts.Refreshed{Err: nil, Podcast: podcastOf(&got.Podcast), New: got.New, Changed: got.Changed}

		if got.Error != "" {
			entry.Err = errors.New(got.Error) //nolint:err113 // The instance's own message.
		}

		refreshed = append(refreshed, entry)
	}

	return refreshed, nil
}

// RemovePodcast unsubscribes the instance from a podcast. A name that is a feed address with
// credentials is sent as [podcasts.SafeName] gives it.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the podcast's title, part of it, or its feed's address.
//
// Returns:
//   - podcasts.Podcast: the podcast removed.
//   - error: the call failure, a [CodeInvalidParams] error for a name nothing matches.
func (c *Client) RemovePodcast(ctx context.Context, name string) (podcasts.Podcast, error) {
	var result podcastResult

	err := c.call(ctx, methodPodcastRemove, podcastNameParams{Name: podcasts.SafeName(name)}, &result)
	if err != nil {
		return podcasts.Podcast{}, err
	}

	return podcastOf(&result), nil
}

// podcastOf turns a podcast's wire form into a podcast.
//
// Parameters:
//   - result: the wire form.
//
// Returns:
//   - podcasts.Podcast: the podcast, with its title, author and episode count.
func podcastOf(result *podcastResult) podcasts.Podcast {
	return podcasts.Podcast{
		Added: time.Time{}, Refreshed: time.Time{}, FeedURL: "", Title: result.Title, Author: result.Author,
		ImageURL: "", ETag: "", LastModified: "", ID: 0, Episodes: result.Episodes, Private: false,
	}
}
