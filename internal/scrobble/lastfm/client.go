// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"context"
	"crypto/md5" //nolint:gosec // Last.fm signs its API calls with MD5, which gofi cannot choose.
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// apiClient calls the Last.fm API with one API account.
type apiClient struct {
	// http sends the requests.
	http *http.Client
	// base is the API root, such as https://ws.audioscrobbler.com/2.0/.
	base *url.URL
	// key is the API key.
	key secrets.Secret
	// secret is the shared secret that signs every call.
	secret secrets.Secret
}

// apiError is an error Last.fm reported.
type apiError struct {
	// Message is Last.fm's description.
	Message string `json:"message"`
	// Code is the Last.fm error code.
	Code int `json:"error"` //nolint:tagliatelle // The Last.fm wire format names the code so.
}

// Protocol constants.
const (
	// DefaultURL is the Last.fm API root.
	DefaultURL = "https://ws.audioscrobbler.com/2.0/"
	// authURL is the page where the user allows gofi to scrobble.
	authURL = "https://www.last.fm/api/auth/"
	// maxResponse bounds a response body, which is a short JSON document.
	maxResponse = 1 << 20
)

// Last.fm error codes gofi tells apart.
const (
	// codeAuthFailed means the account may not do this.
	codeAuthFailed = 4
	// codeInvalidParameters means the call lacks something it needs.
	codeInvalidParameters = 6
	// codeInvalidResource means the call names something that does not exist.
	codeInvalidResource = 7
	// codeOperationFailed means something else went wrong on Last.fm's side.
	codeOperationFailed = 8
	// codeInvalidSession means the session key does not work.
	codeInvalidSession = 9
	// codeInvalidKey means the API key is not valid.
	codeInvalidKey = 10
	// codeOffline means the service is offline for a while.
	codeOffline = 11
	// codeBadSignature means the signature did not match, such as with a wrong shared secret.
	codeBadSignature = 13
	// codeUnauthorizedToken means the user has not allowed the request token yet.
	codeUnauthorizedToken = 14
	// codeExpiredToken means the request token expired before the user allowed it.
	codeExpiredToken = 15
	// codeTemporary means a temporary error on Last.fm's side.
	codeTemporary = 16
	// codeSuspendedKey means the API key was suspended.
	codeSuspendedKey = 26
	// codeRateLimited means too many calls came in a short time.
	codeRateLimited = 29
)

var (
	// errBadURL is returned for a Last.fm address that is not http or https.
	errBadURL = errors.New("the Last.fm address must start with http:// or https://")
	// ErrSignIn is matched by the failures a new login fixes, which are a refused API key, shared
	// secret, or session key.
	ErrSignIn = errors.New("the Last.fm sign-in was refused (run gofi scrobble lastfm login)")
	// ErrNotAllowed is matched when the user has not allowed gofi on Last.fm, or took too long.
	ErrNotAllowed = errors.New("gofi was not allowed on Last.fm")
	// errRejected is matched when Last.fm refuses a call's content, so sending it again cannot
	// succeed.
	errRejected = errors.New("the Last.fm API refused the request")
	// errUnavailable is matched when Last.fm is busy or down, so a later try may succeed.
	errUnavailable = errors.New("the Last.fm API is unavailable")
	// errBadResponse is returned for an answer that is not what Last.fm sends.
	errBadResponse = errors.New("not a Last.fm response")
)

// newAPIClient returns a client for the API at rawURL with an API account.
//
// Parameters:
//   - rawURL: the API root, such as [DefaultURL].
//   - key: the API key.
//   - secret: the shared secret.
//   - client: the HTTP client, of which the client keeps a copy from [httpx.Guard], because every
//     call has the API key and its signature in its body, and most have the session key too.
//
// Returns:
//   - *apiClient: the client.
//   - error: a refusal of an address that is not http or https.
func newAPIClient(rawURL string, key, secret secrets.Secret, client *http.Client) (*apiClient, error) {
	base, err := url.Parse(rawURL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, errBadURL
	}

	base.RawQuery, base.Fragment, base.User = "", "", nil

	return &apiClient{http: httpx.Guard(client), base: base, key: key, secret: secret}, nil
}

