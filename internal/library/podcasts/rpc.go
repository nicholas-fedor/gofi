// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Service adds, imports, refreshes and removes the podcasts as the gofi podcast commands ask. It
// is the local [Library] of a command that runs without gofi, or [Remote] through the running
// gofi. [Remote] refuses a private feed, since its address never crosses gofi's socket. Service
// has no mock, since a mock of it would import this package back. The tests use the library
// itself.
//
//mockery:generate: false
type Service interface {
	// Add subscribes to the podcast whose feed is at rawURL.
	Add(ctx context.Context, rawURL string) (Podcast, error)
	// AddPrivate subscribes to the private podcast whose feed is at rawURL.
	AddPrivate(ctx context.Context, rawURL string) (Podcast, error)
	// Import adds the feeds of a subscription list, leaving out the ones added already.
	Import(ctx context.Context, feeds []feed.Outline) (Tally, error)
	// Refresh fetches the feed of the podcast name names, or of every podcast for "".
	Refresh(ctx context.Context, name string) ([]Refreshed, error)
	// Remove unsubscribes from the podcast name names.
	Remove(ctx context.Context, name string) (Podcast, error)
}

// Player plays items in the running gofi, as the playback methods of playback/remote play them.
type Player interface {
	// Play replaces the queue with items and plays them from start. It waits until the entry
	// opens.
	Play(ctx context.Context, items []queue.Item, start int) (playback.State, error)
}

// Played is the episode a play through the running gofi started.
type Played struct {
	// Title is the episode's title.
	Title string
	// Podcast is its podcast's title.
	Podcast string
	// Resumed is where it resumed, or 0 when it started from its start.
	Resumed time.Duration
}

// urlParams names a feed.
type urlParams struct {
	// URL is the feed's address.
	URL string `json:"url"`
}

// nameParams names a podcast.
type nameParams struct {
	// Name is the podcast's title, part of it or its feed's address, or "" for every podcast.
	Name string `json:"name"`
}

// playParams names an episode to play.
type playParams struct {
	// Name names the podcast.
	Name string `json:"name"`
	// Episode names the episode, or is "" for the one to play next.
	Episode string `json:"episode"`
}

// listedFeed is a feed of a subscription list, as the client read it.
type listedFeed struct {
	// Title is the list's title for the feed.
	Title string `json:"title"`
	// URL is the feed's address.
	URL string `json:"url"`
}

// importParams adds the feeds of a subscription list.
type importParams struct {
	// Feeds are the list's feeds, in order. The client reads the list, since the running gofi
	// resolves no path against the client's working directory.
	Feeds []listedFeed `json:"feeds"`
}

// podcastResult describes a podcast a call changed, without its feed's address.
type podcastResult struct {
	// Title is the podcast's title.
	Title string `json:"title"`
	// Author is who makes it, or "".
	Author string `json:"author"`
	// Episodes is how many episodes gofi keeps of it.
	Episodes int `json:"episodes"`
}

// refreshedResult is what refreshing one podcast did.
type refreshedResult struct {
	// Error is why the refresh failed, or "".
	Error string `json:"error,omitempty"`
	// Podcast is the podcast as the refresh left it.
	Podcast podcastResult `json:"podcast"`
	// New is how many episodes the refresh added.
	New int `json:"new"`
	// Changed reports whether the server sent the feed.
	Changed bool `json:"changed"`
}

// refreshResult is what a refresh did to each podcast.
type refreshResult struct {
	// Podcasts are the refreshes, one per podcast.
	Podcasts []refreshedResult `json:"podcasts"`
}

// tallyResult counts what adding the feeds of a subscription list did.
type tallyResult struct {
	// Failed are the failures, each naming its feed without its address's query.
	Failed []string `json:"failed"`
	// Added is how many podcasts were added.
	Added int `json:"added"`
	// Skipped is how many feeds were added already.
	Skipped int `json:"skipped"`
}

// playedResult names the episode a play started.
type playedResult struct {
	// Title is the episode's title.
	Title string `json:"title"`
	// Podcast is its podcast's title.
	Podcast string `json:"podcast"`
	// ResumedMs is where it resumed, in milliseconds, or 0 when it started from its start.
	ResumedMs int64 `json:"resumedMs"`
}

// The podcast methods.
var (
	// addMethod subscribes to a podcast.
	addMethod = ipc.Method[urlParams, podcastResult]{Name: "podcast.add"}
	// importMethod adds the feeds of a subscription list.
	importMethod = ipc.Method[importParams, tallyResult]{Name: "podcast.import"}
	// refreshMethod fetches the feeds.
	refreshMethod = ipc.Method[nameParams, refreshResult]{Name: "podcast.refresh"}
	// removeMethod unsubscribes from a podcast.
	removeMethod = ipc.Method[nameParams, podcastResult]{Name: "podcast.remove"}
	// playMethod replaces the queue with an episode and plays it where it stopped.
	playMethod = ipc.Method[playParams, playedResult]{Name: "podcast.play"}
)

// The library and the running gofi both keep the podcasts.
var (
	_ Service = (*Library)(nil)
	_ Service = Remote{Client: nil}
)

