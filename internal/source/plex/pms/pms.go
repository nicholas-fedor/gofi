// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// MediaServer talks to one Plex Media Server.
type MediaServer struct {
	// http sends the requests.
	http *http.Client
	// base is the server's chosen connection.
	base *url.URL
	// token is the server's access token.
	token secrets.Secret
	// id introduces gofi.
	id Identity
}

// Section is a library on the server.
type Section struct {
	// Key identifies the section.
	Key string `json:"key"`
	// Title is the library's name.
	Title string `json:"title"`
	// Type is the library type, artist for music.
	Type string `json:"type"`
	// ContentChangedAt changes when the library's content does, as the server counts it.
	ContentChangedAt int64 `json:"contentChangedAt"`
	// ScannedAt is when the server last scanned the library, in epoch seconds.
	ScannedAt int64 `json:"scannedAt"`
	// Refreshing reports whether the server scans the library now.
	Refreshing bool `json:"refreshing"`
}

// Media is one encoding of a track.
type Media struct {
	// AudioCodec is the encoding's codec, such as "flac", or "".
	AudioCodec string `json:"audioCodec"`
	// Part lists the files of the encoding.
	Part []Part `json:"Part"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Bitrate is the encoding's bitrate in kilobits per second, or 0. Listings include it.
	Bitrate int `json:"bitrate"`
}

// Part is one file of a track.
type Part struct {
	// Key is the path that streams the file.
	Key string `json:"key"`
	// Container is the file format, such as "flac".
	Container string `json:"container"`
	// Stream lists the file's streams. The server lists them for an item's own metadata, and
	// may leave them out of listings.
	Stream []Stream `json:"Stream"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Size is the file size in bytes.
	Size int64 `json:"size"`
}

// Stream is one stream of a file.
type Stream struct {
	// Codec is the stream's codec, such as "flac", or "".
	Codec string `json:"codec"`
	// StreamType is the kind of stream, where 2 is audio and 4 is lyrics.
	StreamType int `json:"streamType"`
	// ID identifies the stream on the server.
	ID int `json:"id"`
	// BitDepth is the number of bits per sample, or 0.
	BitDepth int `json:"bitDepth"`
	// SamplingRate is the number of samples per second, or 0.
	SamplingRate int `json:"samplingRate"`
	// Bitrate is the stream's bitrate in kilobits per second, or 0.
	Bitrate int `json:"bitrate"`
	// Gain is the track's gain in dB from the server's loudness analysis, which brings its
	// loudness to -18 LUFS, the ReplayGain reference.
	Gain Level `json:"gain"`
	// AlbumGain is the gain of the track's album in dB.
	AlbumGain Level `json:"albumGain"`
	// Peak is the track's peak, where 1 is full scale.
	Peak Level `json:"peak"`
	// AlbumPeak is the peak of the track's album.
	AlbumPeak Level `json:"albumPeak"`
}

// flexString decodes an ID Plex sends as a number or a string.
type flexString string

