// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package roster

import (
	"context"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// youtubeAdder checks yt-dlp for the YouTube dialogs, finds the browsers their picker offers,
// adds the YouTube sources they ask for, and signs in to a source's Google account again. It hands
// back the connection of each source it adds or signs in to again, as [youtube.Manager] does.
type youtubeAdder interface {
	// ProbeYouTube finds yt-dlp and the JavaScript runtimes it needs, as gofi doctor does.
	ProbeYouTube(ctx context.Context) ytdlp.Toolchain
	// AddYouTube adds a YouTube source with no account.
	AddYouTube(ctx context.Context) (youtube.Connection, error)
	// AddYouTubeCookies adds a YouTube source whose yt-dlp reads a browser's YouTube session.
	AddYouTubeCookies(ctx context.Context, cookies browsers.Cookies) (youtube.Connection, error)
	// StartYouTube starts a Google sign-in with the user's OAuth client.
	StartYouTube(ctx context.Context, id, secret secrets.Secret) (*youtube.GoogleLink, error)
	// AddYouTubeGoogle waits for the user to approve the sign-in, then adds the source, with a
	// browser's cookies beside the Google account or none.
	AddYouTubeGoogle(
		ctx context.Context, link *youtube.GoogleLink, cookies *browsers.Cookies,
	) (youtube.Connection, error)
	// StartYouTubeAgain starts a new Google sign-in for the source with key, with the OAuth
	// client it keeps.
	StartYouTubeAgain(ctx context.Context, key string) (*youtube.GoogleLink, error)
	// RelinkYouTube waits for the user to approve the sign-in, then keeps it for the source with
	// key.
	RelinkYouTube(ctx context.Context, key string, link *youtube.GoogleLink) (youtube.Connection, error)
	// FoundBrowsers lists the browsers yt-dlp reads cookies from, with their profiles on this
	// computer, the ones found first.
	FoundBrowsers(ctx context.Context) ([]browsers.Found, error)
}

// youtubeEditor edits a YouTube source and reads the OAuth client it keeps. It hands back the
// connection of each source it changes, as [youtube.Manager] does.
type youtubeEditor interface {
	// EditYouTube gives the source with key a new name, turns its browser's cookies on, off or to
	// another browser, and turns the Google account it keeps on or off.
	EditYouTube(ctx context.Context, key, name string, login youtube.Login) (youtube.Connection, error)
	// EditYouTubeGoogle waits for the user to approve the sign-in, then gives the source with key
	// a new name, the Google account, and a browser's cookies beside it or none.
	EditYouTubeGoogle(
		ctx context.Context, key, name string, link *youtube.GoogleLink, cookies *browsers.Cookies,
	) (youtube.Connection, error)
	// YouTubeClient reads the OAuth client ID the source with key keeps.
	YouTubeClient(ctx context.Context, key string) (secrets.Secret, error)
}

// YouTubeManager adds, signs in to again and edits the YouTube sources the dialogs ask for, as
// [youtube.Manager] does.
type YouTubeManager interface {
	youtubeAdder
	youtubeEditor
}

// YouTubeAdmin hands the YouTube dialogs the sources the TUI lists, from the connections the
// YouTube manager makes as it adds, signs in to again and edits the YouTube sources.
type YouTubeAdmin struct {
	YouTubeManager
}

// youtubeHost is what the sidebar names a YouTube source's host.
const youtubeHost = "youtube.com"

// The manager makes the connections the adapter turns into sources.
var _ YouTubeManager = (*youtube.Manager)(nil)

// AddYouTube adds a YouTube source with no account, as [youtube.Manager.AddYouTube] does.
//
// Parameters:
//   - ctx: bounds the writes.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the add's failure.
func (a YouTubeAdmin) AddYouTube(ctx context.Context) (source.Connection, error) {
	return listedYouTube(a.YouTubeManager.AddYouTube(ctx))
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
func (a YouTubeAdmin) AddYouTubeCookies(ctx context.Context, cookies browsers.Cookies) (source.Connection, error) {
	return listedYouTube(a.YouTubeManager.AddYouTubeCookies(ctx, cookies))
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
func (a YouTubeAdmin) AddYouTubeGoogle(
	ctx context.Context, link *youtube.GoogleLink, cookies *browsers.Cookies,
) (source.Connection, error) {
	return listedYouTube(a.YouTubeManager.AddYouTubeGoogle(ctx, link, cookies))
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
func (a YouTubeAdmin) EditYouTube(
	ctx context.Context, key, name string, login youtube.Login,
) (source.Connection, error) {
	return listedYouTube(a.YouTubeManager.EditYouTube(ctx, key, name, login))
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
func (a YouTubeAdmin) EditYouTubeGoogle(
	ctx context.Context, key, name string, link *youtube.GoogleLink, cookies *browsers.Cookies,
) (source.Connection, error) {
	return listedYouTube(a.YouTubeManager.EditYouTubeGoogle(ctx, key, name, link, cookies))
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
func (a YouTubeAdmin) RelinkYouTube(
	ctx context.Context, key string, link *youtube.GoogleLink,
) (source.Connection, error) {
	return listedYouTube(a.YouTubeManager.RelinkYouTube(ctx, key, link))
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
func listedYouTube(conn youtube.Connection, err error) (source.Connection, error) {
	if err != nil {
		return source.Connection{}, err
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
func youtubeSource(conn *youtube.Connection) source.Connection {
	src := source.Connection{
		Browser: nil, Lists: nil, Searcher: nil, Art: nil, Artists: nil, Tracks: nil, Warm: nil, Avail: nil,
		Refresh: nil, Err: conn.Err,
		Sorts: []media.AlbumSort{media.SortAdded}, Key: conn.Acct.Key(), Name: youtubeName(conn.Acct.Name),
		Kind: conn.Acct.Kind, Host: youtubeHost, Status: source.StatusUnchecked, InSearch: conn.Acct.InSearch,
		PlaylistsOnly: true,
	}

	if conn.Err != nil {
		down := source.Unreachable{Err: conn.Err}

		src.Browser, src.Lists, src.Searcher, src.Status = down, down, down, source.StatusOf(conn.Err)

		return src
	}

	src.Browser, src.Lists, src.Searcher, src.Art = conn.Source, conn.Source, conn.Source, conn.Source
	src.Warm = conn.Source

	return src
}

// youtubeSources returns the sources the TUI lists for the YouTube accounts' connections.
//
// Parameters:
//   - conns: the connections.
//
// Returns:
//   - []Source: the sources, in the order of conns.
func youtubeSources(conns []youtube.Connection) []source.Connection {
	list := make([]source.Connection, 0, len(conns))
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
func withServices(lineup, more []source.Connection) []source.Connection {
	if len(more) == 0 || len(lineup) == 0 {
		return append(lineup, more...)
	}

	rest := append(slices.Clone(lineup[1:]), more...)
	slices.SortFunc(rest, CompareServers)

	return append(lineup[:1:1], rest...)
}
