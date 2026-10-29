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
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// resolvedAudio is a video's chosen audio format as yt-dlp resolved it. Its URL is signed, so it
// lives in memory only. It lives in the open that uses it, and in the resolve cache until ten
// minutes before it expires. It is never written to disk, logged, sent over IPC or passed in
// argv. Only the yt-dlp download that takes over from gofi's fetch reads it back, on its stdin.
// No one changes it once it is resolved, so the opens of a video share it.
type resolvedAudio struct {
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
	// info is the video with the format alone, as yt-dlp's --load-info-json reads it. It serves
	// a download that skips extracting the video again. It is nil when yt-dlp printed too little
	// to build it. It holds the signed URL, so it lives in memory as the URL does.
	info []byte
	// ends say which media addresses gofi trusts, beside YouTube's own hosts.
	ends Endpoints
	// size is the file's size in bytes, or -1 when yt-dlp does not give it.
	size int64
	// chunk is the most bytes one request asks for.
	chunk int64
	// duration is the video's length, or 0 when unknown.
	duration time.Duration
}

// StatusError is a media request YouTube answered with an error status. It matches
// [ErrRefused].
type StatusError struct {
	// Code is the HTTP status.
	Code int
}

// resolved is what the media template prints.
type resolved struct {
	// Video is the video's own details that a download from them needs, as yt-dlp prints them.
	Video json.RawMessage `json:"video"`
	// Format is the chosen format, as yt-dlp prints it.
	Format json.RawMessage `json:"format"`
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
	// mediaHosts are the hosts, with their subdomains, that gofi fetches YouTube's media from
	// itself.
	mediaHosts = []string{"googlevideo.com", "youtube.com"}
)

// codec returns the format the audio arrives in, which ffmpeg decodes.
//
// Returns:
//   - media.Codec: such as WebM, or the default format's when yt-dlp named none.
func (m *resolvedAudio) codec() media.Codec {
	ext := m.ext
	if ext == "" {
		ext = defaultExt
	}

	return codecs.ForExtension("." + ext)
}

// fetchable reports whether gofi fetches the media itself: a plain HTTP or HTTPS file at an https
// address on one of YouTube's media hosts. Its URL is signed, so gofi asks for it without cookies
// even when yt-dlp holds some for its host. A URL YouTube refuses without them goes to yt-dlp's
// download instead. So does media anywhere else, which gofi does not fetch on yt-dlp's word.
//
// Returns:
//   - bool: whether the direct path plays it.
func (m *resolvedAudio) fetchable() bool {
	if m.url == "" || !containsString(direct, m.protocol) {
		return false
	}

	target, err := url.Parse(m.url)

	return err == nil && target.User == nil && m.ends.trusts(target)
}

// resolve asks yt-dlp for a video's audio format and its media URL, without downloading, with
// the cookie pair args holds or none.
//
// Parameters:
//   - ctx: bounds the run.
//   - ref: the video ID.
//   - selector: the format selector, such as the one for the best audio-only format, or a
//     format ID to renew.
//   - args: the run's arguments, with the source's cookie pair or without one.
//
// Returns:
//   - *resolvedAudio: the format.
//   - error: [ErrBadRef], [ErrBadOutput], or the run's failure.
func (s *Source) resolve(ctx context.Context, ref, selector string, args runArgs) (*resolvedAudio, error) {
	page, err := videoPage(ref)
	if err != nil {
		return nil, err
	}

	// The controller opens a track on its own goroutine, so a slow resolve must not hold it
	// for long. The stream itself outlives this bound.
	ctx, cancel := context.WithTimeout(ctx, resolveLimit)
	defer cancel()

	out, err := s.runner.Output(ctx, args.resolve(page, selector))
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", ref, err)
	}

	var (
		found  resolved
		chosen format
	)

	err = json.Unmarshal(lastLine(out), &found)
	if err == nil {
		err = json.Unmarshal(found.Format, &chosen)
	}

	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w: %w", ref, ErrBadOutput, err)
	}

	header := make(http.Header, len(chosen.Headers))
	for name, value := range chosen.Headers {
		header.Set(name, value)
	}

	// yt-dlp leaves cookies out of the headers it prints, and gofi never sends one.
	header.Del("Cookie")

	chunk := int64(maxChunk)
	if size := chosen.Options.ChunkSize; size > 0 {
		chunk = min(size, maxChunk)
	}

	size := chosen.Filesize
	if size <= 0 {
		size = -1
	}

	return &resolvedAudio{
		header: header, url: chosen.URL, formatID: chosen.FormatID, ext: chosen.Ext, protocol: chosen.Protocol,
		size: size, chunk: chunk, duration: seconds(chosen.Duration), info: downloadInfo(&found, header),
		ends: s.ends,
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
func (s *Source) getRange(ctx context.Context, file *resolvedAudio, first, last int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, file.url, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("request audio: %w", httpx.RedactHost(err))
	}

	req.Header = file.header.Clone()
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

// onMediaHost reports whether a host is one of YouTube's media hosts, googlevideo.com and
// youtube.com, or a subdomain of one.
//
// Parameters:
//   - host: the host, without a port.
//
// Returns:
//   - bool: whether it is one of YouTube's media hosts.
func onMediaHost(host string) bool {
	host = strings.ToLower(host)

	return slices.ContainsFunc(mediaHosts, func(media string) bool {
		return host == media || strings.HasSuffix(host, "."+media)
	})
}