// container is the wrapper around every server response.
type container struct {
	// MediaContainer holds the response.
	MediaContainer mediaContainer `json:"MediaContainer"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// mediaContainer is the body of a server response.
type mediaContainer struct {
	// MachineIdentifier is the server's ID.
	MachineIdentifier string `json:"machineIdentifier"`
	// Version is the server version.
	Version string `json:"version"`
	// Token is a transient token, in a security/token response.
	Token string `json:"token"`
	// Directory lists sections.
	Directory []Section `json:"Directory"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// musicSection is the section type of music libraries, named for the artists at their top.
const musicSection = ItemArtist

// The kinds of streams, as [Stream.StreamType] names them.
const (
	// streamAudio is the kind of audio streams.
	streamAudio = 2
	// streamLyrics is the kind of lyrics streams.
	streamLyrics = 4
)

// NewMediaServer returns a client for a server at one of its connections.
//
// Parameters:
//   - client: the HTTP client. The client keeps a copy from [httpx.Guard], because every
//     request has the token in its headers.
//   - rawURL: the connection's address.
//   - clientID: the stable client identifier.
//   - token: the server's access token.
//
// Returns:
//   - *Server: the client.
//   - error: [ErrBadResponse] for an address that is not http or https.
func NewMediaServer(client *http.Client, rawURL, clientID string, token secrets.Secret) (*MediaServer, error) {
	base, err := url.Parse(strings.TrimRight(rawURL, "/"))
	if err != nil || (base.Scheme != SchemeHTTP && base.Scheme != SchemeHTTPS) || base.Host == "" {
		return nil, fmt.Errorf("server address %q: %w", rawURL, ErrBadResponse)
	}

	base.RawQuery, base.User = "", nil

	return &MediaServer{http: httpx.Guard(client), base: base, token: token, id: Identity{ClientID: clientID}}, nil
}

// FileRange opens part of a track's file by its part key: bytes first through last, with the
// token in a header and never in the URL.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must not end before the read does.
//   - partKey: the part key, such as /library/parts/7/1700000000/file.flac.
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the file.
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status, whose body the caller closes.
//   - error: [ErrExpired], [ErrNotFound], [ErrInsecure], or the request failure.
func (s *MediaServer) FileRange(ctx context.Context, partKey string, first, last int64) (*http.Response, error) {
	//nolint:gosec // The part key is the path the server gave for its own file, asked of that server.
	req, err := newRequest(ctx, s.id, http.MethodGet, s.base.JoinPath(partKey), s.token)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Range", httpx.RangeHeader(first, last))

	return exchange(s.http, req)
}

// Identity returns the server's machine identifier and version.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - string: the machine identifier.
//   - string: the server version.
//   - error: the call failure.
//
//nolint:nonamedreturns // Same-type returns need names.
func (s *MediaServer) Identity(ctx context.Context) (machineID, serverVersion string, err error) {
	var result container

	err = GetJSON(ctx, s.http, s.id, http.MethodGet, s.base.JoinPath("identity"), s.token, &result)
	if err != nil {
		return "", "", err
	}

	return result.MediaContainer.MachineIdentifier, result.MediaContainer.Version, nil
}

// MusicSections returns the server's music libraries.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []Section: the music libraries.
//   - error: the call failure.
func (s *MediaServer) MusicSections(ctx context.Context) ([]Section, error) {
	var result container

	target := s.base.JoinPath("library", "sections", "all")

	err := GetJSON(ctx, s.http, s.id, http.MethodGet, target, s.token, &result)
	if err != nil {
		return nil, err
	}

	music := make([]Section, 0, len(result.MediaContainer.Directory))

	for _, section := range result.MediaContainer.Directory {
		if section.Type == musicSection {
			music = append(music, section)
		}
	}

	return music, nil
}

// Stream opens a track's file as it is stored on the server.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must not end before the read does.
//   - partKey: the part's key, such as /library/parts/12/1700000000/file.flac.
//
// Returns:
//   - [io.ReadCloser]: the audio, which the caller closes.
//   - error: the request failure.
func (s *MediaServer) Stream(ctx context.Context, partKey string) (io.ReadCloser, error) {
	target := s.base.JoinPath(partKey) //nolint:gosec // The server gave the part key for its own file.

	resp, err := do(ctx, s.http, s.id, http.MethodGet, target, s.token)
	if err != nil {
		return nil, err
	}

	return resp.Body, nil
}

// Transient returns a server that uses a transient token instead of this one. The server issues
// it and knows it locally, so it never asks plex.tv about it the way it does about account
// tokens. It has the same access and lasts up to 48 hours. It ends when the server restarts.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - *Server: the same server with the transient token.
//   - error: [ErrExpired] when this token is refused, or the call failure.
func (s *MediaServer) Transient(ctx context.Context) (*MediaServer, error) {
	target := s.base.JoinPath("security", "token")

	target.RawQuery = url.Values{"type": {"delegation"}, "scope": {"all"}}.Encode()

	var result container

	err := GetJSON(ctx, s.http, s.id, http.MethodPost, target, s.token, &result)
	if err != nil {
		return nil, err
	}

	if result.MediaContainer.Token == "" {
		return nil, fmt.Errorf("transient token: %w", ErrBadResponse)
	}

	transient := *s

	transient.token = secrets.New(result.MediaContainer.Token)

	return &transient, nil
}

// UnmarshalJSON accepts a number or a string.
//
// Parameters:
//   - raw: the JSON value.
//
// Returns:
//   - error: a value that is neither.
func (f *flexString) UnmarshalJSON(raw []byte) error {
	var value any

	err := json.Unmarshal(raw, &value)
	if err != nil {
		return fmt.Errorf("decode ID: %w", err)
	}

	switch v := value.(type) {
	case string:
		*f = flexString(v)
	case float64:
		*f = flexString(strconv.FormatInt(int64(v), 10))
	case nil:
		*f = ""
	default:
		return fmt.Errorf("decode ID %s: %w", raw, ErrBadResponse)
	}

	return nil
}
