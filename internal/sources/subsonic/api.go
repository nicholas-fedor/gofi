// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/url"
	"strconv"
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
	// Created is when the server added the song, in RFC 3339 form.
	Created string `json:"created"`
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
}

// ScanStatus is the state of the server's library scan.
type ScanStatus struct {
	// LastScan is when the last scan finished, in RFC 3339 form, or "" when the server does not
	// say. Navidrome reports it.
	LastScan string `json:"lastScan"`
	// Count is how many items the server has scanned.
	Count int `json:"count"`
	// Scanning reports whether a scan is running.
	Scanning bool `json:"scanning"`
}

// Stream is an open song stream.
type Stream struct {
	// Body is the audio, which the caller closes.
	Body io.ReadCloser
	// ContentType is the media type the server sent.
	ContentType string
}

// Added returns when the server added the song.
//
// Returns:
//   - [time.Time]: the time, or the zero time when the server did not say.
func (s *Song) Added() time.Time {
	added, err := time.Parse(time.RFC3339, s.Created)
	if err != nil {
		return time.Time{}
	}

	return added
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

// Scan returns the state of the server's library scan, which tells a sync whether anything
// could have changed since the last one.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - ScanStatus: the scan state, empty when the server sends none.
//   - error: the call failure.
func (c *Client) Scan(ctx context.Context) (ScanStatus, error) {
	resp, err := c.call(ctx, "getScanStatus", nil)
	if err != nil {
		return ScanStatus{}, err
	}

	if resp.ScanStatus == nil {
		return ScanStatus{}, nil
	}

	return *resp.ScanStatus, nil
}

// Songs returns one page of every song on the server, through a search3 call with an empty
// query, which Navidrome and other OpenSubsonic servers answer with the whole library.
//
// Parameters:
//   - ctx: bounds the call.
//   - offset: how many songs to skip.
//   - count: the page size.
//
// Returns:
//   - []Song: the page, shorter than count at the end.
//   - error: the call failure.
func (c *Client) Songs(ctx context.Context, offset, count int) ([]Song, error) {
	params := url.Values{
		"query":       {""},
		"artistCount": {"0"},
		"albumCount":  {"0"},
		"songCount":   {strconv.Itoa(count)},
		"songOffset":  {strconv.Itoa(offset)},
	}

	resp, err := c.call(ctx, "search3", params)
	if err != nil {
		return nil, err
	}

	if resp.SearchResult3 == nil {
		return nil, nil
	}

	return resp.SearchResult3.Song, nil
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
