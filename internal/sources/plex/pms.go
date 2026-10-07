// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Server talks to one Plex Media Server.
type Server struct {
	// http sends the requests.
	http *http.Client
	// base is the server's chosen connection.
	base *url.URL
	// token is the server's access token.
	token secrets.Secret
	// id introduces gofi.
	id identity
}

// Section is a library on the server.
type Section struct {
	// Key identifies the section.
	Key string `json:"key"`
	// Title is the library's name.
	Title string `json:"title"`
	// Type is the library type, artist for music.
	Type string `json:"type"`
	// ScannedAt is when the library was last scanned, in epoch seconds.
	ScannedAt int64 `json:"scannedAt"`
	// ContentChangedAt is when the library's content last changed, in epoch seconds.
	ContentChangedAt int64 `json:"contentChangedAt"`
	// Refreshing reports a scan in progress.
	Refreshing flexBool `json:"refreshing"`
}

// Track is one track in a music library.
type Track struct {
	// RatingKey identifies the track.
	RatingKey flexString `json:"ratingKey"`
	// Title is the track title.
	Title string `json:"title"`
	// GrandparentTitle is the album artist.
	GrandparentTitle string `json:"grandparentTitle"`
	// ParentTitle is the album.
	ParentTitle string `json:"parentTitle"`
	// OriginalTitle is the track artist when it differs from the album artist.
	OriginalTitle string `json:"originalTitle"`
	// Media lists the track's files.
	Media []Media `json:"Media"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Duration is the length in milliseconds.
	Duration int64 `json:"duration"`
	// AddedAt is when the server added the track, in epoch seconds.
	AddedAt int64 `json:"addedAt"`
	// Index is the track number.
	Index int `json:"index"`
	// ParentIndex is the disc number.
	ParentIndex int `json:"parentIndex"`
	// Year is the track's own release year, or 0.
	Year int `json:"year"`
	// ParentYear is the album's release year, or 0.
	ParentYear int `json:"parentYear"`
}

// Media is one encoding of a track.
type Media struct {
	// Part lists the files of the encoding.
	Part []Part `json:"Part"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// Part is one file of a track.
type Part struct {
	// Key is the path that streams the file.
	Key string `json:"key"`
	// Container is the file format, such as flac.
	Container string `json:"container"`
	// Size is the file size in bytes.
	Size int64 `json:"size"`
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
	// Metadata lists items.
	Metadata []Track `json:"Metadata"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// TotalSize is the number of items across all pages.
	TotalSize int `json:"totalSize"`
}

// Plex library constants.
const (
	// MusicSection is the section type of music libraries.
	MusicSection = "artist"
	// trackType is the item type of tracks.
	trackType = "10"
)

// NewServer returns a client for a server at one of its connections.
//
// Parameters:
//   - client: the HTTP client.
//   - rawURL: the connection's address.
//   - clientID: the stable client identifier.
//   - token: the server's access token.
//
// Returns:
//   - *Server: the client.
//   - error: [ErrBadResponse] for an address that is not http or https.
func NewServer(client *http.Client, rawURL, clientID string, token secrets.Secret) (*Server, error) {
	base, err := url.Parse(strings.TrimRight(rawURL, "/"))
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, fmt.Errorf("server address %q: %w", rawURL, ErrBadResponse)
	}

	base.RawQuery, base.User = "", nil

	return &Server{http: client, base: base, token: token, id: identity{clientID: clientID}}, nil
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
func (s *Server) Identity(ctx context.Context) (machineID, serverVersion string, err error) {
	var result container

	err = getJSON(ctx, s.http, s.id, http.MethodGet, s.base.JoinPath("identity"), s.token, nil, &result)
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
func (s *Server) MusicSections(ctx context.Context) ([]Section, error) {
	var result container

	target := s.base.JoinPath("library", "sections", "all")

	err := getJSON(ctx, s.http, s.id, http.MethodGet, target, s.token, nil, &result)
	if err != nil {
		return nil, err
	}

	music := make([]Section, 0, len(result.MediaContainer.Directory))

	for _, section := range result.MediaContainer.Directory {
		if section.Type == MusicSection {
			music = append(music, section)
		}
	}

	return music, nil
}

// Stream opens a track's file as it is stored on the server.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must outlive the read.
//   - partKey: the part's key, such as /library/parts/12/1700000000/file.flac.
//
// Returns:
//   - [io.ReadCloser]: the audio, which the caller closes.
//   - error: the request failure.
func (s *Server) Stream(ctx context.Context, partKey string) (io.ReadCloser, error) {
	target := s.base.JoinPath(partKey)

	resp, err := do(ctx, s.http, s.id, http.MethodGet, target, s.token, nil)
	if err != nil {
		return nil, err
	}

	return resp.Body, nil
}

// Tracks returns one page of a music library's tracks.
//
// Parameters:
//   - ctx: bounds the call.
//   - sectionKey: the library's key.
//   - start: how many tracks to skip.
//   - size: the page size.
//
// Returns:
//   - []Track: the page.
//   - int: the number of tracks in the library.
//   - error: the call failure.
func (s *Server) Tracks(ctx context.Context, sectionKey string, start, size int) ([]Track, int, error) {
	target := s.base.JoinPath("library", "sections", sectionKey, "all")

	target.RawQuery = url.Values{
		"type":                   {trackType},
		"sort":                   {"titleSort"},
		"X-Plex-Container-Start": {strconv.Itoa(start)},
		"X-Plex-Container-Size":  {strconv.Itoa(size)},
	}.Encode()

	var result container

	err := getJSON(ctx, s.http, s.id, http.MethodGet, target, s.token, nil, &result)
	if err != nil {
		return nil, 0, err
	}

	return result.MediaContainer.Metadata, result.MediaContainer.TotalSize, nil
}

// Transient returns a server that uses a transient token instead of this one. The server issues
// it and knows it locally, so it never asks plex.tv about it the way it does about account
// tokens. It has the same access, lasts up to 48 hours and ends when the server restarts.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - *Server: the same server with the transient token.
//   - error: [ErrExpired] when this token is refused, or the call failure.
func (s *Server) Transient(ctx context.Context) (*Server, error) {
	target := s.base.JoinPath("security", "token")

	target.RawQuery = url.Values{"type": {"delegation"}, "scope": {"all"}}.Encode()

	var result container

	err := getJSON(ctx, s.http, s.id, http.MethodPost, target, s.token, nil, &result)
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

// Added returns when the server added the track.
//
// Returns:
//   - [time.Time]: the time, or the zero time when the server did not say.
func (t *Track) Added() time.Time {
	if t.AddedAt == 0 {
		return time.Time{}
	}

	return time.Unix(t.AddedAt, 0)
}

// Artist returns the track artist: the original title when the track has one, or the album
// artist.
//
// Returns:
//   - string: the artist.
func (t *Track) Artist() string {
	if t.OriginalTitle != "" {
		return t.OriginalTitle
	}

	return t.GrandparentTitle
}

// File returns the track's first file.
//
// Returns:
//   - Part: the file.
//   - bool: whether the track has a file.
func (t *Track) File() (Part, bool) {
	for _, media := range t.Media {
		if len(media.Part) > 0 {
			return media.Part[0], true
		}
	}

	return Part{}, false
}

// Length returns the track's length.
//
// Returns:
//   - [time.Duration]: the length.
func (t *Track) Length() time.Duration {
	return time.Duration(t.Duration) * time.Millisecond
}

// ReleaseYear returns the track's year, or the album's when the track has none.
//
// Returns:
//   - int: the year, or 0.
func (t *Track) ReleaseYear() int {
	if t.Year != 0 {
		return t.Year
	}

	return t.ParentYear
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
