// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Connection is one source as the player browses and searches it. That is the local files, one
// account of a server or service, or gofi's own playlists.
//
// Each capability field is nil when the source lacks the capability. A consumer checks the field
// and never asserts the source's type.
type Connection struct {
	// Player plays the source's items. It is the zero Player for a source that could not be built.
	// It is also the zero Player for gofi's own playlists, whose entries play through the sources
	// they come from.
	Player

	// Since is when the source's account began to give another library or to sign in as another user, or the
	// zero time when it never did. What gofi kept from the source before then belongs to the library before.
	Since time.Time
	// Browser lists the source's albums, for a server through a cache that a refresh of the source
	// empties. A server that could not be connected gets a browser whose every call fails with Err.
	// gofi's own playlists have none.
	Browser Browser
	// Artists lists the source's artists, or is nil for a source that cannot.
	Artists ArtistBrowser
	// Tracks lists every track of the source, or is nil for a source that cannot, such as a plain
	// Subsonic server.
	Tracks TrackBrowser
	// Lists browses the source's playlists for the Playlists view, or is nil for a source that
	// keeps none, such as the local files.
	//
	// A server that could not be connected lists them through a browser whose every call fails with
	// Err, so it still shows in the Playlists view.
	Lists PlaylistBrowser
	// Editor changes the source's playlists as the source lets its user, or is nil for a source
	// whose playlists gofi cannot change. A server that could not be connected has none.
	Editor PlaylistEditor
	// Searcher answers the source's searches, and every source has one.
	//
	// A server that could not be connected gets a searcher whose every call fails with Err.
	Searcher Searcher
	// Link reads the links the user names, such as YouTube videos, or is nil for a source that
	// reads none.
	Link Linker
	// Art fetches the covers of the source's albums from the local files' catalog, or from the
	// server itself rather than its cached browser. A server that could not be connected has none,
	// and its albums show the art placeholder.
	Art ArtFetcher
	// Avail tells how much of each listed track the source lets gofi play, or is nil for a source
	// whose listed tracks all play in full.
	Avail AvailabilityChecker
	// File names the file a track of the source plays from, whose Ref is ref, for the track details
	// the frontends show. It is nil for a source whose tracks are no files of the user's.
	File func(ref string) string
	// PlayCount asks the source's server how many times it counts its user played a track of the
	// source and when the last play was, for the track details the frontends show.
	//
	// It is nil for a source whose server counts no plays. gofi's history counts the plays of every
	// source apart from it.
	PlayCount func(ctx context.Context, track *catalog.Track) (catalog.PlayCount, error)
	// Lyrics fetches the lyrics of a track of the source, synced where the source knows when each
	// line is sung, for the lyrics the frontends show. It returns the zero [catalog.Lyrics] for a
	// track without lyrics, and fails with [ErrUnknownTrack] for a track a server does not have. It
	// reads files or asks a server, so callers fetch them off the audio thread. It is nil for a
	// source that keeps no lyrics, such as internet radio or YouTube.
	Lyrics func(ctx context.Context, track *catalog.Track) (catalog.Lyrics, error)
	// Genres lists the genres of the source's albums, in name order, for a source that lists the
	// albums of one genre when [catalog.AlbumQuery] names it. It is nil for a source that cannot.
	Genres func(ctx context.Context) ([]string, error)
	// Decades lists the decades the source's albums come from, newest first, each by its first
	// year, such as 1990, for a source that lists the albums of one decade when
	// [catalog.AlbumQuery] names it. It is nil for a source that cannot.
	Decades func(ctx context.Context) ([]int, error)
	// Refresh drops every answer kept for the source, so its next listings are read from the source
	// again. It is nil for a source whose answers are not kept.
	Refresh func()
	// Mirror is the server whose album and track listings gofi copies, asked without a cache, or
	// nil for a source gofi keeps no copy of.
	Mirror Mirrored
	// Stars keeps the favorites the server holds for its user, or is nil for a source whose
	// favorites gofi keeps alone, such as the local files or a Plex server.
	Stars Starrer
	// Check tells whether the source answers, with what it was built with. gofi runs it for every
	// server as the TUI starts, so it does no more than that takes and reads no credentials.
	//
	// It is nil for a source with nothing to check, such as the local files or a server that could
	// not be built.
	Check func(ctx context.Context) error
	// Test checks all the source works with, which the user asks for, and says what it read of the
	// account. It reads no credentials. It is nil where Check is.
	Test func(ctx context.Context) (Tested, error)
	// ServiceStatus returns the status the last listing, search, or check gave the source's service,
	// or [StatusUnchecked] before the first one. A listing from memory or from gofi's own copy leaves
	// the status as it is. [Monitored] sets it.
	//
	// It is nil for a source without a service, such as the local files, and for a server that could
	// not be connected.
	ServiceStatus func() Status
	// Err is why the server could not be connected, or nil.
	Err error
	// Key is the key the source is registered under in a [Registry], such as "local" or
	// "subsonic:3".
	Key string
	// Name is what the sidebar calls the source, such as "Local" or "attic".
	Name string
	// Kind is the kind of source, such as "local" or "subsonic".
	Kind string
	// Label is the name of the source's kind, such as Jellyfin, or [LocalLabel]. It is "" for a
	// kind without a driver's declaration.
	Label string
	// Host is the host name of a server, such as music.home.lan, without its scheme, port, path,
	// user, or query. It is "" for the local files and a server whose address names none.
	Host string
	// Sorts are the album orders of the source in the sort menu's order. A source that names none
	// lists in [catalog.SortAdded] only.
	Sorts []catalog.AlbumSort
	// Reversible are the orders of Sorts the source also lists the other way. A source that names
	// none lists each order one way only.
	Reversible []catalog.AlbumSort
	// ArtistSorts are the artist orders the source lists its artists in, each either way, in menu
	// order. A source that names none lists them by name alone, its own way.
	ArtistSorts []catalog.ArtistSort
	// TrackSorts are the track orders the source lists its tracks in, each either way, in menu
	// order. A source that names none lists them in its own order alone.
	TrackSorts []catalog.TrackSort
	// PlaylistSorts are the playlist orders of the source in the sort menu's order, its default
	// first.
	//
	// A source that names none lists in [catalog.PlaylistSourceOrder] alone.
	PlaylistSorts []catalog.PlaylistSort
	// Paging is how the source's listings of albums, artists, and tracks load, with the rows of a
	// page and whether the source returns a page from this computer. [Connection.PlaylistPaging] is
	// how its playlists load.
	Paging catalog.Paging
	// Revision counts how often the source's account was edited to another address, user, or detail, or
	// signed in to again. It is 0 for a source without an account. The source may give another library after
	// each, while its Key stays.
	Revision int64
	// Status is what the sidebar says about the source.
	Status Status
	// InSearch reports whether a search of every source includes this one.
	InSearch bool
	// PlaylistsOnly reports whether the source keeps playlists alone. The Albums, Artists, and
	// Tracks views and their source menus leave it out.
	PlaylistsOnly bool
}

