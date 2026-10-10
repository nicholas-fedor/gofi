// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// Client calls one ListenBrainz server.
type Client struct {
	// http sends the requests.
	http *http.Client
	// base is the API root, such as https://api.listenbrainz.org.
	base *url.URL
}

// Listen is one listen: a track and when it started.
type Listen struct {
	// At is when the listen started, which a playing now listen leaves out.
	At time.Time
	// Artist is the track artist.
	Artist string
	// Title is the track title.
	Title string
	// Album is the album name, or "".
	Album string
	// Length is the track's length, or 0 when unknown.
	Length time.Duration
}

// submission is the body of a submit-listens call.
type submission struct {
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	ListenType string `json:"listen_type"`
	// Payload lists the listens.
	Payload []listen `json:"payload"`
}

// listen is one listen on the wire.
type listen struct {
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	TrackMetadata trackMetadata `json:"track_metadata"`
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	ListenedAt int64 `json:"listened_at,omitempty"`
}

// trackMetadata describes the track of a listen on the wire.
type trackMetadata struct {
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	ArtistName string `json:"artist_name"`
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	TrackName string `json:"track_name"`
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	ReleaseName string `json:"release_name,omitempty"`
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	AdditionalInfo additionalInfo `json:"additional_info"`
}

// additionalInfo names the player and the track's length on the wire.
type additionalInfo struct {
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	MediaPlayer string `json:"media_player"`
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	SubmissionClient string `json:"submission_client"`
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	SubmissionClientVersion string `json:"submission_client_version"`
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	DurationMS int64 `json:"duration_ms,omitempty"`
}

// validation is the answer to validate-token.
type validation struct {
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	UserName string `json:"user_name"`
	// Valid reports whether the token works.
	Valid bool `json:"valid"`
}

// Protocol constants.
const (
	// DefaultURL is the ListenBrainz API root.
	DefaultURL = "https://api.listenbrainz.org"
	// clientName names gofi as the player and the submitting client.
	clientName = "gofi"
	// clientVersion is the client version ListenBrainz sees.
	clientVersion = "0.1.0"
	// maxResponse bounds a response body, which is a short JSON document.
	maxResponse = 1 << 20
)

// Listen types.
const (
	// typePlayingNow is a listen that started just now.
	typePlayingNow = "playing_now"
	// typeSingle is one listen that counts.
	typeSingle = "single"
	// typeImport is several listens that count.
	typeImport = "import"
)

var (
	// ErrBadURL is returned by [New] for an address that is not http or https.
	ErrBadURL = errors.New("ListenBrainz address must start with http:// or https://")
	// ErrBadToken is returned when ListenBrainz refuses the token, which a new login fixes.
	ErrBadToken = errors.New("ListenBrainz refused the token")
	// ErrRejected is returned when ListenBrainz refuses the listens themselves, so sending them
	// again cannot succeed.
	ErrRejected = errors.New("ListenBrainz refused the listens")
	// ErrUnavailable is returned when ListenBrainz is busy or down, so a later try may succeed.
	ErrUnavailable = errors.New("ListenBrainz is unavailable")
	// ErrBadResponse is returned for an answer that is not what ListenBrainz sends.
	ErrBadResponse = errors.New("not a ListenBrainz response")
)

// New returns a client for the server at rawURL.
//
// Parameters:
//   - rawURL: the API root, such as [DefaultURL].
//   - client: the HTTP client. The client keeps a copy from [httpx.Guard], because every
//     request carries the token.
//
// Returns:
//   - *Client: the client.
//   - error: [ErrBadURL].
func New(rawURL string, client *http.Client) (*Client, error) {
	base, err := url.Parse(strings.TrimRight(rawURL, "/"))
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, ErrBadURL
	}

	base.RawQuery, base.Fragment, base.User = "", "", nil

	return &Client{http: httpx.Guard(client), base: base}, nil
}

// PlayingNow tells ListenBrainz that a track started playing. ListenBrainz shows it until the
// next one and keeps none of it.
//
// Parameters:
//   - ctx: bounds the call.
//   - token: the user's token.
//   - now: the track, whose At is left out.
//
// Returns:
//   - error: [ErrBadToken], [ErrRejected], [ErrUnavailable], [ErrBadResponse], or the redacted
//     transport failure.
func (c *Client) PlayingNow(ctx context.Context, token secrets.Secret, now *Listen) error {
	entry := wire(now)

	entry.ListenedAt = 0

	return c.post(ctx, token, submission{ListenType: typePlayingNow, Payload: []listen{entry}})
}

