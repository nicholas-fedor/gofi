// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// linker reads what a pasted link names, as [youtube.Source.Link] does.
type linker interface {
	// Link returns the tracks a link names and the index of the one to play first.
	Link(ctx context.Context, raw string) ([]sources.Track, int, error)
}

// youtubeSet is what the YouTube accounts give the TUI.
type youtubeSet struct {
	// paste reads the links remote commands name: the first YouTube source that plays, or the
	// first one the add flow adds while none does.
	paste *linkHolder
	// list holds the sources the TUI lists, in the order of the accounts.
	list []Source
}

// youtubeDeps is what [registerYouTube] builds the YouTube sources with.
type youtubeDeps struct {
	// creds is the secrets store a Google account's client and sign-in are read from, or nil
	// when none was opened.
	creds secrets.Store
	// find looks for yt-dlp, as [ytdlp.FindRunner] does.
	find func() (*ytdlp.Runner, error)
	// http is the HTTP client the sources fetch the audio, the thumbnails and a Google account's
	// library over.
	http *http.Client
}

// youtubeKit is what one YouTube source is built with.
type youtubeKit struct {
	// creds is the secrets store, or nil when none was opened.
	creds secrets.Store
	// runner runs yt-dlp, or is nil when it is not installed.
	runner *ytdlp.Runner
	// missing is why yt-dlp could not be found, or nil.
	missing error
	// http is the HTTP client.
	http *http.Client
}

// youtubeHost is what the sidebar names a YouTube source's host.
const youtubeHost = "youtube.com"

// errNoLinks is the failure to play links while no YouTube source is on.
var errNoLinks = errors.New("no source plays links: turn YouTube on with gofi source add youtube")

// registerYouTube registers a YouTube source for every YouTube account, under the account's
// key, and returns the sources the TUI lists for them. Each source reaches its account as the
// account records: as an anonymous viewer, through browser cookies, or through a Google account,
// whose client and sign-in come from deps.creds. A source whose yt-dlp is not installed, or whose
// sign-in cannot be read, is listed with the reason and registers nothing.
//
// Parameters:
//   - ctx: bounds the query and the credential reads.
//   - db: the database with the accounts.
//   - registry: receives the sources.
//   - deps: the secrets store, how to find yt-dlp, and the HTTP client.
//   - log: the logger for a missing yt-dlp.
//
// Returns:
//   - youtubeSet: the YouTube sources, and the first of them that plays, which plays links.
func registerYouTube(
	ctx context.Context, db *store.Store, registry *sources.Registry, deps *youtubeDeps, log *zerolog.Logger,
) youtubeSet {
	set := youtubeSet{paste: newLinkHolder(nil), list: nil}

	all, err := accounts.List(ctx, db)
	if err != nil {
		log.Warn().Err(err).Msg("YouTube is off")

		return set
	}

	all = slices.DeleteFunc(all, func(acct accounts.Account) bool { return acct.Kind != accounts.KindYouTube })
	if len(all) == 0 {
		return set
	}

	runner, findErr := deps.find()
	if findErr != nil {
		log.Warn().Err(findErr).Msg("YouTube is off")
	}

	kit := youtubeKit{creds: deps.creds, runner: runner, missing: findErr, http: deps.http}

	for i := range all {
		src := youtubeSource(ctx, &all[i], &kit)

		if yt, ok := src.Searcher.(*youtube.Source); ok {
			registry.Register(src.Key, yt)
			set.paste.offer(yt)
		}

		set.list = append(set.list, src)
	}

	return set
}

// youtubeSource returns the source the TUI lists for a YouTube account, named as youtubeName
// names it: one that browses, searches and fetches thumbnails through yt-dlp and reaches the
// account as [youtube.Connect] does, or one that fails every call with the reason, without
// yt-dlp or when the account's sign-in cannot be read, such as a Google account's while no
// secrets store is open. The status follows the reason, so a sign-in that cannot be read asks
// to sign in again.
//
// Parameters:
//   - ctx: bounds a Google account's credential reads.
//   - acct: the account.
//   - kit: the secrets store, yt-dlp or why it is missing, and the HTTP client.
//
// Returns:
//   - Source: the source, keyed by the account's [accounts.Account.Key].
func youtubeSource(ctx context.Context, acct *accounts.Account, kit *youtubeKit) Source {
	src := Source{
		Browser: nil, Lists: nil, Searcher: nil, Art: nil, Err: kit.missing,
		Sorts: []sources.AlbumSort{sources.SortAdded}, Key: acct.Key(), Name: youtubeName(acct.Name),
		Kind: acct.Kind, Host: youtubeHost, Status: StatusUnchecked, InSearch: acct.InSearch, PlaylistsOnly: true,
	}

	if kit.missing != nil {
		down := unavailable{err: kit.missing}

		src.Browser, src.Lists, src.Searcher, src.Status = down, down, down, StatusOffline

		return src
	}

	yt, err := youtube.Connect(ctx, kit.creds, acct, kit.runner, kit.http)
	if err != nil {
		down := unavailable{err: err}

		src.Err, src.Browser, src.Lists, src.Searcher, src.Status = err, down, down, down, statusOf(err)

		return src
	}

	src.Browser, src.Lists, src.Searcher, src.Art = yt, yt, yt, yt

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
	paste := l.paste.current()
	if paste == nil {
		return nil, 0, errNoLinks
	}

	var (
		items []playback.Item
		start int
	)

	for i, raw := range links {
		// The source's error names the link's host alone, so it never repeats a signed URL the
		// user pasted.
		tracks, at, err := paste.Link(ctx, raw)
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
