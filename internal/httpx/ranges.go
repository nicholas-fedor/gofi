// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/cause"
)

// Content-Range parts.
const (
	// rangeUnit is the only unit of a range that HTTP defines.
	rangeUnit = "bytes"
	// unknownSize stands for a file size the server does not give.
	unknownSize = "*"
)

// ErrNoRanges is returned for a response that does not answer a Range request with the bytes
// asked for, such as a whole file from a server that ignores the Range header.
var ErrNoRanges = errors.New("the server does not send byte ranges")

// RangeHeader returns the value of a Range header that asks for bytes first through last of a
// file.
//
// Parameters:
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the file.
//
// Returns:
//   - string: the header value, such as bytes=100-199 or bytes=100-.
func RangeHeader(first, last int64) string {
	if last < 0 {
		return rangeUnit + "=" + strconv.FormatInt(first, 10) + "-"
	}

	return rangeUnit + "=" + strconv.FormatInt(first, 10) + "-" + strconv.FormatInt(last, 10)
}

// Partial checks that a response to a Range request has the bytes from the first byte asked for.
// Such a response has a 206 status and a Content-Range that starts there. Partial refuses anything
// else, because it would play the wrong part of the file.
//
// Parameters:
//   - resp: the response.
//   - first: the first byte asked for.
//
// Returns:
//   - int64: the whole file's size, or -1 when the server does not give it.
//   - error: [ErrNoRanges].
func Partial(resp *http.Response, first int64) (int64, error) {
	if resp.StatusCode != http.StatusPartialContent {
		return 0, fmt.Errorf("%w: %w", ErrNoRanges, cause.Status(resp.StatusCode))
	}

	unit, spec, _ := strings.Cut(resp.Header.Get("Content-Range"), " ")
	span, total, found := strings.Cut(spec, "/")
	start, _, _ := strings.Cut(span, "-")

	at, err := strconv.ParseInt(start, 10, 64)
	if unit != rangeUnit || !found || err != nil || at != first {
		return 0, fmt.Errorf("%w: content range %q for byte %d", ErrNoRanges, resp.Header.Get("Content-Range"), first)
	}

	if total == unknownSize {
		return -1, nil
	}

	size, err := strconv.ParseInt(total, 10, 64)
	if err != nil || size <= at {
		return 0, fmt.Errorf("%w: content range %q", ErrNoRanges, resp.Header.Get("Content-Range"))
	}

	return size, nil
}
