// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Auth is the result of a password login.
type Auth struct {
	// Token is the access token that later requests send in place of the password.
	Token secrets.Secret
	// UserID identifies the user on the server.
	UserID string
	// UserName is the user's name as the server spells it.
	UserName string
}

// Info describes the server.
type Info struct {
	// Name is the server's name.
	Name string
	// Version is the Jellyfin version.
	Version string
}

// Item is one item on the server: a track, an album, an artist, a playlist or an entry of a
// playlist, which may be a video. Fields an item's kind does not have are empty.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type Item struct {
	// NormalizationGain is a track's gain in dB to the ReplayGain reference of -18 LUFS, or nil
	// when the server has none. It comes from the ReplayGain tags or the server's own loudness
	// scan. The server sends no peaks.
	NormalizationGain *float64 `json:"NormalizationGain"`
	// AlbumNormalizationGain is the gain of a track's album, or nil. Servers released from 2026
	// send it.
	AlbumNormalizationGain *float64 `json:"AlbumNormalizationGain"`
	// ID identifies the item.
	ID string `json:"Id"`
	// Name is the track or album title, or the artist's name.
	Name string `json:"Name"`
	// PlaylistItemID identifies a playlist's entry, for removing or moving it. It is "" for an
	// item that is not listed as a playlist's entry.
	PlaylistItemID string `json:"PlaylistItemId"`
	// Album is a track's album title.
	Album string `json:"Album"`
	// AlbumID identifies a track's album item, or "".
	AlbumID string `json:"AlbumId"`
	// AlbumArtist is the first album artist of a track or an album.
	AlbumArtist string `json:"AlbumArtist"`
	// Container is a track's file format, such as "flac". It can also list the formats the file
	// may be, such as "mov,mp4,m4a".
	Container string `json:"Container"`
	// DateCreated is when the server added the item in ISO 8601. The server sends it when the
	// request lists the field. It stays text so that an odd date cannot fail the whole response.
	DateCreated string `json:"DateCreated"`
	// Type is the item's kind, such as Audio for a track or MusicVideo for a video. Every listing
	// sends it.
	Type string `json:"Type"`
	// Artists names a track's artists.
	Artists []string `json:"Artists"`
	// Genres are the item's genres, when the request lists the field.
	Genres []string `json:"Genres"`
	// MediaStreams are the streams of a track's file, when the request lists the field.
	MediaStreams []MediaStream `json:"MediaStreams"`
	// ArtistItems are a track's artists, with the IDs of their artist items.
	ArtistItems []NameID `json:"ArtistItems"`
	// AlbumArtists are the album artists of a track or an album, with the IDs of their artist
	// items. An ID selects that artist's albums in [Client.Albums].
	AlbumArtists []NameID `json:"AlbumArtists"`
	// RunTimeTicks is the length in ticks of 100 nanoseconds. An album's is the sum of its tracks'
	// lengths.
	RunTimeTicks int64 `json:"RunTimeTicks"`
	// CumulativeRunTimeTicks is a playlist's length in ticks of 100 nanoseconds. It is 0 unless
	// the request lists the field.
	CumulativeRunTimeTicks int64 `json:"CumulativeRunTimeTicks"`
	// ChildCount is how many entries a playlist has. It is 0 unless the request lists the field.
	ChildCount int `json:"ChildCount"`
	// IndexNumber is a track's number on its disc, or 0.
	IndexNumber int `json:"IndexNumber"`
	// ParentIndexNumber is a track's disc number, or 0.
	ParentIndexNumber int `json:"ParentIndexNumber"`
	// ProductionYear is the release year, or 0.
	ProductionYear int `json:"ProductionYear"`
	// AlbumCount is how many albums an artist has, or 0. The server counts them only for a
	// request that includes item counts, so most responses give 0.
	AlbumCount int `json:"AlbumCount"`
}

// Stream is an open song stream.
type Stream struct {
	// Body is the audio, which the caller closes.
	Body io.ReadCloser
	// ContentType is the media type the server sent.
	ContentType string
}

// authUser is the user in an AuthenticateByName response.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type authUser struct {
	// ID identifies the user.
	ID string `json:"Id"`
	// Name is the user's name.
	Name string `json:"Name"`
}

