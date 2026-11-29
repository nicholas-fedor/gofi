// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Client calls one Subsonic server.
type Client struct {
	// http sends the requests.
	http *http.Client
	// base is the server URL, ending before /rest.
	base *url.URL
	// auth signs every request.
	auth Auth
}

// APIError is an error the server reported.
type APIError struct { //nolint:revive // The failure the Subsonic API itself reports.
	// Message is the server's description.
	Message string `json:"message"`
	// Code is the Subsonic error code.
	Code int `json:"code"`
}

// envelope is the JSON wrapper around every response.
type envelope struct {
	//nolint:tagliatelle // The Subsonic wire format names it so.
	Response response `json:"subsonic-response"`
}

// response is the body of every response, with the fields of the calls gofi makes.
type response struct {
	// Error is set when Status is failed.
	Error *APIError `json:"error"`
	// SearchResult3 holds search3 results.
	SearchResult3 *searchResult `json:"searchResult3"`
	// AlbumList2 holds getAlbumList2 results.
	AlbumList2 *albumList `json:"albumList2"`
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
	// header holds the HTTP response headers, which the client adds to the decoded answer because
	// they are not part of the JSON body. Navidrome sends a list's total in one.
	header http.Header
	// Status is ok or failed.
	Status string `json:"status"`
	// Version is the API version the server speaks.
	Version string `json:"version"`
	// Type names the server software, such as navidrome.
	Type string `json:"type"`
	// ServerVersion is the server software's version.
	ServerVersion string `json:"serverVersion"`
	// Extensions lists the OpenSubsonic extensions the server supports.
	//nolint:tagliatelle // The OpenSubsonic wire format names it so.
	Extensions []extension `json:"openSubsonicExtensions"`
	// OpenSubsonic reports support for the OpenSubsonic extensions.
	OpenSubsonic bool `json:"openSubsonic"`
}

// extension is an OpenSubsonic extension the server supports.
type extension struct {
	// Name names the extension, such as transcodeOffset.
	Name string `json:"name"`
	// Versions lists the versions of the extension the server supports.
	Versions []int `json:"versions"`
}

// searchResult holds what a search3 call found.
type searchResult struct {
	// Artist lists the matching artists.
	Artist []Artist `json:"artist"`
	// Album lists the matching albums.
	Album []Album `json:"album"`
	// Song lists the matching songs.
	Song []Song `json:"song"`
}

// Protocol constants.
const (
	// apiVersion is the Subsonic API version gofi speaks.
	apiVersion = "1.16.1"
	// statusOK marks a successful response.
	statusOK = "ok"
	// maxResponse bounds an API response body, which is JSON and never audio.
	maxResponse = 64 << 20
	// maxValues bounds the objects and arrays an API response may open, since a body of empty
	// objects would decode each 3 bytes into a whole item. Real items take far more than 64
	// bytes each. getPlaylist and getArtists answer with the whole list, and an OpenSubsonic
	// song opens about ten. So the bound leaves room for a playlist of 100,000 songs.
	maxValues = maxResponse / 64
)

// Subsonic error codes gofi tells apart.
const (
	// codeWrongCredentials means the user or password is wrong.
	codeWrongCredentials = 40
	// codeTokenUnsupported means the server cannot check tokens, such as with LDAP.
	codeTokenUnsupported = 41
	// codeMethodUnsupported means the server does not take the sign-in method the request used,
	// such as a server that takes only API keys.
	codeMethodUnsupported = 42
	// codeMethodConflict means the request carried more than one sign-in method, such as an API
	// key with a user name.
	codeMethodConflict = 43
	// codeBadAPIKey means the OpenSubsonic API key is not valid.
	codeBadAPIKey = 44
	// codeNotAuthorized means the user is not allowed the operation, such as a stream without
	// the role for it.
	codeNotAuthorized = 50
	// codeNotFound means the item does not exist.
	codeNotFound = 70
)