// Error returns Last.fm's message with its code.
//
// Returns:
//   - string: the error text.
func (e *apiError) Error() string {
	return fmt.Sprintf("Last.fm error %d: %s", e.Code, e.Message)
}

// Is matches the package error the code stands for.
//
// Parameters:
//   - target: the error to compare with.
//
// Returns:
//   - bool: whether e means target.
func (e *apiError) Is(target error) bool {
	switch e.Code {
	case codeAuthFailed, codeInvalidSession, codeInvalidKey, codeBadSignature, codeSuspendedKey:
		return target == ErrSignIn
	case codeUnauthorizedToken, codeExpiredToken:
		return target == ErrNotAllowed
	case codeInvalidParameters, codeInvalidResource:
		return target == errRejected
	case codeOperationFailed, codeOffline, codeTemporary, codeRateLimited:
		return target == errUnavailable
	default:
		return false
	}
}

// call signs and posts one API method and decodes its answer into result.
//
// Parameters:
//   - ctx: bounds the call.
//   - method: the API method, such as track.scrobble.
//   - params: the method's parameters, without the API key, the signature, or the format.
//   - result: where the answer is decoded, or nil.
//
// Returns:
//   - error: a Last.fm error, an outage, a malformed answer, or the redacted transport
//     failure.
func (c *apiClient) call(ctx context.Context, method string, params url.Values, result any) error {
	form := url.Values{}
	maps.Copy(form, params)

	form.Set("method", method)
	form.Set("api_key", c.key.Reveal())
	form.Set("api_sig", c.sign(form))
	form.Set("format", "json")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("%s: %w", method, httpx.Redact(err))
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", method, httpx.Redact(err))
	}

	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return fmt.Errorf("%s: %w", method, httpx.Redact(err))
	}

	return decode(method, resp.StatusCode, raw, result)
}

// sign returns the signature of a call. It is the MD5 of every parameter but format and callback,
// sorted by name byte by byte. Each name is followed by its value, and the shared secret comes
// last.
//
// Parameters:
//   - params: the call's parameters.
//
// Returns:
//   - string: the signature, in lower-case hex.
func (c *apiClient) sign(params url.Values) string {
	parts := make([]string, 0, len(params)+1)

	for _, name := range slices.Sorted(maps.Keys(params)) {
		if name != "format" && name != "callback" {
			parts = append(parts, name+params.Get(name))
		}
	}

	parts = append(parts, c.secret.Reveal())

	sum := md5.Sum([]byte(strings.Join(parts, ""))) //nolint:gosec // Last.fm's signature is MD5.

	return hex.EncodeToString(sum[:])
}

// decode reads an answer. It returns Last.fm's own error when it sent one, else the status's, and
// otherwise fills in result.
//
// Parameters:
//   - method: the API method, for errors.
//   - status: the HTTP status.
//   - raw: the body.
//   - result: where the answer is decoded, or nil.
//
// Returns:
//   - error: a Last.fm error, an outage, a malformed answer, or nil.
func decode(method string, status int, raw []byte, result any) error {
	var failure apiError

	if json.Unmarshal(raw, &failure) == nil && failure.Code != 0 {
		return fmt.Errorf("%s: %w", method, &failure)
	}

	switch {
	case status == http.StatusTooManyRequests || status >= http.StatusInternalServerError:
		return fmt.Errorf("%s: %w: %w", method, errUnavailable, cause.Status(status))
	case status < http.StatusOK || status >= http.StatusMultipleChoices:
		return fmt.Errorf("%s: %w: %w", method, errBadResponse, cause.Status(status))
	case result == nil:
		return nil
	default:
		err := json.Unmarshal(raw, result)
		if err != nil {
			return fmt.Errorf("%s: %w", method, errBadResponse)
		}

		return nil
	}
}
