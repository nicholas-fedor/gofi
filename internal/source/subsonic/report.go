// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// lengthSlack is how far a play's length may be from its song's, since a server gives whole seconds and a
// decoder the exact length.
const lengthSlack = 2 * time.Second

// Art returns an album's or a playlist's cover image through getCoverArt, scaled to
// [source.ArtSize] pixels a side.
//
// It fetches an album's by its ID. It fetches a playlist's by the cover art ID the playlist listing
// gave it, or by its ID before a listing. The signature goes in the request's query only, and the
// error of a request that fails shows its address redacted.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - album: the album ID or the playlist ID.
//
// Returns:
//   - [io.ReadCloser]: the image, read whole.
//   - string: the media type the server sent.
//   - error: [source.ErrNoArt] for an album or a playlist without a cover, or the call failure.
func (s *server) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	img, err := s.client.CoverArt(ctx, s.coverID(album), source.ArtSize)

	return source.Cover(img, err, api.ErrNotFound)
}

// PlayCount returns the song's play count through getSong. Only an OpenSubsonic server says when
// the song was last played.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - track: the track, whose Ref is the song ID.
//
// Returns:
//   - catalog.PlayCount: the server's count, without a last play from a plain Subsonic server.
//   - error: [source.ErrUnknownTrack], or the call failure.
func (s *server) PlayCount(ctx context.Context, track *catalog.Track) (catalog.PlayCount, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	song, err := s.client.Song(ctx, track.Ref)
	if err != nil {
		return catalog.PlayCount{}, source.UnknownTrack(err, api.ErrNotFound)
	}

	return catalog.PlayCount{Last: song.LastPlayed(), Count: song.PlayCount}, nil
}

// ReportPlaying shows the song as playing now on the server, through scrobble with
// submission=false.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play, whose Ref is the song ID.
//
// Returns:
//   - error: [source.ErrUnknownTrack], or the call failure.
func (s *server) ReportPlaying(ctx context.Context, play *source.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return source.UnknownTrack(s.client.NowPlaying(ctx, play.Ref), api.ErrNotFound)
}

// ReportPlayed adds one to the song's play count, at the time the play started.
//
// A play streamed before an edit of the source may be of a song on the server before, which can have the ID of
// another song here. Such a play counts only for a song with the play's title or length, which the server is asked
// for first.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play, whose Ref is the song ID.
//
// Returns:
//   - error: [source.ErrUnknownTrack], or the call failure.
func (s *server) ReportPlayed(ctx context.Context, play *source.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	if play.Revision < s.revision {
		song, err := s.client.Song(ctx, play.Ref)
		if err != nil {
			return source.UnknownTrack(err, api.ErrNotFound)
		}

		if song.Title != play.Title && !sameLength(song.Length(), play.Length) {
			return fmt.Errorf("%w: the ID is another song's", source.ErrUnknownTrack)
		}
	}

	return source.UnknownTrack(s.client.Scrobble(ctx, play.Ref, play.At), api.ErrNotFound)
}

// ReportStopped sends nothing, because a Subsonic server shows a song as playing now only for a
// while after the report.
//
// Returns:
//   - error: always nil.
func (s *server) ReportStopped(context.Context, *source.Play) error {
	return nil
}

// sameLength reports whether a song and a play have one length, within 2 seconds. An unknown length tells nothing,
// so it is the same as no other.
//
// Parameters:
//   - song: the song's length on the server, or 0 when unknown.
//   - play: the play's length, or 0 when unknown.
//
// Returns:
//   - bool: whether both are known and the same.
func sameLength(song, play time.Duration) bool {
	return song > 0 && play > 0 && (song-play).Abs() <= lengthSlack
}
