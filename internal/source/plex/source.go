// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/stream/seek"
)

// connector hands out the server to talk to, and a fresh one when its token has expired.
type connector interface {
	// Current returns the server with the token in use.
	Current(ctx context.Context) (*pms.MediaServer, error)
	// Refresh renews the tokens and returns the server with the new one.
	Refresh(ctx context.Context) (*pms.MediaServer, error)
}

// player plays tracks from one server by their rating key, through the file the server lists for
// each. A Ref saved as the file's part key, as tracks were listed before, plays that file. Each
// stream is read ahead on its own goroutine, so the audio thread never waits on the network.
type player struct {
	// conn hands out the server.
	conn connector
	// parts maps the rating keys of the tracks opened to the part keys of their files, so each
	// track's file is looked up once while it stays where it is.
	parts map[string]string
	// mu guards parts.
	mu sync.Mutex
}

// partFile is a track's file, read by byte ranges of its part.
type partFile struct {
	// server serves the part.
	server *pms.MediaServer
	// key is the part key.
	key string
}

// partPrefix starts the part key of a file, such as /library/parts/7/1700000000/file.flac, and
// never a rating key.
const partPrefix = "/library/parts/"

var (
	_ source.Source = (*player)(nil)
	_ source.Seeker = (*player)(nil)
	_ seek.Fetcher  = partFile{server: nil, key: ""}
)

// newPlayer returns a source that streams from the server conn hands out.
//
// Parameters:
//   - conn: hands out the server, refreshing its token when needed.
//
// Returns:
//   - *player: the source's player.
func newPlayer(conn connector) *player {
	return &player{conn: conn, parts: map[string]string{}, mu: sync.Mutex{}}
}

// Open streams a track's file, renewing the token once if the server says it expired.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the track's rating key, or its file's part key.
//
// Returns:
//   - *audio.Stream: the audio, read ahead, named for the codec of its file's extension.
//   - error: the lookup or stream failure, which wraps [pms.ErrNotFound] for a track or file the
//     server no longer has.
func (s *player) Open(ctx context.Context, ref string) (*audio.Stream, error) {
	part, err := s.part(ctx, ref)
	if err != nil {
		return nil, err
	}

	body, err := withRefresh(ctx, s.conn, func(server *pms.MediaServer) (io.ReadCloser, error) {
		return server.Stream(ctx, part)
	})
	if err != nil {
		s.forget(ref, err)

		return nil, err
	}

	refetch := func(ctx context.Context, first int64) (*http.Response, error) {
		return withRefresh(ctx, s.conn, func(server *pms.MediaServer) (*http.Response, error) {
			return server.FileRange(ctx, part, first, -1)
		})
	}

	codec := audio.CodecForName(part)

	return &audio.Stream{
		Body:   readahead.Open(ctx, body, readahead.Resume{Refetch: refetch, Start: 0}, readahead.LimitFor(codec)),
		Redial: nil, Live: nil, Codec: codec, Path: "", Start: 0, Length: 0,
	}, nil
}

// OpenAt opens a track partway through by byte ranges of its file, renewing the token once if
// the server says it expired. MP3, FLAC and WAV files open at the byte where the offset lies.
// Other formats cannot, since a file part has no time offset.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the track's rating key, or its file's part key.
//   - offset: where to start.
//
// Returns:
//   - *audio.Stream: the stream, read ahead, with where it starts.
//   - error: an error wrapping [audio.ErrNotSeekable] for a format or server that cannot, or
//     the request failure.
func (s *player) OpenAt(ctx context.Context, ref string, offset time.Duration) (*audio.Stream, error) {
	part, err := s.part(ctx, ref)
	if err != nil {
		return nil, err
	}

	stream, err := withRefresh(ctx, s.conn, func(server *pms.MediaServer) (*audio.Stream, error) {
		return seek.Open(ctx, partFile{server: server, key: part}, offset)
	})

	s.forget(ref, err)

	switch {
	case err == nil:
		return stream, nil
	case errors.Is(err, seek.ErrUnspliceable), errors.Is(err, httpx.ErrNoRanges):
		return nil, fmt.Errorf("%w: %w", audio.ErrNotSeekable, err)
	default:
		return nil, err
	}
}

// forget drops the file kept for a track's rating key once opening it found the file gone, so
// the next open looks the track's file up again.
//
// Parameters:
//   - ref: the track's Ref.
//   - err: the failure to open its file, or nil.
func (s *player) forget(ref string, err error) {
	if !errors.Is(err, pms.ErrNotFound) {
		return
	}

	s.mu.Lock()
	delete(s.parts, ref)
	s.mu.Unlock()
}

// part returns the part key of the file a track's Ref plays. A part key is its own file. A
// rating key's file is the first the server lists for the track, which is looked up once and
// kept until opening it finds the file gone.
//
// Parameters:
//   - ctx: bounds the lookup, within the API timeout.
//   - ref: the track's rating key, or its file's part key.
//
// Returns:
//   - string: the part key.
//   - error: an error wrapping [pms.ErrNotFound] for a track the server lists without a file, or the
//     lookup failure.
func (s *player) part(ctx context.Context, ref string) (string, error) {
	if isPartKey(ref) {
		return ref, nil
	}

	s.mu.Lock()

	part, ok := s.parts[ref]
	s.mu.Unlock()

	if ok {
		return part, nil
	}

	tracks, err := withRefresh(ctx, s.conn, func(server *pms.MediaServer) ([]pms.Metadata, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.Metadata(callCtx, []string{ref})
	})
	if err != nil {
		return "", fmt.Errorf("find track %s: %w", ref, err)
	}

	for i := range tracks {
		file, found := tracks[i].File()
		if string(tracks[i].RatingKey) != ref || !found || file.Key == "" {
			continue
		}

		s.mu.Lock()

		s.parts[ref] = file.Key
		s.mu.Unlock()

		return file.Key, nil
	}

	return "", fmt.Errorf("find track %s: %w", ref, pms.ErrNotFound)
}

// isPartKey reports whether a Plex track's Ref is its file's part key, as tracks were listed
// before their rating key. A rating key is a number, so it never starts as a part key does.
//
// Parameters:
//   - ref: the Ref.
//
// Returns:
//   - bool: whether ref is a part key.
func isPartKey(ref string) bool {
	return strings.HasPrefix(ref, partPrefix)
}

// Fetch reads a byte range of the part's file.
//
// Parameters:
//   - ctx: bounds the read.
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the file.
//
// Returns:
//   - *[http.Response]: the response.
//   - error: the request failure.
func (f partFile) Fetch(ctx context.Context, first, last int64) (*http.Response, error) {
	return f.server.FileRange(ctx, f.key, first, last)
}

// withRefresh runs call on the current server, and once more on a refreshed one when the
// token turns out to have expired.
//
// Parameters:
//   - ctx: bounds getting and refreshing the server.
//   - conn: hands out the server.
//   - call: the call to make.
//
// Returns:
//   - T: the call's result.
//   - error: the call or refresh failure.
//
//nolint:ireturn // T is whatever call returns, not an interface chosen here.
func withRefresh[T any](ctx context.Context, conn connector, call func(server *pms.MediaServer) (T, error)) (T, error) {
	var zero T

	server, err := conn.Current(ctx)
	if err != nil {
		return zero, err //nolint:wrapcheck // The connector names what failed.
	}

	result, err := call(server)
	if !errors.Is(err, pms.ErrExpired) {
		return result, err
	}

	server, err = conn.Refresh(ctx)
	if err != nil {
		return zero, err //nolint:wrapcheck // The connector names what failed.
	}

	return call(server)
}