// authResult is the AuthenticateByName response.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type authResult struct {
	// User is the logged-in user.
	User authUser `json:"User"`
	// AccessToken is the new token.
	AccessToken string `json:"AccessToken"`
}

// itemsResult is a listing response, from /Items or /Artists/AlbumArtists.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type itemsResult struct {
	// Items is the page of items.
	Items []Item `json:"Items"`
	// TotalRecordCount is how many items the whole listing has, when the request enables the count.
	TotalRecordCount int `json:"TotalRecordCount"`
}

// systemInfo is the System/Info response.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type systemInfo struct {
	// ServerName is the server's name.
	ServerName string `json:"ServerName"`
	// Version is the Jellyfin version.
	Version string `json:"Version"`
}

// The formats the server sends as they are. It transcodes anything else to MP3.
const (
	// StreamContainers lists the formats gofi decodes itself.
	StreamContainers = "flac,mp3,wav,ogg|vorbis"
	// FFmpegContainers adds the formats ffmpeg decodes while it is installed: Ogg of any codec,
	// MP4 audio such as ALAC and AAC, AIFF, Monkey's Audio and WavPack. An item's container may
	// list several formats, and the server matches any of them.
	FFmpegContainers = "flac,mp3,wav,ogg,m4a,mp4,mov,aif,aiff,ape,wv"
)

// Unit conversions of the values the server sends.
const (
	// ticksPerSecond converts Jellyfin's ticks of 100 nanoseconds.
	ticksPerSecond = 10_000_000
	// bitsPerKilobit converts the bitrates the server sends in bits per second.
	bitsPerKilobit = 1000
	// halfRound halves a unit, which rounds a conversion to the nearest whole unit.
	halfRound = 2
)

// authenticate trades a user name and password for an access token. The password is sent once
// and not kept.
//
// Parameters:
//   - ctx: bounds the call.
//   - user: the user name.
//   - password: the password.
//
// Returns:
//   - Auth: the token and the user's ID.
//   - error: a refusal of the credentials, or the call failure.
func (c *Client) authenticate(ctx context.Context, user string, password secrets.Secret) (Auth, error) {
	body := map[string]string{"Username": user, "Pw": password.Reveal()}

	resp, err := c.do(ctx, http.MethodPost, "/Users/AuthenticateByName", nil, body)
	if err != nil {
		return Auth{}, err
	}

	defer func() { _ = resp.Body.Close() }()

	var result authResult

	err = decodeResponse(resp.Body, "/Users/AuthenticateByName", &result)
	if err != nil {
		return Auth{}, err
	}

	if result.AccessToken == "" || result.User.ID == "" {
		return Auth{}, fmt.Errorf("login: %w", errBadResponse)
	}

	c.token = secrets.New(result.AccessToken)

	return Auth{Token: c.token, UserID: result.User.ID, UserName: result.User.Name}, nil
}

// Info describes the server.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - Info: the server's name and version.
//   - error: the call failure.
func (c *Client) Info(ctx context.Context) (Info, error) {
	var info systemInfo

	err := c.getJSON(ctx, "/System/Info", nil, &info)
	if err != nil {
		return Info{}, err
	}

	return Info{Name: info.ServerName, Version: info.Version}, nil
}

// Stream opens a song's audio. Formats in containers come as they are, and the server
// transcodes the rest to MP3.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must last as long as the read.
//   - userID: the user playing the song.
//   - id: the item ID.
//   - containers: the formats to send as they are.
//
// Returns:
//   - *Stream: the stream, which the caller closes.
//   - error: the request failure.
func (c *Client) Stream(ctx context.Context, userID, id, containers string) (*Stream, error) {
	query := c.universalQuery(userID, containers)

	//nolint:bodyclose // The caller closes the stream.
	resp, err := c.do(ctx, http.MethodGet, universalPath(id), query, nil)
	if err != nil {
		return nil, err
	}

	return &Stream{Body: resp.Body, ContentType: resp.Header.Get("Content-Type")}, nil
}