// Submit records listens that count, one as a single listen and several as an import.
//
// Parameters:
//   - ctx: bounds the call.
//   - token: the user's token.
//   - listens: the listens, at least one.
//
// Returns:
//   - error: [ErrBadToken], [ErrRejected], [ErrUnavailable], [ErrBadResponse], or the redacted
//     transport failure.
func (c *Client) Submit(ctx context.Context, token secrets.Secret, listens []Listen) error {
	body := submission{ListenType: typeSingle, Payload: make([]listen, 0, len(listens))}
	if len(listens) > 1 {
		body.ListenType = typeImport
	}

	for i := range listens {
		body.Payload = append(body.Payload, wire(&listens[i]))
	}

	return c.post(ctx, token, body)
}

// Validate checks a token and returns the name of the account it belongs to.
//
// Parameters:
//   - ctx: bounds the call.
//   - token: the token to check.
//
// Returns:
//   - string: the user name.
//   - error: [ErrBadToken] for a token that does not work, [ErrUnavailable], [ErrBadResponse],
//     or the redacted transport failure.
func (c *Client) Validate(ctx context.Context, token secrets.Secret) (string, error) {
	resp, err := c.send(ctx, http.MethodGet, "validate-token", token, nil)
	if err != nil {
		return "", err
	}

	defer func() { _ = resp.Body.Close() }()

	var result validation

	err = json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(&result)
	if err != nil {
		return "", fmt.Errorf("validate token: %w", ErrBadResponse)
	}

	if !result.Valid || result.UserName == "" {
		return "", ErrBadToken
	}

	return result.UserName, nil
}

// post posts one submit-listens body.
//
// Parameters:
//   - ctx: bounds the call.
//   - token: the user's token.
//   - body: the submission.
//
// Returns:
//   - error: the call failure.
func (c *Client) post(ctx context.Context, token secrets.Secret, body submission) error {
	// A submission holds only strings and numbers, so it always encodes.
	raw, _ := json.Marshal(body)

	resp, err := c.send(ctx, http.MethodPost, "submit-listens", token, raw)
	if err != nil {
		return err
	}

	_ = resp.Body.Close()

	return nil
}

// send sends one request with the token in the Authorization header and checks its status.
//
// Parameters:
//   - ctx: bounds the request.
//   - method: the HTTP method.
//   - endpoint: the API endpoint under /1, such as submit-listens.
//   - token: the user's token.
//   - body: the JSON body, or nil.
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status, for the caller to close.
//   - error: the status failure, or the redacted transport failure.
func (c *Client) send(
	ctx context.Context, method, endpoint string, token secrets.Secret, body []byte,
) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base.JoinPath("1", endpoint).String(),
		bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", endpoint, httpx.Redact(err))
	}

	req.Header.Set("Authorization", "Token "+token.Reveal())

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", endpoint, httpx.Redact(err))
	}

	err = statusError(resp.StatusCode)
	if err != nil {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%s: %w", endpoint, err)
	}

	return resp, nil
}

// statusError maps an HTTP status to a package error.
//
// Parameters:
//   - status: the HTTP status code.
//
// Returns:
//   - error: nil for 2xx, [ErrRejected], [ErrBadToken], [ErrUnavailable] or [ErrBadResponse].
func statusError(status int) error {
	switch {
	case status >= http.StatusOK && status < http.StatusMultipleChoices:
		return nil
	case status == http.StatusBadRequest:
		return ErrRejected
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return ErrBadToken
	case status == http.StatusTooManyRequests || status >= http.StatusInternalServerError:
		return fmt.Errorf("%w: HTTP %d", ErrUnavailable, status)
	default:
		return fmt.Errorf("%w: HTTP %d", ErrBadResponse, status)
	}
}

// wire turns a listen into its wire form.
//
// Parameters:
//   - one: the listen.
//
// Returns:
//   - listen: the wire form.
func wire(one *Listen) listen {
	entry := listen{
		TrackMetadata: trackMetadata{
			AdditionalInfo: additionalInfo{
				MediaPlayer: clientName, SubmissionClient: clientName, SubmissionClientVersion: clientVersion,
				DurationMS: one.Length.Milliseconds(),
			},
			ArtistName: one.Artist, TrackName: one.Title, ReleaseName: one.Album,
		},
		ListenedAt: 0,
	}

	if !one.At.IsZero() {
		entry.ListenedAt = one.At.Unix()
	}

	return entry
}
