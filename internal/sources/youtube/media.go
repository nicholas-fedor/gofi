// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// media is a video's chosen audio format as yt-dlp resolved it. Its URL is signed, so it lives
// in memory for one open, and is never stored, logged or passed to another process.
type media struct {
	// header holds the request headers yt-dlp gives for the URL, which the requests repeat.
	header http.Header
	// url is the signed media URL, or "" for a format yt-dlp gives none for.
	url string
	// formatID names the format, so a renewal resolves the same file.
	formatID string
	// ext is the file extension of the format, such as webm or m4a.
	ext string
	// protocol is how the format is fetched, such as https or m3u8_native.
	protocol string
	// size is the file's size in bytes, or -1 when yt-dlp does not give it.
	size int64
	// chunk is the most bytes one request asks for.
	chunk int64
	// duration is the video's length, or 0 when unknown.
	duration time.Duration
	// cookies reports whether yt-dlp holds cookies for the URL, which gofi never handles.
	cookies bool
}

// StatusError is a media request YouTube answered with an error status. It matches
// [ErrRefused].
type StatusError struct {
	// Code is the HTTP status.
	Code int
}

// resolved is what the media template prints.
type resolved struct {
	// Format is the chosen format.
	Format format `json:"format"`
	// Cookies reports whether yt-dlp holds cookies for the format's URL.
	Cookies bool `json:"cookies"`
}

// format is a format as yt-dlp prints it.
//
//nolint:tagliatelle // The fields match yt-dlp's info dictionary.
type format struct {
	// Headers are the request headers to repeat.
	Headers map[string]string `json:"http_headers"`
	// FormatID names the format.
	FormatID string `json:"format_id"`
	// URL is the signed media URL.
	URL string `json:"url"`
	// Ext is the file extension.
	Ext string `json:"ext"`
	// Protocol is how the format is fetched.
	Protocol string `json:"protocol"`
	// Options are the downloader's options for the format.
	Options downloaderOptions `json:"downloader_options"`
	// Filesize is the file's size in bytes, or 0 when unknown.
	Filesize int64 `json:"filesize"`
	// Duration is the video's length in seconds.
	Duration float64 `json:"duration"`
}

// downloaderOptions are yt-dlp's downloader options for a format.
//
//nolint:tagliatelle // The fields match yt-dlp's info dictionary.
type downloaderOptions struct {
	// ChunkSize is the most bytes one request may ask for, or 0.
	ChunkSize int64 `json:"http_chunk_size"`
}

// Fetching the media.
const (
	// maxChunk is the most bytes one request asks for: YouTube throttles larger requests.
	maxChunk = 10 << 20
	// defaultExt names a stream whose format yt-dlp does not name, which ffmpeg probes.
	defaultExt = "webm"
	// resolveLimit bounds resolving a video's audio, which yt-dlp does in a few seconds.
	resolveLimit = 30 * time.Second
)

var (
	// ErrRefused is returned when YouTube refuses a media request.
	ErrRefused = errors.New("YouTube refused the stream")
	// ErrFormatChanged is returned when a renewed media URL serves another file than the stream
	// was reading.
	ErrFormatChanged = errors.New("the renewed stream is another file")
	// direct lists the protocols gofi fetches itself.
	direct = []string{"https", "http"}
)

// fetchable reports whether gofi fetches the media itself: a plain HTTP or HTTPS file whose URL
// needs no cookies.
//
// Returns:
//   - bool: whether the direct path plays it.
func (m *media) fetchable() bool {
	return m.url != "" && !m.cookies && containsString(direct, m.protocol)
}

// name returns the stream name whose extension makes ffmpeg decode it.
//
// Returns:
//   - string: such as youtube.webm.
func (m *media) name() string {
	ext := m.ext
	if ext == "" {
		ext = defaultExt
	}

	return "youtube." + ext
}

// resolve asks yt-dlp for a video's audio format and its media URL, without downloading.
//
// Parameters:
//   - ctx: bounds the run.
//   - ref: the video ID.
//   - selector: the format selector, such as audioFormat or a format ID to renew.
//
// Returns:
//   - *media: the format.
//   - error: [ErrBadRef], [ErrBadOutput], or the run's failure.
func (s *Source) resolve(ctx context.Context, ref, selector string) (*media, error) {
	page, err := videoPage(ref)
	if err != nil {
		return nil, err
	}

	// The controller opens a track on its own goroutine, so a slow resolve must not hold it
	// for long. The stream itself outlives this bound.
	ctx, cancel := context.WithTimeout(ctx, resolveLimit)
	defer cancel()

	args, err := s.args()
	if err != nil {
		return nil, err
	}

	out, err := s.runner.output(ctx, args.resolve(page, selector))
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", ref, err)
	}

	var found resolved

	err = json.Unmarshal(lastLine(out), &found)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w: %w", ref, ErrBadOutput, err)
	}

	header := make(http.Header, len(found.Format.Headers))
	for name, value := range found.Format.Headers {
		header.Set(name, value)
	}

	// yt-dlp leaves cookies out of the headers it prints, and a Cookie header here would be one
	// gofi must not send, so the stream goes through yt-dlp instead.
	cookies := found.Cookies || header.Get("Cookie") != ""
	header.Del("Cookie")

	chunk := int64(maxChunk)
	if size := found.Format.Options.ChunkSize; size > 0 {
		chunk = min(size, maxChunk)
	}

	size := found.Format.Filesize
	if size <= 0 {
		size = -1
	}

	return &media{
		header: header, url: found.Format.URL, formatID: found.Format.FormatID, ext: found.Format.Ext,
		protocol: found.Format.Protocol, size: size, chunk: chunk, duration: seconds(found.Format.Duration),
		cookies: cookies,
	}, nil
}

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
func (s *Source) getRange(ctx context.Context, file *media, first, last int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, file.url, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("request audio: %w", redact(err))
	}

	req.Header = file.header.Clone()
	req.Header.Set("Range", httpx.RangeHeader(first, last))

	resp, err := s.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request audio: %w", redact(err))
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

// lastLine returns the last line of what yt-dlp printed that is not blank.
//
// Parameters:
//   - out: the output.
//
// Returns:
//   - []byte: the line.
func lastLine(out []byte) []byte {
	lines := bytes.Split(bytes.TrimSpace(out), []byte("\n"))

	return lines[len(lines)-1]
}
