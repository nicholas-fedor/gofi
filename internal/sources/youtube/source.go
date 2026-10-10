// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// Source plays, searches and lists YouTube and YouTube Music through yt-dlp. Every item it lists
// carries its key, and its refs are video and playlist IDs. It keeps no account of its own: a
// search, a playlist and a link are read as an anonymous viewer reads them, and no playlists of
// a user are listed.
type Source struct {
	// runner runs yt-dlp.
	runner *Runner
	// http fetches the audio and the thumbnails.
	http *http.Client
	// thumbs remembers the thumbnails of the videos and playlists listed.
	thumbs *thumbs
	// key is the source's key in a [sources.Registry], such as youtube:4.
	key string
}

var (
	_ sources.Source          = (*Source)(nil)
	_ sources.Seeker          = (*Source)(nil)
	_ sources.Browser         = (*Source)(nil)
	_ sources.PlaylistBrowser = (*Source)(nil)
	_ sources.ArtFetcher      = (*Source)(nil)
)

// New returns a source that runs yt-dlp through runner and fetches over client.
//
// Parameters:
//   - runner: runs yt-dlp, from [FindRunner].
//   - client: the HTTP client, usually [httpx.NewClient].
//   - key: the key the source is registered under, which its items carry.
//
// Returns:
//   - *Source: the source.
func New(runner *Runner, client *http.Client, key string) *Source {
	return &Source{runner: runner, http: client, thumbs: newThumbs(), key: key}
}

// AlbumTracks returns the videos of a playlist, since the albums a YouTube source lists are
// playlists.
//
// Parameters:
//   - ctx: bounds the run.
//   - album: the playlist ID.
//
// Returns:
//   - []sources.Track: the playable videos, in playlist order.
//   - error: as [Source.PlaylistTracks] returns.
func (s *Source) AlbumTracks(ctx context.Context, album string) ([]sources.Track, error) {
	return s.PlaylistTracks(ctx, album)
}

// Albums lists no albums: YouTube has playlists rather than albums, and the source has no
// account whose playlists it would list.
//
// Parameters:
//   - _: the context, which an empty listing does not need.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Album]: an empty page.
//   - error: [sources.ErrUnsupportedSort] for any order but [sources.SortAdded].
func (s *Source) Albums(_ context.Context, query sources.AlbumQuery) (sources.Page[sources.Album], error) {
	if query.Sort != sources.SortAdded {
		return sources.Page[sources.Album]{}, fmt.Errorf("%w: %s", sources.ErrUnsupportedSort, query.Sort)
	}

	return sources.Page[sources.Album]{Items: nil, Total: 0}, nil
}

// Describe checks that yt-dlp runs and returns its version.
//
// Parameters:
//   - ctx: bounds the run.
//
// Returns:
//   - string: such as yt-dlp 2026.08.19.
//   - error: the run's failure.
func (s *Source) Describe(ctx context.Context) (string, error) {
	version, err := s.runner.Version(ctx)
	if err != nil {
		return "", err
	}

	return ytdlpFile + " " + version, nil
}

// Open resolves a video's audio and starts its stream. The audio is fetched in ranges by gofi
// itself when yt-dlp gives a plain HTTPS media URL that needs no cookies and the first range
// answers. Otherwise, as for a live stream, a URL that needs cookies or one YouTube refuses,
// yt-dlp downloads the audio to its output, which the stream reads instead.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//
// Returns:
//   - *sources.Stream: the audio, read ahead, named by its format so ffmpeg decodes it.
//   - error: [ErrBadRef], or the resolve or start failure.
func (s *Source) Open(ctx context.Context, ref string) (*sources.Stream, error) {
	file, err := s.resolve(ctx, ref, audioFormat)
	if err != nil {
		return nil, err
	}

	if !file.fetchable() {
		return s.openPipe(ctx, ref, file)
	}

	body := newRangedReader(ctx, s, ref, file, 0)

	err = body.request()
	if err != nil {
		_ = body.Close()

		if ctx.Err() != nil {
			return nil, fmt.Errorf("open %s: %w", ref, context.Cause(ctx))
		}

		return s.openPipe(ctx, ref, file)
	}

	return &sources.Stream{
		Body: httpx.NewReadAhead(body, 0), Redial: nil, Name: file.name(), Start: 0, Length: file.duration,
	}, nil
}

// PlaylistTracks lists the videos of a playlist, a mix or a YouTube Music album, up to its first
// thousand.
//
// Parameters:
//   - ctx: bounds the run.
//   - playlist: the playlist ID.
//
// Returns:
//   - []sources.Track: the playable videos, in playlist order.
//   - error: [ErrBadRef], or the run's failure.
func (s *Source) PlaylistTracks(ctx context.Context, playlist string) ([]sources.Track, error) {
	page, err := playlistPage(playlist)
	if err != nil {
		return nil, err
	}

	listing, err := s.list(ctx, playlistArgs(page))
	if err != nil {
		return nil, fmt.Errorf("list playlist %s: %w", playlist, err)
	}

	return listing.tracks(s.key), nil
}

// Playlists lists no playlists, since the source has no account whose playlists it would list.
//
// Parameters:
//   - _: the context, which an empty listing does not need.
//   - _: the page, which is empty.
//
// Returns:
//   - sources.Page[sources.Playlist]: an empty page.
//   - error: always nil.
func (s *Source) Playlists(_ context.Context, _ sources.ListQuery) (sources.Page[sources.Playlist], error) {
	return sources.Page[sources.Playlist]{Items: nil, Total: 0}, nil
}

// list runs yt-dlp for a flat listing and remembers the thumbnails of its entries.
//
// Parameters:
//   - ctx: bounds the run.
//   - args: the run's arguments.
//
// Returns:
//   - entry: the listing.
//   - error: [ErrBadOutput], or the run's failure.
func (s *Source) list(ctx context.Context, args []string) (entry, error) {
	out, err := s.runner.output(ctx, args)
	if err != nil {
		return entry{}, err
	}

	listing, err := decodeEntry(lastLine(out))
	if err != nil {
		return entry{}, err
	}

	if listing.ID != "" && len(listing.Thumbnails) > 0 {
		s.thumbs.keep(listing.ID, listing.Thumbnails)
	}

	for i := range listing.Entries {
		s.thumbs.keep(listing.Entries[i].ID, listing.Entries[i].Thumbnails)
	}

	return listing, nil
}

// openPipe streams a video's audio through yt-dlp's output, for media gofi does not fetch
// itself.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//   - file: the resolved format, whose ID the download keeps to.
//
// Returns:
//   - *sources.Stream: the audio, read ahead.
//   - error: the start failure.
func (s *Source) openPipe(ctx context.Context, ref string, file *media) (*sources.Stream, error) {
	page, err := videoPage(ref)
	if err != nil {
		return nil, err
	}

	selector := file.formatID
	if selector == "" {
		selector = audioFormat
	}

	body, err := s.runner.pipe(ctx, pipeArgs(page, selector))
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", ref, err)
	}

	return &sources.Stream{
		Body: httpx.NewReadAhead(body, 0), Redial: nil, Name: file.name(), Start: 0, Length: file.duration,
	}, nil
}
