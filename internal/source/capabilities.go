// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// ArtFetcher fetches the cover art of a source's albums. A source that has cover art
// implements it. One that has none, such as internet radio, leaves it out.
//
// The album refs it takes are the opaque refs [Browser.Albums] returns. A source attaches its
// credentials only to the request it makes for the image, and never returns or keeps a URL that
// contains them.
type ArtFetcher interface {
	// Art returns the cover image of the album whose Ref is album, as the source stores it or
	// scaled down to about [ArtSize] pixels a side. The caller closes the image.
	//
	// Parameters:
	//   - ctx: bounds the requests and reads.
	//   - album: the Ref of the album.
	//
	// Returns:
	//   - [io.ReadCloser]: the encoded image, such as a JPEG or a PNG. A larger image than
	//     [ArtLimit] bytes is not a cover the art cache keeps.
	//   - string: the media type the source gives the image, such as image/jpeg, or "" when it
	//     gives none. The image's own bytes decide how it decodes.
	//   - error: [ErrNoArt] when the album has no cover art, or the failure to fetch it.
	Art(ctx context.Context, album string) (io.ReadCloser, string, error)
}

// Linker reads what a link the user names holds, such as a YouTube video or the videos of a
// playlist.
type Linker interface {
	// Link returns the tracks a link names, in order, and the index of the one to play first.
	//
	// Parameters:
	//   - ctx: bounds the reads.
	//   - raw: the link, as the user gave it.
	//
	// Returns:
	//   - []catalog.Track: the tracks.
	//   - int: the index of the track to play first.
	//   - error: the failure to read the link, which never repeats a signed URL.
	Link(ctx context.Context, raw string) ([]catalog.Track, int, error)
}

// PlaylistEditor changes the playlists a source keeps for its user, as a music server lets its
// user change them. A playlist is named by its Ref, and its tracks by theirs. An entry is named
// by a [catalog.PlaylistEntry].
//
// Its callers offer only the edits [catalog.Playlist.Editable] and
// [catalog.Playlist.EntriesEditable] allow. A change the source refuses the user matches
// [ErrNotAllowed].
type PlaylistEditor interface {
	// CreatePlaylist creates a playlist of tracks, in order, and returns it.
	CreatePlaylist(ctx context.Context, name string, tracks []string) (catalog.Playlist, error)
	// RenamePlaylist gives a playlist a new name.
	RenamePlaylist(ctx context.Context, playlist, name string) error
	// DeletePlaylist deletes a playlist.
	DeletePlaylist(ctx context.Context, playlist string) error
	// AddToPlaylist adds tracks to the end of a playlist, in order.
	AddToPlaylist(ctx context.Context, playlist string, tracks []string) error
	// RemoveFromPlaylist removes entries from a playlist. It fails with [ErrNoEntry] for an entry
	// the playlist no longer has, and then removes none.
	RemoveFromPlaylist(ctx context.Context, playlist string, entries []catalog.PlaylistEntry) error
	// MoveInPlaylist moves an entry of a playlist to follow another, or to the start when after is
	// nil. It fails with [ErrNoEntry] for an entry the playlist no longer has.
	MoveInPlaylist(
		ctx context.Context, playlist string, entry catalog.PlaylistEntry, after *catalog.PlaylistEntry,
	) error
}

// Reporter tells a server what its user plays, so the server's play counts and what it shows
// as playing now follow gofi. Each kind of server hears what it understands, and leaves the
// rest out.
type Reporter interface {
	// ReportPlaying tells the server that the track started playing, without counting a play.
	ReportPlaying(ctx context.Context, play *Play) error
	// ReportPlayed tells the server that the play counts, which adds one to its play count.
	ReportPlayed(ctx context.Context, play *Play) error
	// ReportStopped tells the server that the track stopped playing, without counting a play.
	ReportStopped(ctx context.Context, play *Play) error
}

// Play is one play of a server's own track, as the server hears of it.
type Play struct {
	// At is when the play started.
	At time.Time
	// Ref is the track's Ref.
	Ref string
	// Title is the track's title, which a server that cannot look a track up by its Ref finds it
	// by.
	Title string
	// Position is how far the track played, for a stop report.
	Position time.Duration
	// Length is the track's length, or 0 when unknown.
	Length time.Duration
}

// Seeker is a source whose items open partway through, such as a media server's songs. Those
// stream forward only, so they seek by opening again at the new position.
type Seeker interface {
	// OpenAt returns ref's stream from offset, or from a point before it the stream allows.
	// [audio.Stream.Start] says where the stream starts. It fails with an error wrapping
	// [audio.ErrNotSeekable] when the item cannot open partway through. The caller closes the
	// stream.
	OpenAt(ctx context.Context, ref string, offset time.Duration) (*audio.Stream, error)
}