var (
	// errBadURL is returned by [New] for a server URL that is not http or https. It is
	// [accounts.ErrBadURL], the rule of every server address.
	errBadURL = accounts.ErrBadURL
	// errBadCredentials is returned when the server refuses the credentials. It matches
	// [source.ErrSignIn] and [signin.ErrRefused].
	errBadCredentials = signin.Failure(
		"the server refused the user name or password", source.ErrSignIn, signin.ErrRefused,
	)
	// errTokenUnsupported is returned when the server cannot check salted tokens. It matches
	// [source.ErrSignIn], since a sign-in with an API key fixes it.
	errTokenUnsupported = signin.Failure(
		"the server does not accept token logins (try an API key)", source.ErrSignIn,
	)
	// errMethodUnsupported is returned when the server does not take the sign-in method the
	// source uses. It matches [source.ErrSignIn], since a sign-in with the other method fixes it.
	errMethodUnsupported = signin.Failure(
		"the server does not accept this sign-in method (try the other one)", source.ErrSignIn,
	)
	// errMethodConflict is returned when the server saw more than one sign-in method in a
	// request. It matches [source.ErrSignIn], since the source's credentials are what the
	// server refused.
	errMethodConflict = signin.Failure(
		"the server received more than one sign-in method", source.ErrSignIn,
	)
	// ErrNotFound is returned for an item the server does not have.
	ErrNotFound = errors.New("not found on the server")
	// errBadResponse is returned for a response that is not Subsonic JSON.
	errBadResponse = errors.New("not a Subsonic server response")
)

// New returns a client for the server at rawURL.
//
// Parameters:
//   - rawURL: the server address, such as https://music.example.com.
//   - auth: the credentials.
//   - client: the HTTP client, usually [httpx.NewClient]. The client keeps a copy from
//     [httpx.Guard], because every request carries the credentials in its query.
//
// Returns:
//   - *Client: the client.
//   - error: a refusal of an address that is not http or https.
func New(rawURL string, auth Auth, client *http.Client) (*Client, error) {
	base, err := url.Parse(rawURL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, errBadURL
	}

	base.RawQuery, base.Fragment, base.User = "", "", nil
	base.Path = strings.TrimRight(base.Path, "/")

	return &Client{http: httpx.Guard(client), base: base, auth: auth}, nil
}

// Error returns the server's message with its code.
//
// Returns:
//   - string: the error text.
func (e *APIError) Error() string {
	return fmt.Sprintf("server error %d: %s", e.Code, e.Message)
}

// Is matches the package error the code stands for, and every error that one matches, such as
// [source.ErrSignIn] for refused credentials.
//
// Parameters:
//   - target: the error to compare with.
//
// Returns:
//   - bool: whether e means target.
func (e *APIError) Is(target error) bool {
	var known error

	switch e.Code {
	case codeWrongCredentials, codeBadAPIKey:
		known = errBadCredentials
	case codeTokenUnsupported:
		known = errTokenUnsupported
	case codeMethodUnsupported:
		known = errMethodUnsupported
	case codeMethodConflict:
		known = errMethodConflict
	case codeNotAuthorized:
		known = source.ErrNotAllowed
	case codeNotFound:
		known = ErrNotFound
	default:
		return false
	}

	return errors.Is(known, target)
}

// call runs one API method and decodes its response.
//
// Parameters:
//   - ctx: bounds the call.
//   - method: the method name, such as ping.
//   - params: the method's parameters, or nil.
//
// Returns:
//   - *response: the decoded response, with the HTTP response headers.
//   - error: an [*APIError], [errBadResponse], or the redacted transport failure.
func (c *Client) call(ctx context.Context, method string, params url.Values) (*response, error) {
	resp, err := c.get(ctx, method, params)
	if err != nil {
		return nil, err
	}

	defer func() { _ = resp.Body.Close() }()

	decoded, err := decodeResponse(resp.Body, method)
	if err != nil {
		return nil, err
	}

	decoded.header = resp.Header

	return decoded, nil
}

