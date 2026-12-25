// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/nicholas-fedor/gofi/internal/accounts"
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
	// apiVersion is the version of the Subsonic API that gofi speaks.
	apiVersion = "1.16.1"
	// statusOK marks a successful response.
	statusOK = "ok"
	// maxResponse bounds an API response body, which is JSON and never audio.
	maxResponse = 64 << 20
	// maxValues bounds the objects and arrays an API response may open, since a body of empty
	// objects would decode each 3 bytes into a whole item.
	//
	// Real items take far more than 64 bytes each. getPlaylist and getArtists answer with the whole
	// list, and an OpenSubsonic song opens about ten. The bound leaves room for a playlist of
	// 100,000 such songs.
	maxValues = maxResponse / 64
)

// Subsonic error codes gofi tells apart.
const (
	// codeGeneric is a failure the API has no code for, such as a method the server does not have.
	codeGeneric = 0
	// codeWrongCredentials means the user or password is wrong.
	codeWrongCredentials = 40
	// codeTokenUnsupported means the server cannot check tokens, such as with LDAP.
	codeTokenUnsupported = 41
	// codeMethodUnsupported means the server does not take the sign-in method the request used,
	// such as a server that takes only API keys.
	codeMethodUnsupported = 42
	// codeMethodConflict means the request used more than one sign-in method, such as an API key
	// with a user name.
	codeMethodConflict = 43
	// codeBadAPIKey means the OpenSubsonic API key is not valid.
	codeBadAPIKey = 44
	// codeNotAuthorized means the user is not allowed the operation, such as a stream without the
	// role for it.
	codeNotAuthorized = 50
	// codeNotFound means the item does not exist.
	codeNotFound = 70
)

var (
	// errBadURL is returned by [New] for a server URL that is not http or https. It is
	// [accounts.ErrBadURL], the rule of every server address.
	errBadURL = accounts.ErrBadURL
	// errBadCredentials is returned when the server refuses the credentials, and matches
	// [source.ErrSignIn] and [signin.ErrRefused].
	errBadCredentials = signin.Failure(
		"the server refused the user name or password", source.ErrSignIn, signin.ErrRefused,
	)
	// errTokenUnsupported is returned when the server cannot check salted tokens. It matches
	// [source.ErrSignIn], since a sign-in with an API key fixes it.
	errTokenUnsupported = signin.Failure(
		"the server does not accept token logins (try an API key)", source.ErrSignIn,
	)
	// errMethodUnsupported is returned when the server does not take the sign-in method the source
	// uses. It matches [source.ErrSignIn], since a sign-in with the other method fixes it.
	errMethodUnsupported = signin.Failure(
		"the server does not accept this sign-in method (try the other one)", source.ErrSignIn,
	)
	// errMethodConflict is returned when the server saw more than one sign-in method in a request.
	// It matches [source.ErrSignIn], since the source's credentials are what the server refused.
	errMethodConflict = signin.Failure(
		"the server received more than one sign-in method", source.ErrSignIn,
	)
	// ErrNotFound is returned for an item the server does not have.
	ErrNotFound = cause.New("not found on the server", cause.NotFound)
	// errBadResponse is returned for a response that is not Subsonic JSON.
	errBadResponse = errors.New("not a Subsonic server response")
)

// New returns a client for the server at rawURL.
//
// Parameters:
//   - rawURL: the server address, such as https://music.example.com.
//   - auth: the credentials.
//   - client: the HTTP client, such as one from [httpx.NewClient]. The client keeps a copy from
//     [httpx.Guard], because every request has the credentials in its query.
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

// Unwrap returns the package error the code stands for. The failure then matches every error that one
// matches, such as [source.ErrSignIn] for refused credentials, and has its [cause.Kind].
//
// Returns:
//   - error: the package error, or nil for a code gofi does not tell apart.
func (e *APIError) Unwrap() error {
	switch e.Code {
	case codeWrongCredentials, codeBadAPIKey:
		return errBadCredentials
	case codeTokenUnsupported:
		return errTokenUnsupported
	case codeMethodUnsupported:
		return errMethodUnsupported
	case codeMethodConflict:
		return errMethodConflict
	case codeNotAuthorized:
		return source.ErrNotAllowed
	case codeNotFound:
		return ErrNotFound
	default:
		return nil
	}
}
