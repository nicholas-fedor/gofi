// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
	"github.com/nicholas-fedor/gofi/internal/stream/hls"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"
)

// Art returns the artwork of a track or a playlist at 500 pixels a side. A track without artwork of
// its own shows its uploader's avatar.
//
// A track or playlist no listing named is looked up first. The artwork comes from SoundCloud's CDN
// without the account's token.
//
// Parameters:
//   - ctx: bounds the calls.
//   - ref: the track's or playlist's URN.
//
// Returns:
//   - [io.ReadCloser]: the image.
//   - string: the media type the CDN gave, or "".
//   - error: [source.ErrNoArt] for Likes, Reposts, and a track or playlist without artwork. An
//     error for a ref that is no track or playlist, or the failure to fetch it.
func (s *service) Art(ctx context.Context, ref string) (io.ReadCloser, string, error) {
	found, ok := s.known.get(ref)
	if !ok {
		var err error

		found, err = s.lookUp(ctx, ref)
		if err != nil {
			return nil, "", err
		}
	}

	if found.artwork == "" {
		return nil, "", source.ErrNoArt
	}

	target, err := url.Parse(artURL(found.artwork))
	if err != nil || !s.api.onCDN(target) {
		return nil, "", fmt.Errorf("%w: the artwork's address is not one gofi fetches", source.ErrNoArt)
	}

	return s.fetchArt(ctx, target)
}

// Open starts a track's stream as AAC over HLS, which ffmpeg decodes. It plays at 160 kbit/s, or
// else at 96 kbit/s. The audio is read ahead from the CDN, without the account's token.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the track's URN.
//
// Returns:
//   - *audio.Stream: the audio.
//   - error: as opening the track from an offset fails.
func (s *service) Open(ctx context.Context, ref string) (*audio.Stream, error) {
	return s.OpenAt(ctx, ref, 0)
}

// OpenAt starts a track's stream partway through, at the HLS segment that holds offset, with
// [audio.Stream.Start] saying where.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the track's URN.
//   - offset: where to start.
//
// Returns:
//   - *audio.Stream: the audio, read ahead.
//   - error: an error for a ref that is no track's URN, a track SoundCloud serves the account as a
//     preview alone, a track it does not stream, or a stream protected by DRM. Otherwise an HLS
//     refusal such as [hlsplaylist.ErrEncrypted], or as the API calls return.
func (s *service) OpenAt(ctx context.Context, ref string, offset time.Duration) (*audio.Stream, error) {
	err := checkTrack(ref)
	if err != nil {
		return nil, err
	}

	known, _ := s.known.get(ref)

	switch known.access {
	case catalog.PreviewOnly:
		return nil, errPreviewOnly
	case catalog.Unavailable:
		return nil, errUnavailable
	case catalog.Available:
	default:
	}

	links, err := s.streams(ctx, ref)
	if err != nil {
		return nil, err
	}

	return s.openStream(ctx, &links, offset)
}

// fetchArt fetches an artwork from the CDN, without the account's token.
//
// Parameters:
//   - ctx: bounds the request and the read.
//   - target: the artwork's address.
//
// Returns:
//   - [io.ReadCloser]: the image.
//   - string: the media type the CDN gave, or "".
//   - error: [source.ErrNoArt] for an artwork the CDN does not have, a refusal for any other
//     answer that is not the image, or the failure to fetch it.
func (s *service) fetchArt(ctx context.Context, target *url.URL) (io.ReadCloser, string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), http.NoBody)
	if err != nil {
		return nil, "", fmt.Errorf("fetch artwork: %w", httpx.Redact(err))
	}

	resp, err := s.media.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("fetch artwork: %w", httpx.Redact(err))
	}

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		_ = resp.Body.Close()

		return nil, "", source.ErrNoArt
	default:
		_ = resp.Body.Close()

		return nil, "", fmt.Errorf("fetch artwork: %w: %w", errArtRefused, cause.Status(resp.StatusCode))
	}

	image, err := httpx.ReadImage(resp, source.ArtLimit)
	if err != nil {
		return nil, "", fmt.Errorf("fetch artwork: %w", err)
	}

	return io.NopCloser(bytes.NewReader(image.Data)), image.Type, nil
}

// lookUp reads from SoundCloud a track or a playlist missing from the listings' notes, for its
// artwork.
//
// Parameters:
//   - ctx: bounds the call.
//   - ref: the track's or playlist's URN.
//
// Returns:
//   - note: what SoundCloud says of it.
//   - error: [source.ErrNoArt] for Likes and Reposts, an error for a ref that is no track or
//     playlist, or the call's failure.
func (s *service) lookUp(ctx context.Context, ref string) (note, error) {
	asked := time.Now()

	switch {
	case ref == likesRef, ref == repostsRef:
		return note{}, source.ErrNoArt
	case trackURN.MatchString(ref):
		var item track

		err := s.api.get(ctx, s.api.path(nil, "tracks", ref), &item)
		if err != nil {
			return note{}, fmt.Errorf("read %s: %w", ref, err)
		}

		item.URN = ref
		s.trackOf(&item, asked)
	case playlistURN.MatchString(ref):
		var item playlist

		err := s.api.get(ctx, s.api.path(url.Values{"show_tracks": {"false"}}, "playlists", ref), &item)
		if err != nil {
			return note{}, fmt.Errorf("read %s: %w", ref, err)
		}

		item.URN = ref
		s.playlistOf(&item, asked)
	default:
		return note{}, fmt.Errorf("%w: %q", errBadRef, ref)
	}

	found, _ := s.known.get(ref)

	return found, nil
}

