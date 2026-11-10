// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"
)

// StatusError is a media request YouTube answered with an error status. It matches
// [ErrRefused].
type StatusError struct {
	// Code is the HTTP status.
	Code int
}

var (
	// ErrRefused is returned when YouTube refuses a media request.
	ErrRefused = errors.New("YouTube refused the stream")
	// mediaHosts are the hosts, with their subdomains, that gofi fetches YouTube's media from
	// itself.
	mediaHosts = []string{"googlevideo.com", "youtube.com"}
)

// getRange asks for bytes first through last of the media.
//
// Parameters:
//   - ctx: bounds the request, and the body's reads.
//   - file: the media.
//   - first: the first byte.
//   - last: the last byte.
//
// Returns:
//   - *[http.Response]: the 206 response, or a 200 one for a request from byte 0, whose body
//     the caller closes.
//   - error: [ErrRefused] with the status, [httpx.ErrNoRanges], or the request failure, with
//     the URL cut to its host.
func (s *Source) getRange(ctx context.Context, file *resolve.Audio, first, last int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, file.URL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("request audio: %w", httpx.RedactHost(err))
	}

	req.Header = file.Header.Clone()
	req.Header.Set("Range", httpx.RangeHeader(first, last))

	resp, err := s.http.Do(req)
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

// Unwrap returns [ErrRefused], which every refusal matches.
//
// Returns:
//   - error: [ErrRefused].
func (e *StatusError) Unwrap() error {
	return ErrRefused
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
