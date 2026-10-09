// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Login is the result of a password login.
type Login struct {
	// Token is the access token that stands in for the password from now on.
	Token secrets.Secret
	// UserID identifies the user on the server.
	UserID string
	// UserName is the user's name as the server spells it.
	UserName string
}

// Server describes the server.
type Server struct {
	// Name is the server's name.
	Name string
	// Version is the Jellyfin version.
	Version string
}

// Item is one item on the server: a track, an album or an artist. Fields an item's kind does
// not have stay empty.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type Item struct {
	// ID identifies the item.
	ID string `json:"Id"`
	// Name is the track or album title, or the artist's name.
	Name string `json:"Name"`
	// Album is a track's album title.
	Album string `json:"Album"`
	// AlbumArtist is the first album artist of a track or an album.
	AlbumArtist string `json:"AlbumArtist"`
	// Container is a track's file format, such as flac.
	Container string `json:"Container"`
	// DateCreated is when the server added the item, in RFC 3339 form, when the request asks
	// for it.
	DateCreated string `json:"DateCreated"`
	// Artists names a track's artists.
	Artists []string `json:"Artists"`
	// ArtistItems are a track's artists, with the IDs of their artist items.
	ArtistItems []NameID `json:"ArtistItems"`
	// AlbumArtists are the album artists of a track or an album, with the IDs of their artist
	// items. An ID selects that artist's albums in [Client.Albums].
	AlbumArtists []NameID `json:"AlbumArtists"`
	// Genres names the genres, when the request asks for them.
	Genres []string `json:"Genres"`
	// RunTimeTicks is the length in 100 ns ticks. An album's covers all its tracks.
	RunTimeTicks int64 `json:"RunTimeTicks"`
	// IndexNumber is a track's number on its disc, or 0.
	IndexNumber int `json:"IndexNumber"`
	// ParentIndexNumber is a track's disc number, or 0.
	ParentIndexNumber int `json:"ParentIndexNumber"`
	// ProductionYear is the release year, or 0.
	ProductionYear int `json:"ProductionYear"`
}

// Song is an audio [Item], as [Client.Songs] lists them.
type Song = Item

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
	// TotalRecordCount is how many items the whole listing holds, when the request asks for it.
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

// streamContainers lists the formats gofi decodes, for the server to send as they are. The
// server transcodes anything else to MP3.
const streamContainers = "flac,mp3,wav,ogg|vorbis"

// ticksPerSecond converts Jellyfin's 100 ns ticks.
const ticksPerSecond = 10_000_000

// Login trades a user name and password for an access token. The password is sent once and not
// kept.
//
// Parameters:
//   - ctx: bounds the call.
//   - user: the user name.
//   - password: the password.
//
// Returns:
//   - Login: the token and the user's ID.
//   - error: [ErrBadCredentials], or the call failure.
func (c *Client) Login(ctx context.Context, user string, password secrets.Secret) (Login, error) {
	body := map[string]string{"Username": user, "Pw": password.Reveal()}

	resp, err := c.do(ctx, http.MethodPost, "/Users/AuthenticateByName", nil, body)
	if err != nil {
		return Login{}, err
	}

	defer func() { _ = resp.Body.Close() }()

	var result authResult

	err = decode(resp.Body, "/Users/AuthenticateByName", &result)
	if err != nil {
		return Login{}, err
	}

	if result.AccessToken == "" || result.User.ID == "" {
		return Login{}, fmt.Errorf("login: %w", ErrBadResponse)
	}

	c.token = secrets.New(result.AccessToken)

	return Login{Token: c.token, UserID: result.User.ID, UserName: result.User.Name}, nil
}

// Info describes the server.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - Server: the server's name and version.
//   - error: the call failure.
func (c *Client) Info(ctx context.Context) (Server, error) {
	var info systemInfo

	err := c.getJSON(ctx, "/System/Info", nil, &info)
	if err != nil {
		return Server{}, err
	}

	return Server{Name: info.ServerName, Version: info.Version}, nil
}

// Songs returns one page of the user's audio items, in a stable order.
//
// Parameters:
//   - ctx: bounds the call.
//   - userID: the user whose library is listed.
//   - offset: how many items to skip.
//   - count: the page size.
//
// Returns:
//   - []Song: the page, shorter than count at the end.
//   - error: the call failure.
func (c *Client) Songs(ctx context.Context, userID string, offset, count int) ([]Song, error) {
	query := url.Values{
		"userId":           {userID},
		"IncludeItemTypes": {"Audio"},
		"Recursive":        {"true"},
		"Fields":           {"DateCreated,Genres"},
		"SortBy":           {"SortName"},
		"EnableImages":     {"false"},
		"EnableUserData":   {"false"},
		"StartIndex":       {strconv.Itoa(offset)},
		"Limit":            {strconv.Itoa(count)},
	}

	var result itemsResult

	err := c.getJSON(ctx, "/Items", query, &result)
	if err != nil {
		return nil, err
	}

	return result.Items, nil
}

// Stream opens a song's audio. Formats gofi decodes come as they are, and the server
// transcodes the rest to MP3.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must outlive the read.
//   - userID: the user playing the song.
//   - id: the item ID.
//
// Returns:
//   - *Stream: the stream, which the caller closes.
//   - error: the request failure.
func (c *Client) Stream(ctx context.Context, userID, id string) (*Stream, error) {
	query := url.Values{
		"UserId":               {userID},
		"DeviceId":             {c.deviceID},
		"Container":            {streamContainers},
		"TranscodingContainer": {"mp3"},
		"TranscodingProtocol":  {"http"},
		"AudioCodec":           {"mp3"},
		"MaxStreamingBitrate":  {"320000"},
	}

	path := "/Audio/" + url.PathEscape(id) + "/universal"

	resp, err := c.do(ctx, http.MethodGet, path, query, nil) //nolint:bodyclose // The caller closes the stream.
	if err != nil {
		return nil, err
	}

	return &Stream{Body: resp.Body, ContentType: resp.Header.Get("Content-Type")}, nil
}

// Added returns when the server added the item.
//
// Returns:
//   - [time.Time]: the time, or the zero time when the server did not say.
func (it *Item) Added() time.Time {
	added, err := time.Parse(time.RFC3339, it.DateCreated)
	if err != nil {
		return time.Time{}
	}

	return added
}

// Length returns the item's length. An album's covers all its tracks.
//
// Returns:
//   - [time.Duration]: the length, or 0 when unknown.
func (it *Item) Length() time.Duration {
	return time.Duration(it.RunTimeTicks) * (time.Second / ticksPerSecond)
}