// openHLS opens an HLS transcoding from the segment that holds offset, its fragmented MP4 with its
// initialization section first.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - link: the transcoding's stream link.
//   - offset: where to start.
//
// Returns:
//   - *audio.Stream: the audio, read ahead, named by its segments' format.
//   - error: an error that names DRM for a stream protected by it, the HLS reader's other
//     refusals, or the link's failure.
func (s *service) openHLS(ctx context.Context, link string, offset time.Duration) (*audio.Stream, error) {
	target, err := s.api.media(ctx, link)
	if err != nil {
		return nil, fmt.Errorf("open the SoundCloud stream: %w", err)
	}

	opts := hls.Options{Title: nil, UserAgent: "", Start: offset, Fragmented: true}

	stream, err := hls.Open(ctx, s.media, target.String(), opts)
	if err != nil {
		return nil, streamFailure(fmt.Errorf("open the SoundCloud stream: %w", err))
	}

	// Each segment must arrive within its deadline of 30 seconds to 2 minutes, so a server that
	// stops sending ends the read without a stall guard.
	return &audio.Stream{
		Body: readahead.New(stream, 0), Redial: nil, Live: nil, Codec: stream.Encoding(), Path: "",
		Start: stream.Start(), Length: stream.Length(),
	}, nil
}

// openStream opens the transcoding the order prefers, which is AAC over HLS at 160 kbit/s, or else
// at 96 kbit/s.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - links: the track's stream links.
//   - offset: where to start.
//
// Returns:
//   - *audio.Stream: the audio, read ahead.
//   - error: an error for a track with a preview alone, an error for one with no stream, or the
//     stream's failure.
func (s *service) openStream(ctx context.Context, links *streamLinks, offset time.Duration) (*audio.Stream, error) {
	switch {
	case links.AAC != "":
		return s.openHLS(ctx, links.AAC, offset)
	case links.AAC96 != "":
		return s.openHLS(ctx, links.AAC96, offset)
	case links.Preview != "":
		return nil, errPreviewOnly
	default:
		return nil, errUnavailable
	}
}

// streams reads a track's stream links.
//
// Parameters:
//   - ctx: bounds the call.
//   - ref: the track's URN.
//
// Returns:
//   - streamLinks: the links of its transcodings.
//   - error: an error saying SoundCloud does not stream the track, for a track the API refuses or
//     does not have. Otherwise it is an error for a link off the API's host, [auth.ErrSignedOut]
//     wrapped with [source.ErrSignIn], [auth.ErrRateLimited], an error with the status and
//     SoundCloud's message, [auth.ErrBadResponse], or the request failure with its URL redacted.
func (s *service) streams(ctx context.Context, ref string) (streamLinks, error) {
	var links streamLinks

	err := s.api.get(ctx, s.api.path(nil, "tracks", ref, "streams"), &links)

	switch {
	case refused(err):
		return streamLinks{}, fmt.Errorf("open %s: %w: %w", ref, errUnavailable, err)
	case err != nil:
		return streamLinks{}, fmt.Errorf("open %s: %w", ref, err)
	default:
		return links, nil
	}
}

// media resolves a stream link to the signed CDN address it redirects to, sending the account's
// token to the API's host alone. A link SoundCloud names off the API's host is already such an
// address.
//
// Parameters:
//   - ctx: bounds the calls.
//   - raw: the stream link.
//
// Returns:
//   - *[url.URL]: the CDN address, which includes its signature and is kept in memory alone.
//   - error: an error for an address that is not https, an error saying SoundCloud does not stream
//     the track for a link the API refuses, [auth.ErrBadResponse] for an answer without a redirect,
//     or the API call's other failure, such as [auth.ErrSignedOut] wrapped with [source.ErrSignIn].
func (a *api) media(ctx context.Context, raw string) (*url.URL, error) {
	target, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: a stream link does not parse", auth.ErrBadResponse)
	}

	if !a.onAPI(target) {
		return a.cdn(target)
	}

	var found *url.URL

	err = a.authorized(ctx, func(access secrets.Secret) error {
		found, err = a.redirect(ctx, target, access)

		return err
	})

	switch {
	case errors.Is(err, errNotFound), errors.Is(err, errForbidden):
		return nil, fmt.Errorf("%w: %w", errUnavailable, err)
	case err != nil:
		return nil, err
	default:
		return a.cdn(found)
	}
}
