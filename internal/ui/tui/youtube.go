// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// linker reads what a pasted link names, as [youtube.Source.Link] does.
type linker interface {
	// Link returns the tracks a link names and the index of the one to play first.
	Link(ctx context.Context, raw string) ([]sources.Track, int, error)
}

// youtubeSet is what the YouTube accounts give the TUI.
type youtubeSet struct {
	// paste reads the links remote commands name: the first YouTube source, or nil when none
	// plays.
	paste linker
	// list holds the sources the TUI lists, in the order of the accounts.
	list []Source
}

// youtubeHost is what the sidebar names a YouTube source's host.
const youtubeHost = "youtube.com"

// errNoLinks is the failure to play links while no YouTube source is on.
var errNoLinks = errors.New("no source plays links: turn YouTube on with gofi source add youtube")

// newRegistry returns a registry of the sources that keep no credentials: the local files and
// internet radio, as localRegistry registers them, and every YouTube account's source.
//
// Parameters:
//   - ctx: bounds the query of the accounts.
//   - db: the database with the accounts.
//   - titles: receives the stations' titles.
//   - streams: receives what the stations say about their streams.
//   - log: the logger for a missing yt-dlp.
//
// Returns:
//   - *sources.Registry: the registry, which takes the remote sources next.
//   - youtubeSet: the YouTube sources the TUI lists, and the one that plays links.
func newRegistry(
	ctx context.Context, db *store.Store, titles *radio.Titles, streams *radio.Streams, log *zerolog.Logger,
) (*sources.Registry, youtubeSet) {
	registry := localRegistry(titles, streams)

	return registry, registerYouTube(ctx, db, registry, log)
}

// registerYouTube registers a YouTube source for every YouTube account, under the account's
// key, and returns the sources the TUI lists for them. A source whose yt-dlp is not installed is
// listed with the reason and registers nothing. YouTube sources keep no credentials, so the
// secrets store is never opened for them.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database with the accounts.
//   - registry: receives the sources.
//   - log: the logger for a missing yt-dlp.
//
// Returns:
//   - youtubeSet: the YouTube sources, and the first of them, which plays links.
func registerYouTube(ctx context.Context, db *store.Store, registry *sources.Registry, log *zerolog.Logger) youtubeSet {
	set := youtubeSet{paste: nil, list: nil}

	all, err := accounts.List(ctx, db)
	if err != nil {
		log.Warn().Err(err).Msg("YouTube is off")

		return set
	}

	all = slices.DeleteFunc(all, func(acct accounts.Account) bool { return acct.Kind != accounts.KindYouTube })
	if len(all) == 0 {
		return set
	}

	runner, findErr := youtube.FindRunner()
	if findErr != nil {
		log.Warn().Err(findErr).Msg("YouTube is off")
	}

	for i := range all {
		src := youtubeSource(&all[i], runner, findErr)

		if yt, ok := src.Searcher.(*youtube.Source); ok {
			registry.Register(src.Key, yt)

			if set.paste == nil {
				set.paste = yt
			}
		}

		set.list = append(set.list, src)
	}

	return set
}

// youtubeSource returns the source the TUI lists for a YouTube account, named as youtubeName
// names it: one that browses, searches and fetches thumbnails through yt-dlp, or, without
// yt-dlp, one that fails every call with the reason.
//
// Parameters:
//   - acct: the account.
//   - runner: yt-dlp, or nil when it is not installed.
//   - missing: why yt-dlp could not be found, or nil.
//
// Returns:
//   - Source: the source, keyed by the account's [remote.Key].
func youtubeSource(acct *accounts.Account, runner *youtube.Runner, missing error) Source {
	src := Source{
		Browser: nil, Searcher: nil, Art: nil, Err: missing, Sorts: []sources.AlbumSort{sources.SortAdded},
		Key: remote.Key(acct), Name: youtubeName(acct.Name), Kind: acct.Kind, Host: youtubeHost,
		Status: StatusUnchecked, InSearch: acct.InSearch,
	}

	if missing != nil {
		down := unavailable{err: missing}

		src.Browser, src.Searcher, src.Status = down, down, StatusOffline

		return src
	}

	yt := youtube.New(runner, httpx.NewClient(), src.Key)

	src.Browser, src.Searcher, src.Art = yt, yt, yt

	return src
}

// withServices adds sources such as YouTube to the lineup [connectSources] returns, among the
// servers in their order: the local files first, then the rest by name, ignoring case.
//
// Parameters:
//   - lineup: the local files, then the servers.
//   - more: the sources to add.
//
// Returns:
//   - []Source: the lineup with them.
func withServices(lineup, more []Source) []Source {
	if len(more) == 0 || len(lineup) == 0 {
		return append(lineup, more...)
	}

	rest := append(slices.Clone(lineup[1:]), more...)
	slices.SortFunc(rest, compareServers)

	return append(lineup[:1:1], rest...)
}

// Links returns the queue items the links name, from the YouTube source that plays links.
//
// Parameters:
//   - ctx: bounds the runs of yt-dlp.
//   - links: the links, in order.
//
// Returns:
//   - []playback.Item: the items, in order.
//   - int: the index of the one to play first, the start the first link names.
//   - error: errNoLinks while no YouTube source is on, or the first link's failure.
func (l storeLibrary) Links(ctx context.Context, links []string) ([]playback.Item, int, error) {
	if l.paste == nil {
		return nil, 0, errNoLinks
	}

	var (
		items []playback.Item
		start int
	)

	for i, raw := range links {
		// The source's error names the link's host alone, so it never repeats a signed URL the
		// user pasted.
		tracks, at, err := l.paste.Link(ctx, raw)
		if err != nil {
			return nil, 0, fmt.Errorf("link %d: %w", i+1, err)
		}

		if i == 0 {
			start = at
		}

		for j := range tracks {
			items = append(items, tracks[j].Item())
		}
	}

	return items, start, nil
}