// Tested is what a source's test read of its account, for its card. A source whose test reads
// nothing of the account, such as a music server, gives the zero Tested.
type Tested struct {
	// Limits is why the source works only in part, such as a failed yt-dlp for a YouTube source that
	// plays without it, or nil.
	Limits error
	// User is the account's user name on the service, or "".
	User string
	// Playlists is how many playlists the source lists, or 0 when the test did not count them.
	Playlists int
	// Counted reports whether the test counted the playlists, so Playlists holds a count.
	Counted bool
}

// Player plays the items of one source. The [Registry] holds it under the source's key, and the
// source's [Connection] has it. Each capability interface is nil when the source lacks it, and
// playback checks the field and never asserts the source's type.
type Player struct {
	// Open opens an item from its start.
	Open Source
	// Seek opens an item partway through, or is nil for a source whose items open from their start
	// only, such as a station.
	Seek Seeker
	// Warm knows which items cannot play, or is nil for a source that never finds out ahead of
	// playing, such as a media server.
	Warm Warmer
	// Report tells the source's server of the plays of its tracks, or is nil for a source whose
	// server hears of none.
	Report Reporter
	// Live reports whether the source's items are live streams, such as a station's. Playback keeps
	// such a stream connected only while it is about to be heard, since what it holds goes stale
	// while nobody listens.
	Live bool
}

// Source opens items by reference.
type Source interface {
	// Open returns the stream for ref, which the caller closes.
	Open(ctx context.Context, ref string) (*audio.Stream, error)
}

// Status is what the outcome of a source's last call says about it.
type Status int

// The keys gofi's built-in sources register under, which queue items name as their source. An
// account's source registers under the account's own key instead, such as "subsonic:3", which never
// takes one of these.
const (
	// LocalKey is the key of the local music folders. A local item's ref is the file's absolute
	// path.
	LocalKey = "local"
	// RadioKey is the key of internet radio, whose stations have their stream addresses as refs.
	RadioKey = "radio"
	// PodcastKey is the key of podcasts, whose episodes have their IDs as refs.
	PodcastKey = "podcast"
	// PlaylistsKey is the key of gofi's own playlists as a source, beside the sources that play
	// their entries.
	PlaylistsKey = "gofi"
)

// The labels of gofi's built-in sources.
const (
	// LocalLabel names the local music folders.
	LocalLabel = "Local"
	// RadioLabel names internet radio.
	RadioLabel = "Internet radio"
)