// Serve registers the podcast methods of the running gofi. They keep the podcasts of lib and play
// an episode through player. A private feed's address that arrives is refused with
// [private.ErrPrivateFeed], which does not repeat it. The methods return results without a feed's
// or an episode's address.
//
// Parameters:
//   - srv: the server.
//   - lib: the running gofi's podcasts.
//   - player: plays an episode and waits until it opens.
func Serve(srv *ipc.Server, lib *Library, player Player) {
	ipc.Register(srv, addMethod, func(ctx context.Context, params urlParams) (podcastResult, error) {
		if private.Is(params.URL) {
			return podcastResult{}, private.ErrPrivateFeed
		}

		podcast, err := lib.Add(ctx, params.URL)
		if err != nil {
			return podcastResult{}, ipc.Fail("add podcast", err)
		}

		return resultOf(&podcast), nil
	})
	ipc.Register(srv, importMethod, func(ctx context.Context, params importParams) (tallyResult, error) {
		return importFeeds(ctx, lib, params)
	})
	ipc.Register(srv, refreshMethod, func(ctx context.Context, params nameParams) (refreshResult, error) {
		return refreshFeeds(ctx, lib, params.Name)
	})
	ipc.Register(srv, removeMethod, func(ctx context.Context, params nameParams) (podcastResult, error) {
		podcast, err := lib.Remove(ctx, params.Name)
		if err != nil {
			return podcastResult{}, ipc.Fail("remove podcast", err)
		}

		return resultOf(&podcast), nil
	})
	ipc.Register(srv, playMethod, func(ctx context.Context, params playParams) (playedResult, error) {
		return playEpisode(ctx, lib, player, params)
	})
}

// importFeeds adds the feeds of a subscription list. It refuses a list with a private feed before
// any of it is added.
//
// Parameters:
//   - ctx: cancellation for the fetches.
//   - lib: the running gofi's podcasts.
//   - params: the feeds.
//
// Returns:
//   - tallyResult: how many were added and left out, and the failures.
//   - error: [private.ErrPrivateFeed].
func importFeeds(ctx context.Context, lib *Library, params importParams) (tallyResult, error) {
	feeds := make([]feed.Outline, 0, len(params.Feeds))

	for _, listed := range params.Feeds {
		if private.Is(listed.URL) {
			return tallyResult{}, private.ErrPrivateFeed
		}

		feeds = append(feeds, feed.Outline{Title: listed.Title, URL: listed.URL})
	}

	tally, err := lib.Import(ctx, feeds)
	if err != nil {
		return tallyResult{}, ipc.Fail("import podcasts", err)
	}

	result := tallyResult{Failed: []string{}, Added: tally.Added, Skipped: tally.Skipped}
	for _, failure := range tally.Failed {
		result.Failed = append(result.Failed, failure.Error())
	}

	return result, nil
}

// refreshFeeds fetches the feeds.
//
// Parameters:
//   - ctx: cancellation for the fetches.
//   - lib: the running gofi's podcasts.
//   - name: the podcast, or "" for every podcast.
//
// Returns:
//   - refreshResult: what each refresh did.
//   - error: the lookup failure, a refusal for a name nothing matches.
func refreshFeeds(ctx context.Context, lib *Library, name string) (refreshResult, error) {
	refreshed, err := lib.Refresh(ctx, name)
	if err != nil {
		return refreshResult{}, ipc.Fail("refresh podcasts", err)
	}

	result := refreshResult{Podcasts: make([]refreshedResult, 0, len(refreshed))}

	for i := range refreshed {
		entry := refreshedResult{
			Error: "", Podcast: resultOf(&refreshed[i].Podcast), New: refreshed[i].New, Changed: refreshed[i].Changed,
		}

		if refreshed[i].Err != nil {
			entry.Error = refreshed[i].Err.Error()
		}

		result.Podcasts = append(result.Podcasts, entry)
	}

	return result, nil
}

// playEpisode replaces the queue with an episode and plays it where it stopped. As the controller
// opens the episode, it reads where the episode resumes from the podcasts and opens it at that
// point. One that cannot start partway through plays from its start.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - lib: finds the episode.
//   - player: plays it.
//   - params: the podcast and the episode.
//
// Returns:
//   - playedResult: the episode and where it resumed.
//   - error: the lookup failure, a refusal for a name nothing matches, or the player's failure.
func playEpisode(ctx context.Context, lib *Library, player Player, params playParams) (playedResult, error) {
	podcast, episode, err := lib.pick(ctx, params.Name, params.Episode)
	if err != nil {
		return playedResult{}, ipc.Fail("find episode", err)
	}

	st, err := player.Play(ctx, []queue.Item{episodeItem(&podcast, &episode)}, 0)
	if err != nil {
		return playedResult{}, err //nolint:wrapcheck // The player says what failed.
	}

	return playedResult{
		Title: episode.Title, Podcast: podcast.Title, ResumedMs: resumedAt(&st, &episode).Milliseconds(),
	}, nil
}

// resultOf turns a podcast into its wire form, without its feed's address.
//
// Parameters:
//   - podcast: the podcast.
//
// Returns:
//   - podcastResult: the wire form.
func resultOf(podcast *Podcast) podcastResult {
	return podcastResult{Title: podcast.Title, Author: podcast.Author, Episodes: podcast.Episodes}
}

// resumedAt returns where an episode a play started resumed. It returns the position in the state
// the episode's open ended in, once that position is at or past where the user stopped it. These
// started from their start, which is 0:
//   - an episode never started.
//   - an episode finished.
//   - an episode that cannot start partway through.
//   - an episode another command replaced meanwhile.
//
// Parameters:
//   - st: the state the episode's open ended in.
//   - episode: the episode, with where the user stopped it.
//
// Returns:
//   - [time.Duration]: where it resumed, or 0.
func resumedAt(st *playback.State, episode *Episode) time.Duration {
	idx := st.Index()
	if idx < 0 || episode.Position <= 0 || episode.Finished {
		return 0
	}

	item := st.Queue[idx].Item
	if item.Source != source.PodcastKey || item.Ref != idRef(episode.ID) || st.Position < episode.Position {
		return 0
	}

	return st.Position
}