// Seekable is a source whose items open from their start and partway through, as every library
// server's songs do.
type Seekable interface {
	Source
	Seeker
}

// Warmer is a source whose items are slow to start, such as a YouTube video that yt-dlp
// resolves first. It can do that part ahead of [Source.Open] for an item the listener may play
// soon. A warm plays nothing and keeps nothing on disk. It also learns which items the source
// cannot play at all, and reports them from then on. A list can then show them and skip them
// without asking the source again.
type Warmer interface {
	// Warm readies an item so a later open starts sooner. Concurrent warms of the same item
	// share one run, and a source bounds how many run at once.
	//
	// Parameters:
	//   - ctx: bounds the warm, which ends when it is canceled.
	//   - ref: the item.
	//
	// Returns:
	//   - error: why the warm failed, which changes nothing but the item's availability.
	Warm(ctx context.Context, ref string) error
	// Unavailable reports whether the source found that ref cannot play, such as a removed or
	// private video. It sends no request.
	//
	// Parameters:
	//   - ref: the item.
	//
	// Returns:
	//   - bool: whether the item is known to be unavailable.
	Unavailable(ref string) bool
}

// Cover art limits that every [ArtFetcher] and the art cache share.
const (
	// ArtSize is the side in pixels of the cover art a source requests from its server, and the
	// largest side the art cache keeps.
	ArtSize = 600
	// ArtLimit is the most bytes of one cover image a source downloads and the art cache reads.
	ArtLimit = 16 << 20
)

// ErrNoArt is returned by [ArtFetcher.Art] for an album that has no cover art, so callers can
// remember the answer. A caller may request the art again after any other failure, such as a
// timeout.
var ErrNoArt = errors.New("no cover art")

// errNoLinks is returned for links while no listed source reads them.
var errNoLinks = errors.New("no source plays links: turn YouTube on with gofi source add youtube")

// ErrLibraryBusy is returned by a server's marker while the server scans its library, when a
// listing read now could hold half of the scan's changes.
var ErrLibraryBusy = errors.New("the server is scanning its library")

// ErrUnknownTrack is returned by a server's play report, play count or lyrics when the server does
// not have the track it names, so asking again cannot succeed.
var ErrUnknownTrack = cause.New("the server does not have the track", cause.NotFound)

// ErrNoEntry is returned by a [PlaylistEditor] for an entry the playlist no longer has, such as
// one another client removed since the playlist was listed.
var ErrNoEntry = errors.New("the playlist no longer has that entry")

// Cover turns a server's cover art download into the cover an [ArtFetcher] returns, telling an
// album without one apart from a failure.
//
// Parameters:
//   - img: the download.
//   - err: the download's failure, or nil.
//   - notFound: the server client's error for something the server does not have.
//
// Returns:
//   - [io.ReadCloser]: the image, or nil on failure.
//   - string: the media type the server sent.
//   - error: err, also matching [ErrNoArt] when the server has no image or sent an empty one.
func Cover(img httpx.Image, err, notFound error) (io.ReadCloser, string, error) {
	switch {
	case err == nil:
		return io.NopCloser(bytes.NewReader(img.Data)), img.Type, nil
	case errors.Is(err, notFound) || errors.Is(err, httpx.ErrEmptyImage):
		return nil, "", fmt.Errorf("%w: %w", ErrNoArt, err)
	default:
		return nil, "", err
	}
}

// NoAlbums answers an Albums call of a source that keeps playlists alone, such as SoundCloud or
// YouTube, whose [Connection] is PlaylistsOnly. Such a source lists no albums, in the one order
// it takes.
//
// Parameters:
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: an empty page.
//   - error: [catalog.ErrUnsupportedSort] for any order but [catalog.SortAdded].
func NoAlbums(query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	if query.Sort != catalog.SortAdded {
		return catalog.Page[catalog.Album]{}, fmt.Errorf("%w: %s", catalog.ErrUnsupportedSort, query.Sort)
	}

	return catalog.Page[catalog.Album]{Items: nil, Total: 0}, nil
}

// UnknownTrack marks a play report, a play count or a lyrics fetch that a server refused because it
// does not have the track, so it is not tried again.
//
// Parameters:
//   - err: the report's failure, or nil.
//   - notFound: the server client's error for something the server does not have.
//
// Returns:
//   - error: err, wrapped with [ErrUnknownTrack] when it wraps notFound, or err as it is.
func UnknownTrack(err, notFound error) error {
	if errors.Is(err, notFound) {
		return fmt.Errorf("%w: %w", ErrUnknownTrack, err)
	}

	return err
}
