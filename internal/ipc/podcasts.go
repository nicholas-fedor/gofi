// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// PodcastKeeper adds, refreshes and removes the podcasts of the instance, and finds the episode
// a play names. Nothing it returns holds a feed's or an episode's address.
type PodcastKeeper interface {
	// Add subscribes to the podcast whose feed is at rawURL.
	Add(ctx context.Context, rawURL string) (podcasts.Podcast, error)
	// Import adds the feeds of a subscription list, leaving out the ones added already.
	Import(ctx context.Context, feeds []podcasts.Outline) podcasts.Tally
	// Pick returns the podcast name names and its episode episode names, or the one to play next.
	Pick(ctx context.Context, name, episode string) (podcasts.Podcast, podcasts.Episode, error)
	// Refresh fetches the feed of the podcast name names, or of every podcast for "".
	Refresh(ctx context.Context, name string) ([]podcasts.Refreshed, error)
	// Remove unsubscribes from the podcast name names.
	Remove(ctx context.Context, name string) (podcasts.Podcast, error)
}

// podcastURLParams names a feed.
type podcastURLParams struct {
	// URL is the feed's address.
	URL string `json:"url"`
}

// podcastNameParams names a podcast.
type podcastNameParams struct {
	// Name is the podcast's title, part of it or its feed's address, or "" for every podcast.
	Name string `json:"name"`
}

// podcastPlayParams names an episode to play.
type podcastPlayParams struct {
	// Name names the podcast.
	Name string `json:"name"`
	// Episode names the episode, or is "" for the one to play next.
	Episode string `json:"episode"`
}

// podcastFeed is a feed of a subscription list, as the client read it.
type podcastFeed struct {
	// Title is the list's title for the feed.
	Title string `json:"title"`
	// URL is the feed's address.
	URL string `json:"url"`
}