// get sends one signed request with JSON responses asked for.
//
// Parameters:
//   - ctx: bounds the request.
//   - method: the method name.
//   - params: the method's parameters, or nil.
//
// Returns:
//   - *[http.Response]: the response, whose body the caller closes.
//   - error: the redacted transport failure, or the failure of a response whose status is an
//     error.
func (c *Client) get(ctx context.Context, method string, params url.Values) (*http.Response, error) {
	resp, err := c.send(ctx, method, params)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, statusFailure(resp, method)
	}

	return resp, nil
}

// send sends one signed request with JSON responses asked for, whatever status it gets back.
// The signature goes in the query, as the Subsonic API requires. So a failure's URL is
// redacted before it is returned.
//
// Parameters:
//   - ctx: bounds the request.
//   - method: the method name.
//   - params: the method's parameters, or nil.
//
// Returns:
//   - *[http.Response]: the response, whose body the caller closes.
//   - error: the redacted transport failure.
func (c *Client) send(ctx context.Context, method string, params url.Values) (*http.Response, error) {
	return c.sendWith(ctx, method, params, nil)
}

// sendWith sends one signed request with extra headers, such as a Range header, whatever status
// it gets back. The signature goes in the query, as the Subsonic API requires. So a failure's
// URL is redacted before it is returned.
//
// Parameters:
//   - ctx: bounds the request.
//   - method: the method name.
//   - params: the method's parameters, or nil.
//   - header: the extra headers, or nil.
//
// Returns:
//   - *[http.Response]: the response, whose body the caller closes.
//   - error: the redacted transport failure.
func (c *Client) sendWith(
	ctx context.Context, method string, params url.Values, header http.Header,
) (*http.Response, error) {
	query := url.Values{}
	maps.Copy(query, params)

	query.Set("v", apiVersion)
	query.Set("c", build.Name)
	query.Set("f", "json")

	err := c.auth.apply(query)
	if err != nil {
		return nil, err
	}

	target := c.base.JoinPath("rest", method)

	target.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, httpx.Redact(err))
	}

	maps.Copy(req.Header, header)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, httpx.Redact(err))
	}

	return resp, nil
}

// decodeResponse reads a Subsonic JSON response.
//
// Parameters:
//   - body: the response body.
//   - method: the method name, for errors.
//
// Returns:
//   - *response: the response.
//   - error: an [*APIError] when the server reported one, or [errBadResponse].
func decodeResponse(body io.Reader, method string) (*response, error) {
	var env envelope

	err := json.NewDecoder(httpx.LimitJSON(io.LimitReader(body, maxResponse), maxValues)).Decode(&env)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, errBadResponse)
	}

	switch {
	case env.Response.Error != nil:
		return nil, fmt.Errorf("%s: %w", method, env.Response.Error)
	case env.Response.Status != statusOK:
		return nil, fmt.Errorf("%s: %w", method, errBadResponse)
	default:
		return &env.Response, nil
	}
}

// statusFailure reads the failure of a response whose status is an error, and closes its body.
// A server may send its Subsonic error along with the status, and then the error's code says
// what failed. Without one, HTTP 401 means the server or a proxy in front of it refused the
// credentials.
//
// Parameters:
//   - resp: the response.
//   - method: the method name, for errors.
//
// Returns:
//   - error: the [*APIError] the server sent, a refusal of the credentials for HTTP 401, or a
//     failure carrying the status for an answer that is not Subsonic's.
func statusFailure(resp *http.Response, method string) error {
	defer func() { _ = resp.Body.Close() }()

	_, err := decodeResponse(resp.Body, method)

	apiErr, sent := errors.AsType[*APIError](err)
	if sent {
		return fmt.Errorf("%s: %w", method, apiErr)
	}

	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("%s: %w: HTTP %d", method, errBadCredentials, resp.StatusCode)
	}

	return fmt.Errorf("%s: %w: HTTP %d", method, errBadResponse, resp.StatusCode)
}
