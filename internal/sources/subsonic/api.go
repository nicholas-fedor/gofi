// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/url"
	"strings"
	"time"
)

// Server describes the server a ping reached.
type Server struct {
	// Type names the server software, such as navidrome, or "" when it does not say.
	Type string
	// Version is the server software's version, or "".
	Version string
	// API is the Subsonic API version it speaks.
	API string
	// OpenSubsonic reports support for the OpenSubsonic extensions.
	OpenSubsonic bool
}

// Song is one track on the server.
type Song struct {
	// ID identifies the song on the server.
	ID string `json:"id"`
	// Title is the track title.
	Title string `json:"title"`
	// Album is the album title.
	Album string `json:"album"`
	// Artist is the track artist.
	Artist string `json:"artist"`
	// DisplayAlbumArtist is the album artist, from OpenSubsonic servers.
	DisplayAlbumArtist string `json:"displayAlbumArtist"`
	// Genre is the genre, or "".
	Genre string `json:"genre"`
	// Suffix is the file extension, such as flac.
	Suffix string `json:"suffix"`
	// ContentType is the file's media type.
	ContentType string `json:"contentType"`
	// Size is the file size in bytes.
	Size int64 `json:"size"`
	// Duration is the length in seconds.
	Duration int `json:"duration"`
	// Track is the track number, or 0.
	Track int `json:"track"`
	// DiscNumber is the disc number, or 0.
	DiscNumber int `json:"discNumber"`
	// Year is the release year, or 0.
	Year int `json:"year"`
	// BitDepth is the number of bits per sample, from OpenSubsonic servers, or 0.
	BitDepth int `json:"bitDepth"`
	// SamplingRate is the number of samples per second, from OpenSubsonic servers, or 0.
	SamplingRate int `json:"samplingRate"`
	// BitRate is the file's bitrate in kilobits per second, or 0.
	BitRate int `json:"bitRate"`
}

// Stream is an open song stream.
type Stream struct {
	// Body is the audio, which the caller closes.
	Body io.ReadCloser
	// ContentType is the media type the server sent.
	ContentType string
}

// Codec names the song's file format in upper case, such as FLAC: its suffix, or the subtype of
// its media type when the server sends no suffix, with audio/mpeg named MP3.
//
// Returns:
//   - string: the name, or "" when the server sends neither.
func (s *Song) Codec() string {
	if s.Suffix != "" {
		return strings.ToUpper(s.Suffix)
	}

	mediaType, _, err := mime.ParseMediaType(s.ContentType)
	if err != nil {
		return ""
	}

	_, subtype, _ := strings.Cut(mediaType, "/")

	subtype = strings.TrimPrefix(subtype, "x-")

	if subtype == "mpeg" {
		return "MP3"
	}

	return strings.ToUpper(subtype)
}

// Length returns the song's length.
//
// Returns:
//   - [time.Duration]: the length, or 0 when unknown.
func (s *Song) Length() time.Duration {
	return time.Duration(s.Duration) * time.Second
}

// Ping checks that the server answers and accepts the credentials.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - Server: what the server says about itself.
//   - error: [ErrBadCredentials], [ErrTokenUnsupported], or the call failure.
func (c *Client) Ping(ctx context.Context) (Server, error) {
	resp, err := c.call(ctx, "ping", nil)
	if err != nil {
		return Server{}, err
	}

	return Server{Type: resp.Type, Version: resp.ServerVersion, API: resp.Version, OpenSubsonic: resp.OpenSubsonic}, nil
}

// Stream opens a song's audio as the original file, without transcoding.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must outlive the read.
//   - id: the song ID.
//
// Returns:
//   - *Stream: the stream, which the caller closes.
//   - error: an [*APIError] when the server answered with an error, or the request failure.
func (c *Client) Stream(ctx context.Context, id string) (*Stream, error) {
	resp, err := c.get(ctx, "stream", url.Values{"id": {id}, "format": {"raw"}})
	if err != nil {
		return nil, err
	}

	contentType := resp.Header.Get("Content-Type")

	// Errors come back as a JSON or XML body instead of audio.
	mediaType, _, parseErr := mime.ParseMediaType(contentType)
	if parseErr != nil {
		mediaType = ""
	}

	if mediaType == "application/json" || mediaType == "text/xml" || mediaType == "application/xml" {
		defer func() { _ = resp.Body.Close() }()

		_, err = decode(resp.Body, "stream")
		if err == nil {
			err = fmt.Errorf("stream: %w", ErrBadResponse)
		}

		return nil, err
	}

	return &Stream{Body: resp.Body, ContentType: contentType}, nil
}