// The statuses of a source.
const (
	// StatusConnected means the source answered its last call, or holds the local files.
	StatusConnected Status = iota + 1
	// StatusUnchecked means nothing has been asked of the server yet. Every server starts with it,
	// until the TUI's check of the server or another call answers.
	StatusUnchecked
	// StatusSignIn means the server refused its credentials, or they are missing.
	StatusSignIn
	// StatusOffline means the server could not be reached, or failed in some other way.
	StatusOffline
)

// errUnknownSource is returned for an item of a source that does not play, such as one that is not
// registered or could not be built.
var errUnknownSource = errors.New("unknown source")

// ErrSignIn is matched by every failure that signing in to a source again fixes, such as
// credentials missing from the secrets store, credentials the service refuses, or a sign-in the
// service revoked.
//
// Sources wrap such failures with it, so callers tell them apart with [errors.Is] whatever the
// source's kind.
var ErrSignIn = cause.New("sign in again", cause.SignIn)

// ErrNotAllowed is matched by a refusal of one operation to the account, such as a stream or a
// scrobble its user has no permission for. The service answered, and signing in again does not
// change what the account may do.
var ErrNotAllowed = cause.New("the server does not allow this account to do that", cause.Forbidden)

// StatusOf returns the status the outcome of a call gives a source.
//
// Parameters:
//   - err: the call's error, or nil.
//
// Returns:
//   - Status: [StatusConnected] for nil, a listing the source lacks ([errors.ErrUnsupported]), a
//     refusal of one operation ([ErrNotAllowed]), or a scan that runs ([ErrLibraryBusy]). It
//     is [StatusSignIn] for an error that signing in again fixes, which is [ErrSignIn] or a keyring
//     that cannot be reached ([secrets.ErrUnavailable]). It is [StatusOffline] for any other error.
func StatusOf(err error) Status {
	switch {
	case err == nil:
		return StatusConnected
	case errors.Is(err, ErrSignIn), errors.Is(err, secrets.ErrUnavailable):
		// The credentials are in a keyring that is unavailable. Signing in again stores new ones
		// where gofi can read them.
		return StatusSignIn
	case errors.Is(err, errors.ErrUnsupported), errors.Is(err, ErrNotAllowed), errors.Is(err, ErrLibraryBusy):
		// The server answered. It lacks the listing, such as tracks on a plain Subsonic server,
		// refused the one operation to the account, or scans its library.
		return StatusConnected
	default:
		return StatusOffline
	}
}

// MarkSignIn marks a failure that signing in again fixes with [ErrSignIn].
//
// Such a failure is the service's own error for a sign-in it no longer accepts, or a credential
// missing from the secrets store, for which [StatusOf] gives the source [StatusSignIn].
//
// Parameters:
//   - err: the failure, or nil.
//   - signedOut: the service's error for a sign-in it no longer accepts.
//
// Returns:
//   - error: err, wrapped with [ErrSignIn] when signing in again fixes it.
func MarkSignIn(err, signedOut error) error {
	if err == nil || errors.Is(err, ErrSignIn) {
		return err
	}

	if errors.Is(err, signedOut) || errors.Is(err, secrets.ErrNotFound) {
		return fmt.Errorf("%w: %w", ErrSignIn, err)
	}

	return err
}

// Origin returns the origin of what the source gives.
//
// Returns:
//   - Origin: the origin.
func (c *Connection) Origin() Origin {
	return Origin{Key: c.Key, Revision: c.Revision}
}

// PlaylistPaging returns how the source's listing of playlists loads. A server whose album and
// track listings gofi copies still lists its playlists itself, so they do not answer from this
// computer.
//
// Returns:
//   - catalog.Paging: the paging.
func (c *Connection) PlaylistPaging() catalog.Paging {
	pages := c.Paging
	if c.Mirror != nil {
		pages.Local = false
	}

	return pages
}

// Sorting returns the orders the source lists in.
//
// Returns:
//   - Sorting: the orders, which share nothing with the connection.
func (c *Connection) Sorting() Sorting {
	return Sorting{
		Albums: slices.Clone(c.Sorts), Reversible: slices.Clone(c.Reversible),
		Artists: slices.Clone(c.ArtistSorts), Tracks: slices.Clone(c.TrackSorts),
	}
}

// itemStatusOf returns the status the outcome of a call for one item gives a source, such as a call for
// the tracks of an album.
//
// Parameters:
//   - err: the call's error, or nil.
//
// Returns:
//   - Status: [StatusUnchecked] for an item the service does not have or does not hand out, and the
//     status of [StatusOf] for any other outcome.
func itemStatusOf(err error) Status {
	switch cause.Of(err) {
	case cause.NotFound, cause.Unavailable, cause.Forbidden:
		// A proxy whose server is down gives the same failure, so it does not show that the service
		// answers either.
		return StatusUnchecked
	default:
		return StatusOf(err)
	}
}
