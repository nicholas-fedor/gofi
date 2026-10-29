// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"
)

// Open loads the playlist at rawURL and opens its first segment.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - client: sends the requests.
//   - rawURL: the address of a master or media playlist.
//   - opts: the title callback and the User-Agent.
//
// Returns:
//   - *Stream: the stream, which the caller closes.
//   - error: [ErrNotHLS], [ErrBadPlaylist], [ErrEncrypted], [ErrFragmentedMP4], [ErrNoAudio],
//     [ErrUnknownSegment], [ErrRefused], or the redacted request failure.
func Open(ctx context.Context, client *http.Client, rawURL string, opts Options) (*Stream, error) {
	target, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("%w: the address does not parse", ErrBadPlaylist)
	}

	loadCtx, cancel := context.WithTimeout(ctx, playlistTimeout)
	defer cancel()

	resp, err := get(loadCtx, client, target, opts.UserAgent, newSegment()) //nolint:bodyclose // OpenResponse closes.
	if err != nil {
		return nil, fmt.Errorf("load playlist: %w", err)
	}

	return OpenResponse(ctx, client, resp, opts)
}

// OpenResponse opens a stream from a playlist response the caller already has, such as one a
// station sent for its address, and reads and closes the response's body.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - client: sends the requests that follow.
//   - resp: the playlist response, with a 2xx status and the request it answers.
//   - opts: the title callback and the User-Agent.
//
// Returns:
//   - *Stream: the stream, which the caller closes.
//   - error: as [Open] returns.
func OpenResponse(ctx context.Context, client *http.Client, resp *http.Response, opts Options) (*Stream, error) {
	body, err := readPlaylist(resp, playlistTimeout)
	if err != nil {
		return nil, err
	}

	if resp.Request == nil || resp.Request.URL == nil {
		return nil, fmt.Errorf("%w: the response names no address", ErrBadPlaylist)
	}

	parsed, err := parsePlaylist(resp.Request.URL, body)
	if err != nil {
		return nil, err
	}

	streamCtx, cancel := context.WithCancel(ctx)

	stream := &Stream{
		ctx: streamCtx, cancel: cancel, client: client, opts: opts, playlist: resp.Request.URL, current: nil,
		init: nil, codec: "", title: "", pending: nil, loaded: time.Now(), grew: time.Now(), next: 0, target: 0,
		wait: 0, begins: 0, length: 0, bandwidth: 0, kind: 0, mu: sync.Mutex{}, ended: false, closed: false,
		finished: atomic.Bool{},
	}

	err = stream.play(parsed) //nolint:contextcheck // The stream's own context, made from ctx, bounds its requests.
	if err != nil {
		_ = stream.Close()

		return nil, err
	}

	return stream, nil
}

// play plays a parsed playlist: a master playlist's chosen variant, or a media playlist itself.
// It queues the segments from the live edge, or from the segment of a playlist that ends that
// holds [Options.Start]. Then it opens the first one, whose bytes tell the segments' format.
//
// Parameters:
//   - parsed: the playlist the stream's address gave.
//
// Returns:
//   - error: [ErrFragmentedMP4], or the failure to load the variant's playlist, the
//     initialization section or the first segment.
func (s *Stream) play(parsed playlist) error {
	list := parsed.media

	if parsed.master != nil {
		picked, err := parsed.master.choose()
		if err != nil {
			return err
		}

		s.playlist, s.bandwidth, s.loaded = picked.uri, picked.bandwidth, time.Now()
		s.codec = codecLabel(picked.codecs, 0)

		list, err = s.fetchMedia(picked.uri)
		if err != nil {
			return err
		}
	}

	err := s.fragments(list)
	if err != nil {
		return err
	}

	from := startAt(list)

	if list.ended {
		from, s.begins = startFrom(list.segments, s.opts.Start)
		s.length = playLength(list.segments)
	}

	s.queue(list, from)

	s.grew, s.wait = s.loaded, s.target

	first, err := s.openNext()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%w: the playlist holds no segments", ErrBadPlaylist)
		}

		return err
	}

	s.current = first

	if s.codec == "" {
		s.codec = codecLabel(nil, s.kind)
	}

	return nil
}
