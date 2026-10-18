// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	youtubedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/youtube"
)

// youtubeManager checks yt-dlp for the YouTube dialogs, finds the browsers their picker offers,
// adds the YouTube sources they ask for, signs in to a source's Google account again, and edits a
// source, handing back the connection of each source it adds or changes, as [youtube.Manager]
// does.
type youtubeManager interface {
	youtubedialog.Adder[youtube.Connection]
	youtubedialog.Editor[youtube.Connection]
}

// youtubeAdmin hands the YouTube dialogs the sources the TUI lists, from the connections the
// YouTube manager makes as it adds, signs in to again and edits the YouTube sources.
type youtubeAdmin struct {
	youtubeManager
}

// youtubeHost is what the sidebar names a YouTube source's host.
const youtubeHost = "youtube.com"

// The manager makes the connections, and the adapter serves the YouTube dialogs.
var (
	_ youtubeManager = (*youtube.Manager)(nil)
	_ youtubeAdder   = youtubeAdmin{youtubeManager: nil}
)

// AddYouTube adds a YouTube source with no account, as [youtube.Manager.AddYouTube] does.
//
// Parameters:
//   - ctx: bounds the writes.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the add's failure.
func (a youtubeAdmin) AddYouTube(ctx context.Context) (Source, error) {
	return listedYouTube(a.youtubeManager.AddYouTube(ctx))
}

// AddYouTubeCookies adds a YouTube source whose yt-dlp reads a browser's YouTube session, as
// [youtube.Manager.AddYouTubeCookies] does.
//
// Parameters:
//   - ctx: bounds the writes.
//   - cookies: the browser and profile.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the add's failure.
func (a youtubeAdmin) AddYouTubeCookies(ctx context.Context, cookies browsers.Cookies) (Source, error) {
	return listedYouTube(a.youtubeManager.AddYouTubeCookies(ctx, cookies))
}

// AddYouTubeGoogle waits for the Google sign-in's approval, then adds the source of the account,
// as [youtube.Manager.AddYouTubeGoogle] does.
//
// Parameters:
//   - ctx: bounds the wait.
//   - link: the sign-in.
//   - cookies: the browser and profile, or nil for none.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the wait's or the add's failure.
func (a youtubeAdmin) AddYouTubeGoogle(
	ctx context.Context, link *youtube.GoogleLink, cookies *browsers.Cookies,
) (Source, error) {
	return listedYouTube(a.youtubeManager.AddYouTubeGoogle(ctx, link, cookies))
}

// EditYouTube edits the YouTube source with key, as [youtube.Manager.EditYouTube] does.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - name: the new name, or the current one.
//   - login: the new sign-in.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the edit's failure.
func (a youtubeAdmin) EditYouTube(ctx context.Context, key, name string, login youtube.Login) (Source, error) {
	return listedYouTube(a.youtubeManager.EditYouTube(ctx, key, name, login))
}

// EditYouTubeGoogle waits for the Google sign-in's approval, then edits the YouTube source with
// key, as [youtube.Manager.EditYouTubeGoogle] does.
//
// Parameters:
//   - ctx: bounds the wait.
//   - key: the source's key.
//   - name: the new name, or the current one.
//   - link: the sign-in.
//   - cookies: the browser and profile, or nil for none.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the wait's or the edit's failure.
func (a youtubeAdmin) EditYouTubeGoogle(
	ctx context.Context, key, name string, link *youtube.GoogleLink, cookies *browsers.Cookies,
) (Source, error) {
	return listedYouTube(a.youtubeManager.EditYouTubeGoogle(ctx, key, name, link, cookies))
}

// RelinkYouTube waits for the Google sign-in's approval, then keeps it for the source with key,
// as [youtube.Manager.RelinkYouTube] does.
//
// Parameters:
//   - ctx: bounds the wait.
//   - key: the source's key.
//   - link: the sign-in.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the wait's or the relink's failure.
func (a youtubeAdmin) RelinkYouTube(ctx context.Context, key string, link *youtube.GoogleLink) (Source, error) {
	return listedYouTube(a.youtubeManager.RelinkYouTube(ctx, key, link))
}

// listedYouTube returns the source the TUI lists for the connection a YouTube manager call made.
//
// Parameters:
//   - conn: the connection.
//   - err: the call's failure, or nil.
//
// Returns:
//   - Source: the source, or the zero Source when err is set.
//   - error: err.
func listedYouTube(conn youtube.Connection, err error) (Source, error) {
	if err != nil {
		return Source{}, err
	}

	return youtubeSource(&conn), nil
}

// youtubeName returns what the TUI calls a YouTube source: YouTube for a source named after its
// kind in any case, as gofi source add youtube names it, so the sidebar, the source menu, the
// search groups and the Sources view agree with the player's source line. A name the user chose
// stays as it is.
//
// Parameters:
//   - name: the account's name.
//
// Returns:
//   - string: the display name.
func youtubeName(name string) string {
	if strings.EqualFold(name, accounts.KindYouTube) {
		return youtube.Name
	}

	return name
}

// youtubeSource returns the source the TUI lists for a YouTube account, named as youtubeName
// names it: one that browses, searches and fetches thumbnails through its connection's source,
// or one that fails every call with the reason its source could not be built, such as a missing
// yt-dlp or a Google account's sign-in that cannot be read. The status follows the reason, so a
// sign-in that cannot be read asks to sign in again.
//
// Parameters:
//   - conn: the account's connection.
//
// Returns:
//   - Source: the source, keyed by the account's [accounts.Account.Key].
func youtubeSource(conn *youtube.Connection) Source {
	src := Source{
		Browser: nil, Lists: nil, Searcher: nil, Art: nil, Err: conn.Err,
		Sorts: []sources.AlbumSort{sources.SortAdded}, Key: conn.Acct.Key(), Name: youtubeName(conn.Acct.Name),
		Kind: conn.Acct.Kind, Host: youtubeHost, Status: accounts.StatusUnchecked, InSearch: conn.Acct.InSearch,
		PlaylistsOnly: true,
	}

	if conn.Err != nil {
		down := unavailable{err: conn.Err}

		src.Browser, src.Lists, src.Searcher, src.Status = down, down, down, accounts.StatusOf(conn.Err)

		return src
	}

	src.Browser, src.Lists, src.Searcher, src.Art = conn.Source, conn.Source, conn.Source, conn.Source

	return src
}

// youtubeSources returns the sources the TUI lists for the YouTube accounts' connections.
//
// Parameters:
//   - conns: the connections.
//
// Returns:
//   - []Source: the sources, in the order of conns.
func youtubeSources(conns []youtube.Connection) []Source {
	list := make([]Source, 0, len(conns))
	for i := range conns {
		list = append(list, youtubeSource(&conns[i]))
	}

	return list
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