// podcastImportParams adds the feeds of a subscription list.
type podcastImportParams struct {
	// Feeds are the list's feeds, in order. The client reads the list, since the instance
	// resolves no path against the client's working directory.
	Feeds []podcastFeed `json:"feeds"`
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

// podcastTallyResult counts what adding the feeds of a subscription list did.
type podcastTallyResult struct {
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

// Podcast method names.
const (
	// methodPodcastAdd subscribes to a podcast.
	methodPodcastAdd = "podcast.add"
	// methodPodcastImport adds the feeds of a subscription list.
	methodPodcastImport = "podcast.import"
	// methodPodcastRefresh fetches the feeds.
	methodPodcastRefresh = "podcast.refresh"
	// methodPodcastRemove unsubscribes from a podcast.
	methodPodcastRemove = "podcast.remove"
	// methodPodcastPlay replaces the queue with an episode and plays it where it stopped.
	methodPodcastPlay = "podcast.play"
)

// podcastRefusals are the podcast failures that are the client's mistake.
var podcastRefusals = []error{
	podcasts.ErrExists, podcasts.ErrNoPodcast, podcasts.ErrNoEpisode, podcasts.ErrAmbiguous, podcasts.ErrBadURL,
	podcasts.ErrNotFeed, podcasts.ErrFeedRefused, podcasts.ErrNoFeeds,
}

// ErrPrivateFeed is the refusal of a private feed, whose address carries credentials, which never
// cross the socket. The client refuses to send one, and the server refuses one that arrives,
// without repeating it. Such a feed is added by a command of its own while gofi is closed.
var ErrPrivateFeed = errors.New("private feeds are not added through the running gofi: quit it first")

// The library keeps the instance's podcasts.
var _ PodcastKeeper = (*podcasts.Library)(nil)

// UsePodcasts adds the podcast methods, whose changes keeper makes. Call it before Serve.
//
// Parameters:
//   - keeper: the instance's podcasts.
func (s *Server) UsePodcasts(keeper PodcastKeeper) {
	maps.Copy(s.methods, s.podcastHandlers(keeper))
}

// podcastHandlers returns the handlers of the podcast methods.
//
// Parameters:
//   - keeper: the instance's podcasts.
//
// Returns:
//   - map[string]handler: the handlers by method name.
func (s *Server) podcastHandlers(keeper PodcastKeeper) map[string]handler {
	return map[string]handler{
		methodPodcastAdd: withResult(func(ctx context.Context, params podcastURLParams) (podcastResult, error) {
			if podcasts.Private(params.URL) {
				return podcastResult{}, privateRefusal()
			}

			podcast, err := keeper.Add(ctx, params.URL)
			if err != nil {
				return podcastResult{}, podcastError("add podcast", err)
			}

			return resultOf(&podcast), nil
		}),
		methodPodcastImport: withResult(
			func(ctx context.Context, params podcastImportParams) (podcastTallyResult, error) {
				for _, feed := range params.Feeds {
					if podcasts.Private(feed.URL) {
						return podcastTallyResult{}, privateRefusal()
					}
				}

				return importPodcasts(ctx, keeper, params), nil
			},
		),
		methodPodcastRefresh: withResult(func(ctx context.Context, params podcastNameParams) (refreshResult, error) {
			return refreshPodcasts(ctx, keeper, params.Name)
		}),
		methodPodcastRemove: withResult(func(ctx context.Context, params podcastNameParams) (podcastResult, error) {
			podcast, err := keeper.Remove(ctx, params.Name)
			if err != nil {
				return podcastResult{}, podcastError("remove podcast", err)
			}

			return resultOf(&podcast), nil
		}),
		methodPodcastPlay: withResult(func(ctx context.Context, params podcastPlayParams) (playedResult, error) {
			return s.playEpisode(ctx, keeper, params)
		}),
	}
}

// playEpisode replaces the queue with an episode and plays it where it stopped. The controller
// asks the podcasts where the episode resumes as it opens it, so the episode opens at that
// point, and one that cannot start partway through plays from its start.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - keeper: finds the episode.
//   - params: the podcast and the episode.
//
// Returns:
//   - playedResult: the episode and where it resumed.
//   - error: the lookup or controller failure, or why the episode did not open.
func (s *Server) playEpisode(
	ctx context.Context, keeper PodcastKeeper, params podcastPlayParams,
) (playedResult, error) {
	podcast, episode, err := keeper.Pick(ctx, params.Name, params.Episode)
	if err != nil {
		return playedResult{}, podcastError("find episode", err)
	}

	st, err := s.playOutcome(ctx, []playback.Item{podcasts.Item(&podcast, &episode)}, 0)
	if err != nil {
		return playedResult{}, err
	}

	return playedResult{
		Title: episode.Title, Podcast: podcast.Title, ResumedMs: resumedAt(&st, &episode).Milliseconds(),
	}, nil
}

// importPodcasts adds the feeds of a subscription list.
//
// Parameters:
//   - ctx: cancellation for the fetches.
//   - keeper: the instance's podcasts.
//   - params: the feeds.
//
// Returns:
//   - podcastTallyResult: how many were added and left out, and the failures.
func importPodcasts(ctx context.Context, keeper PodcastKeeper, params podcastImportParams) podcastTallyResult {
	feeds := make([]podcasts.Outline, 0, len(params.Feeds))
	for _, feed := range params.Feeds {
		feeds = append(feeds, podcasts.Outline{Title: feed.Title, URL: feed.URL})
	}

	tally := keeper.Import(ctx, feeds)
	result := podcastTallyResult{Failed: []string{}, Added: tally.Added, Skipped: tally.Skipped}

	for _, failure := range tally.Failed {
		result.Failed = append(result.Failed, failure.Error())
	}

	return result
}

// refreshPodcasts fetches the feeds.
//
// Parameters:
//   - ctx: cancellation for the fetches.
//   - keeper: the instance's podcasts.
//   - name: the podcast, or "" for every podcast.
//
// Returns:
//   - refreshResult: what each refresh did.
//   - error: the lookup failure.
func refreshPodcasts(ctx context.Context, keeper PodcastKeeper, name string) (refreshResult, error) {
	refreshed, err := keeper.Refresh(ctx, name)
	if err != nil {
		return refreshResult{}, podcastError("refresh podcasts", err)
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

// podcastError turns a podcast failure into its wire form: a name nothing matches, a feed added
// already or one that is not a podcast's is the client's mistake, and anything else failed in
// the instance.
//
// Parameters:
//   - action: what the call was doing.
//   - err: the failure.
//
// Returns:
//   - error: a [CodeInvalidParams] error with the failure's own message, or the wrapped failure.
func podcastError(action string, err error) error {
	for _, refusal := range podcastRefusals {
		if errors.Is(err, refusal) {
			return &Error{Message: err.Error(), Code: CodeInvalidParams}
		}
	}

	return fmt.Errorf("%s: %w", action, err)
}

// privateRefusal returns the refusal of a private feed that reached the socket.
//
// Returns:
//   - error: a [CodeInvalidParams] error saying [ErrPrivateFeed], without the address.
func privateRefusal() error {
	return &Error{Message: ErrPrivateFeed.Error(), Code: CodeInvalidParams}
}

// resultOf turns a podcast into its wire form, without its feed's address.
//
// Parameters:
//   - podcast: the podcast.
//
// Returns:
//   - podcastResult: the wire form.
func resultOf(podcast *podcasts.Podcast) podcastResult {
	return podcastResult{Title: podcast.Title, Author: podcast.Author, Episodes: podcast.Episodes}
}

// resumedAt returns where an episode a play started resumed: where the state its open ended in
// shows it, once that is at or past where the user stopped it. An episode never started, one
// finished, one that cannot start partway through, and one another command replaced meanwhile
// started from their start, which is 0.
//
// Parameters:
//   - st: the state the episode's open ended in.
//   - episode: the episode, with where the user stopped it.
//
// Returns:
//   - [time.Duration]: where it resumed, or 0.
func resumedAt(st *playback.State, episode *podcasts.Episode) time.Duration {
	idx := st.Index()
	if idx < 0 || episode.Position <= 0 || episode.Finished {
		return 0
	}

	item := st.Queue[idx].Item
	if item.Source != sources.PodcastKey || item.Ref != podcasts.Ref(episode.ID) || st.Position < episode.Position {
		return 0
	}

	return st.Position
}
