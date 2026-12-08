// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/stream/hls"
	"github.com/nicholas-fedor/gofi/internal/stream/hls/playlist"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"
)

// Streaming a station over HLS.
const (
	// playlistExtension ends the path of an HLS playlist that a server sends with a media type
	// of no help, such as text/plain.
	playlistExtension = ".m3u8"
	// bitsPerKilobit turns a bandwidth in bits per second into kbps.
	bitsPerKilobit = 1000
)

var (
	// errEnded ends a station whose HLS playlist ended, such as a finished event. Such a station
	// did not lose its connection, so it is not opened again.
	errEnded = errors.New("the station's stream ended")
	// errNotHLS is wrapped in the unsupported station format failure for a playlist that is not HLS,
	// such as an M3U list of stream addresses.
	errNotHLS = errors.New("the station sent a playlist that is not HLS")
)

// connectHLS plays a station whose response is an HLS playlist. The HLS reader follows the
// playlist and fetches its segments on the read-ahead's goroutine. The decoder and the audio
// thread below it wait only on memory. The segments have no ICY metadata. Their titles come from
// their ID3 tags or EXTINF tags, and are cleaned as a station's headers are. The stream redials
// when a reload of its playlist or a segment fails, as a dropped connection does. It ends with an
// error once a playlist that ends has played out, and is not opened again.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the station's stream URL.
//   - resp: the station's answer, holding the playlist.
//   - feed: receives the titles, the station's feed across its redials.
//
// Returns:
//   - *connection: the connection, whose stream is named for the decoder its segments need.
//   - error: the unsupported station format failure for a playlist that is not HLS, or the HLS
//     reader's refusal, such as [playlist.ErrEncrypted].
func (s *Source) connectHLS(
	ctx context.Context, ref string, resp *http.Response, feed *audio.LiveFeed,
) (*connection, error) {
	opts := hls.Options{
		Title: func(title string) {
			if title = format.CleanText(title, maxText); title != "" {
				feed.Set(audio.OnAir{Title: title, Art: ""})
			}
		},
		UserAgent:  build.UserAgent(),
		Start:      0,
		Fragmented: false,
	}

	// The playlist's segments keep to the network the station is on.
	stream, err := hls.OpenResponse(httpx.WithOrigin(ctx, ref), s.http, resp, opts)

	switch {
	case errors.Is(err, playlist.ErrNotHLS):
		return nil, fmt.Errorf("%w: %w", errUnknownFormat, errNotHLS)
	case err != nil:
		return nil, fmt.Errorf("open HLS stream: %w", err)
	default:
	}

	// Each segment must arrive within its deadline of 30 seconds to 2 minutes, so a station that
	// stops sending ends the read, and the stream redials, without a stall guard. A guard of its
	// own would cut off a live playlist that waits longer than 20 seconds for its next segment.
	ahead := readahead.New(stream, 0)
	opened := &audio.Stream{
		Body: ahead, Codec: stream.Encoding(), Path: "", Start: 0, Length: 0,
		Redial: func(ctx context.Context) (*audio.Stream, error) {
			if stream.Ended() {
				return nil, errEnded
			}

			return s.redial(ctx, ref, feed)
		}, Live: feed,
	}

	info := audio.Live{
		Name: "", Genre: "", Description: "",
		Format: audio.Format{
			Codec: stream.Codec(), BitDepth: 0, SampleRate: 0, Bitrate: hlsKbps(stream.Bandwidth()),
		},
		Variable: false, ICY: false,
	}

	return &connection{stream: opened, ahead: ahead, info: info}, nil
}

// playlistResponse reports whether a station's response may be an HLS playlist. It may be one
// when its media type is a playlist's. It may also be one when its path ends in ".m3u8" and its
// media type is not a type of audio that gofi decodes.
//
// Parameters:
//   - resp: the station's answer.
//
// Returns:
//   - bool: whether the answer may be an HLS playlist.
func playlistResponse(resp *http.Response) bool {
	contentType := resp.Header.Get("Content-Type")
	if hls.IsPlaylistType(contentType) {
		return true
	}

	if audio.CodecForMIME(contentType) != audio.CodecUnknown || resp.Request == nil || resp.Request.URL == nil {
		return false
	}

	return strings.EqualFold(path.Ext(resp.Request.URL.Path), playlistExtension)
}

// hlsKbps turns an HLS variant's bandwidth into a bitrate to show.
//
// Parameters:
//   - bandwidth: the bandwidth in bits per second, or 0 when unknown.
//
// Returns:
//   - int: the bitrate in kbps, or 0 when unknown or past any audio a station streams.
func hlsKbps(bandwidth int64) int {
	kbps := bandwidth / bitsPerKilobit
	if kbps <= 0 || kbps > maxKbps {
		return 0
	}

	return int(kbps)
}
