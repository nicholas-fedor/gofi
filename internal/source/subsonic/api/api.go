// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// Software describes the server software that answered a ping.
type Software struct {
	// Type names the server software, such as "navidrome", or "" when it does not say.
	Type string
	// Version is the server software's version, or "".
	Version string
	// API is the Subsonic API version it speaks.
	API string
	// OpenSubsonic reports support for the OpenSubsonic extensions.
	OpenSubsonic bool
}

// response is the body of every response, with the fields of the calls gofi makes.
type response struct {
	// Error is set when Status is failed.
	Error *APIError `json:"error"`
	// SearchResult3 holds search3 results.
	SearchResult3 *searchResult `json:"searchResult3"`
	// AlbumList2 holds getAlbumList2 results.
	AlbumList2 *albumList `json:"albumList2"`
	// Genres holds the getGenres list.
	Genres *genreList `json:"genres"`
	// Album holds a getAlbum result.
	Album *albumWithSongs `json:"album"`
	// Artist holds a getArtist result.
	Artist *artistWithAlbums `json:"artist"`
	// Artists holds the getArtists index.
	Artists *artistIndex `json:"artists"`
	// Playlists holds the getPlaylists list.
	Playlists *playlistList `json:"playlists"`
	// Playlist holds a getPlaylist result.
	Playlist *playlistWithSongs `json:"playlist"`
	// Song holds a getSong result.
	Song *Song `json:"song"`
	// LyricsList holds a getLyricsBySongId result.
	LyricsList *lyricsList `json:"lyricsList"`
	// Lyrics holds a getLyrics result.
	Lyrics *plainLyrics `json:"lyrics"`
	// ScanStatus holds a getScanStatus result.
	ScanStatus *ScanStatus `json:"scanStatus"`
	// Starred2 holds the getStarred2 list.
	Starred2 *Starred `json:"starred2"`
	// header holds the HTTP response headers, which the client adds to the decoded answer because
	// they are not part of the JSON body. Navidrome sends a list's total in one.
	header http.Header
	// Status is ok or failed.
	Status string `json:"status"`
	// Version is the API version the server speaks.
	Version string `json:"version"`
	// Type names the server software, such as "navidrome".
	Type string `json:"type"`
	// ServerVersion is the server software's version.
	ServerVersion string `json:"serverVersion"`
	// Extensions lists the OpenSubsonic extensions the server supports.
	//nolint:tagliatelle // The OpenSubsonic wire format names it so.
	Extensions []extension `json:"openSubsonicExtensions"`
	// OpenSubsonic reports support for the OpenSubsonic extensions.
	OpenSubsonic bool `json:"openSubsonic"`
}

// ScanStatus is how a server's library scan stands.
type ScanStatus struct {
	// LastScan is when the last scan ended, as Navidrome sends it, or "" from a server that does
	// not say.
	LastScan string `json:"lastScan"`
	// Count is how many items the server has scanned.
	Count int `json:"count"`
	// Scanning reports whether a scan runs now.
	Scanning bool `json:"scanning"`
}

// Song is one track on the server.
type Song struct {
	// ReplayGain is the song's loudness data, from OpenSubsonic servers.
	ReplayGain ReplayGain `json:"replayGain"`
	// ID identifies the song on the server.
	ID string `json:"id"`
	// Title is the track title.
	Title string `json:"title"`
	// SortName is the title the server sorts the song under, from OpenSubsonic servers, or "".
	SortName string `json:"sortName"`
	// Album is the album title.
	Album string `json:"album"`
	// AlbumID identifies the song's album on the server, as the album listings name it, or "".
	AlbumID string `json:"albumId"`
	// Artist is the track artist.
	Artist string `json:"artist"`
	// ArtistID identifies the song's artist on the server, or "" when the server does not say.
	ArtistID string `json:"artistId"`
	// DisplayAlbumArtist is the album artist, from OpenSubsonic servers.
	DisplayAlbumArtist string `json:"displayAlbumArtist"`
	// Genre is the genre, or "".
	Genre string `json:"genre"`
	// Suffix is the file extension, such as "flac".
	Suffix string `json:"suffix"`
	// ContentType is the file's media type.
	ContentType string `json:"contentType"`
	// Played is when the user last played the song in ISO 8601, from OpenSubsonic servers, or "".
	Played string `json:"played"`
	// Created is when the server added the song in ISO 8601, or "". It stays text so that a
	// server's odd date cannot fail the whole response.
	Created string `json:"created"`
	// Starred is when the user marked the song as a favorite in ISO 8601, or "" for a song that is no
	// favorite. It stays text so that a server's odd date cannot fail the whole response.
	Starred string `json:"starred"`
	// AlbumArtists are the song's album artists, from OpenSubsonic servers, of which only the IDs
	// and names are read.
	AlbumArtists []Artist `json:"albumArtists"`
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
	// PlayCount is how many times the user played the song, or 0 when the server does not say.
	PlayCount int `json:"playCount"`
}

