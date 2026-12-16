// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"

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
