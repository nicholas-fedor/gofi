// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ranged

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"
)

// Client requests a video's media in ranges and opens the streams that read it. It renews a URL
// YouTube refuses as expired through its resolver.
type Client struct {
	// http fetches the media, from the hosts the source trusts alone.
	http *http.Client
	// resolver renews the URLs YouTube refuses as expired.
	resolver *resolve.Resolver
	// idle is how long one read of a range may wait before the range is asked for again.
	idle time.Duration
}

// StatusError is a media request YouTube answered with an error status, and matches [ErrRefused].
type StatusError struct {
	// Code is the HTTP status.
	Code int
}

// ErrRefused is returned when YouTube refuses a media request.
var ErrRefused = errors.New("YouTube refused the stream")

// NewClient returns a client that fetches through client and renews through resolver.
//
// Parameters:
//   - client: the HTTP client, pinned to the hosts the source trusts.
//   - resolver: the source's resolver.
//   - idle: how long one read may wait before its range is asked for again, for which a source
//     passes [readahead.StreamIdle].
//
// Returns:
//   - *Client: the client.
func NewClient(client *http.Client, resolver *resolve.Resolver, idle time.Duration) *Client {
	return &Client{http: client, resolver: resolver, idle: idle}
}

// Get asks for bytes first through last of the media.
//
// Parameters:
//   - ctx: bounds the request, and the body's reads.
//   - file: the media.
//   - first: the first byte.
//   - last: the last byte.
//
// Returns:
//   - *[http.Response]: the 206 response, or a 200 one for a request from byte 0, whose body the
//     caller closes.
//   - error: [ErrRefused] with the status, [httpx.ErrNoRanges], or the request failure, with the
//     URL cut to its host.
func (c *Client) Get(ctx context.Context, file *resolve.Audio, first, last int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, file.URL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("request audio: %w", httpx.RedactHost(err))
	}

	req.Header = file.Header.Clone()
	req.Header.Set("Range", httpx.RangeHeader(first, last))

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request audio: %w", httpx.RedactHost(err))
	}

	switch {
	case resp.StatusCode == http.StatusPartialContent:
		return resp, nil
	case resp.StatusCode == http.StatusOK && first == 0:
		return resp, nil
	default:
		_ = resp.Body.Close()

		return nil, &StatusError{Code: resp.StatusCode}
	}
}

// Error describes the refusal.
//
// Returns:
//   - string: the refusal with its status.
func (e *StatusError) Error() string {
	return fmt.Sprintf("%s: HTTP %d", ErrRefused, e.Code)
}

// Unwrap returns [ErrRefused] and the status as a [cause.StatusError], both of which every refusal
// matches.
//
// Returns:
//   - []error: [ErrRefused] and the status.
func (e *StatusError) Unwrap() []error {
	return []error{ErrRefused, cause.Status(e.Code)}
}

// expired reports whether a media request failed because the signed URL no longer works, which
// resolving it again fixes.
//
// Parameters:
//   - err: the request failure.
//
// Returns:
//   - bool: whether YouTube answered 403 or 410.
func expired(err error) bool {
	status, ok := errors.AsType[*StatusError](err)

	return ok && (status.Code == http.StatusForbidden || status.Code == http.StatusGone)
}