// ReplayGain is a song's loudness data, as OpenSubsonic servers send it. Each value is nil when
// the server leaves it out. The baseGain field is not read. It is the Opus header's output gain,
// which the decoder already applies. The fallbackGain field is not read either, because gofi's
// own audio.replaygain_fallback setting covers songs without gains.
type ReplayGain struct {
	// TrackGain is the track gain in dB.
	TrackGain *float64 `json:"trackGain,omitempty"`
	// AlbumGain is the album gain in dB.
	AlbumGain *float64 `json:"albumGain,omitempty"`
	// TrackPeak is the track peak, where 1 is full scale.
	TrackPeak *float64 `json:"trackPeak,omitempty"`
	// AlbumPeak is the album peak, where 1 is full scale.
	AlbumPeak *float64 `json:"albumPeak,omitempty"`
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
//   - [time.Time]: the time, or the zero time when the server did not say or sent a date that
//     is not RFC 3339.
func (s *Song) Added() time.Time {
	return parseDate(s.Created)
}

// AlbumArtistID returns the ID of the song's album artist, as the artist listings name it: the
// first album artist an OpenSubsonic server sends, or else the song's artist.
//
// Returns:
//   - string: the ID, or "" when the server names none.
func (s *Song) AlbumArtistID() string {
	if len(s.AlbumArtists) > 0 && s.AlbumArtists[0].ID != "" {
		return s.AlbumArtists[0].ID
	}

	return s.ArtistID
}

// Codec names the song's file format in upper case, such as FLAC. It is the song's suffix, or
// the subtype of its media type when the server sends no suffix. It names audio/mpeg MP3.
//
// Returns:
//   - string: the name, or "" when the suffix is empty and the media type gives no subtype.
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

// LastPlayed returns when the user last played the song.
//
// Returns:
//   - [time.Time]: the time, or the zero time when the server does not say, as a plain Subsonic
//     server does not, or sends a date that is not RFC 3339.
func (s *Song) LastPlayed() time.Time {
	return parseDate(s.Played)
}

// Length returns the song's length.
//
// Returns:
//   - [time.Duration]: the length, or 0 when unknown, negative or too long for a duration.
func (s *Song) Length() time.Duration {
	length, ok := audio.FrameTime(int64(s.Duration), 1)
	if !ok {
		return 0
	}

	return length
}

// StarredAt returns when the user marked the song as a favorite.
//
// Returns:
//   - [time.Time]: the time, or the zero time for a song that is no favorite or a date that is
//     not RFC 3339.
func (s *Song) StarredAt() time.Time {
	return parseDate(s.Starred)
}

// String names the server's software and version.
//
// Returns:
//   - string: the name, such as "navidrome 0.53.3". It is the software alone when the server
//     gives no version, or "Subsonic API 1.16.1" when the server does not say what software it is.
func (s Software) String() string {
	if s.Type == "" {
		return "Subsonic API " + s.API
	}

	if s.Version == "" {
		return s.Type
	}

	return s.Type + " " + s.Version
}

// Ping checks that the server answers and accepts the credentials.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - Software: what the server says about itself.
//   - error: a sign-in failure that matches [source.ErrSignIn], such as a refusal of the
//     credentials, or the call failure.
func (c *Client) Ping(ctx context.Context) (Software, error) {
	resp, err := c.call(ctx, "ping", nil)
	if err != nil {
		return Software{}, err
	}

	return Software{
		Type: resp.Type, Version: resp.ServerVersion, API: resp.Version, OpenSubsonic: resp.OpenSubsonic,
	}, nil
}

// Stream opens a song's audio as the original file, without transcoding.
//
// Parameters:
//   - ctx: bounds the whole stream, and must not end before the read does.
//   - id: the song ID.
//
// Returns:
//   - *Stream: the stream, which the caller closes.
//   - error: an [*APIError] when the server answered with an error, or the request failure.
func (c *Client) Stream(ctx context.Context, id string) (*Stream, error) {
	//nolint:bodyclose // failure closes an error body, and the caller closes the stream.
	resp, err := c.get(ctx, "stream", url.Values{"id": {id}, "format": {"raw"}})
	if err != nil {
		return nil, err
	}

	contentType := resp.Header.Get("Content-Type")

	// Errors come back as a JSON or XML body instead of audio.
	if errorBody(contentType) {
		return nil, failure(resp.Body, "stream")
	}

	return &Stream{Body: resp.Body, ContentType: contentType}, nil
}

// errorBody reports whether a response's media type is the JSON or XML a server sends in place
// of a file when the call fails.
//
// Parameters:
//   - contentType: the Content-Type header, parameters allowed.
//
// Returns:
//   - bool: whether the body is an error in place of a file.
func errorBody(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}

	switch mediaType {
	case "application/json", "text/xml", "application/xml":
		return true
	default:
		return false
	}
}

// failure reads the error a server sent in place of a file, and closes the body.
//
// Parameters:
//   - body: the response body.
//   - method: the method name, for errors.
//
// Returns:
//   - error: the [*APIError] the server sent, or an error for a body without one.
func failure(body io.ReadCloser, method string) error {
	defer func() { _ = body.Close() }()

	_, err := decodeResponse(body, method)
	if err == nil {
		err = fmt.Errorf("%s: %w", method, errBadResponse)
	}

	return err
}

// NowPlaying tells the server that the song with id started playing, through the scrobble call
// with submission=false. The server shows it as playing now and counts no play.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the song ID.
//
// Returns:
//   - error: an [*APIError], an error for a response that is not Subsonic JSON, or the redacted
//     transport failure.
func (c *Client) NowPlaying(ctx context.Context, id string) error {
	_, err := c.call(ctx, "scrobble", url.Values{"id": {id}, "submission": {"false"}})

	return err
}

// Scrobble tells the server that the song with id counts as played, through the scrobble call
// with submission=true. The server adds one to the song's play count and records at as when it
// was played, which keeps a play that waited in a queue at its own time.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the song ID.
//   - at: when the play started.
//
// Returns:
//   - error: an [*APIError], an error for a response that is not Subsonic JSON, or the redacted
//     transport failure.
func (c *Client) Scrobble(ctx context.Context, id string, at time.Time) error {
	_, err := c.call(ctx, "scrobble", url.Values{
		"id":         {id},
		"time":       {strconv.FormatInt(at.UnixMilli(), 10)},
		"submission": {"true"},
	})

	return err
}