// StreamFrom requests a song's audio again as [Client.Stream] opened it, from one byte to its
// end. The server returns those bytes when it sends the file as it is. It returns the whole
// stream for a transcode, which it sends as it goes and cannot start partway.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must last as long as the read.
//   - userID: the user playing the song.
//   - id: the item ID.
//   - containers: the formats to send as they are, as Stream asked.
//   - first: the first byte.
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status, whose body the caller closes.
//   - error: the request failure.
func (c *Client) StreamFrom(ctx context.Context, userID, id, containers string, first int64) (*http.Response, error) {
	query := c.universalQuery(userID, containers)

	return c.send(ctx, http.MethodGet, universalPath(id), query, nil, audioRange(first, -1))
}

// universalQuery returns the query of the universal audio endpoint, which sends the formats in
// containers as they are and transcodes the rest to MP3.
//
// Parameters:
//   - userID: the user playing the song.
//   - containers: the formats to send as they are.
//
// Returns:
//   - [url.Values]: the query.
func (c *Client) universalQuery(userID, containers string) url.Values {
	return url.Values{
		"UserId":               {userID},
		"DeviceId":             {c.deviceID},
		"Container":            {containers},
		"TranscodingContainer": {"mp3"},
		"TranscodingProtocol":  {"http"},
		"AudioCodec":           {"mp3"},
		"MaxStreamingBitrate":  {"320000"},
	}
}

// Added returns when the server added the item.
//
// Returns:
//   - [time.Time]: the time, or the zero time when the response does not say or sends a date
//     that is not RFC 3339.
func (it *Item) Added() time.Time {
	added, err := time.Parse(time.RFC3339Nano, it.DateCreated)
	if err != nil {
		return time.Time{}
	}

	return added
}

// AlbumArtistID returns the ID of a track's album artist, as the artist listings name it: the
// first of its album artists, or else the first of its artists.
//
// Returns:
//   - string: the ID, or "" when the server names none.
func (it *Item) AlbumArtistID() string {
	for _, artists := range [][]NameID{it.AlbumArtists, it.ArtistItems} {
		if len(artists) > 0 && artists[0].ID != "" {
			return artists[0].ID
		}
	}

	return ""
}

// AudioStream returns the first audio stream of a track's file.
//
// Returns:
//   - MediaStream: the stream, or the zero stream when the response lists none.
func (it *Item) AudioStream() MediaStream {
	for _, stream := range it.MediaStreams {
		if stream.Type == streamAudio {
			return stream
		}
	}

	return MediaStream{}
}

// Codec names a track's codec in upper case, such as FLAC. It is the audio stream's codec.
// When the response lists no streams and the container is one format, it is the container.
//
// Returns:
//   - string: the name, or "" when unknown.
func (it *Item) Codec() string {
	if codec := it.AudioStream().Codec; codec != "" {
		return strings.ToUpper(codec)
	}

	if strings.Contains(it.Container, ",") {
		return ""
	}

	return strings.ToUpper(it.Container)
}

// Genre returns the item's first genre.
//
// Returns:
//   - string: the genre, or "" when the response names none.
func (it *Item) Genre() string {
	if len(it.Genres) == 0 {
		return ""
	}

	return it.Genres[0]
}

// Kbps returns a track's bitrate from its audio stream in kilobits per second. It rounds to the
// nearest kilobit.
//
// Returns:
//   - int: the bitrate, or 0 when the response lists no audio stream or its stream names none.
func (it *Item) Kbps() int {
	bps := it.AudioStream().BitRate
	if bps <= 0 {
		return 0
	}

	// The bits past the whole kilobits round up from half a kilobit. Rounding them alone adds
	// nothing to the bitrate, which can be the largest int a server sends.
	return bps/bitsPerKilobit + bps%bitsPerKilobit/(bitsPerKilobit/halfRound)
}

// Length returns the item's length. An album's is the sum of its tracks' lengths.
//
// Returns:
//   - [time.Duration]: the length, or 0 when unknown, negative or too long for a duration.
func (it *Item) Length() time.Duration {
	length, ok := audio.FrameTime(it.RunTimeTicks, ticksPerSecond)
	if !ok {
		return 0
	}

	return length
}

// universalPath returns the path of an item's universal audio endpoint.
//
// Parameters:
//   - id: the item ID.
//
// Returns:
//   - string: the path.
func universalPath(id string) string {
	return "/Audio/" + url.PathEscape(id) + "/universal"
}
