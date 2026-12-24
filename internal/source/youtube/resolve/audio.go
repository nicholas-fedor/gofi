// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// Audio is a video's chosen audio format as YouTube or yt-dlp gave it.
//
// Its URL is signed, so it lives in memory only, in the open that uses it and in the resolve cache
// until ten minutes before it expires. It is never written to disk, logged, sent over IPC, or
// passed in argv. Only the yt-dlp download that takes over from gofi's fetch reads it back, on its
// stdin.
//
// No one changes it once it is resolved, so the opens of a video share it.
type Audio struct {
	// Available is when YouTube serves the URL at the latest. It may refuse the URL until then. It
	// is at most 30 seconds after the resolve.
	Available time.Time
	// Header holds the request headers that go with the URL, which the requests repeat.
	Header http.Header
	// trusts reports whether gofi fetches media from an address itself.
	trusts func(target *url.URL) bool
	// URL is the signed media URL, or "" for a format yt-dlp gives none for.
	URL string
	// FormatID is the format's ID, which a renewal resolves the same file by.
	FormatID string
	// ext is the file extension of the format, such as webm or m4a.
	ext string
	// protocol is how the format is fetched, such as https or m3u8_native.
	protocol string
	// Info is the video with the format alone, for a download that skips extracting the video
	// again, or nil when YouTube gave the format itself or yt-dlp printed too little to build it. It
	// holds the signed URL, so it lives in memory as the URL does.
	Info []byte
	// Size is the file's size in bytes, or -1 when yt-dlp does not give it.
	Size int64
	// Chunk is the most bytes one request fetches.
	Chunk int64
	// Duration is the video's length, or 0 when unknown.
	Duration time.Duration
	// asked reports whether YouTube gave the format itself, so yt-dlp can still resolve the video
	// when YouTube refuses the URL.
	asked bool
}

// resolved is what the media template prints.
type resolved struct {
	// Video is the video's own details that a download from them needs.
	Video json.RawMessage `json:"video"`
	// Format is the chosen format.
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
	// AvailableAt is the Unix time from which YouTube serves the URL, or 0 when unknown.
	AvailableAt float64 `json:"available_at"`
}

// downloaderOptions are yt-dlp's downloader options for a format.
//
//nolint:tagliatelle // The fields match yt-dlp's info dictionary.
type downloaderOptions struct {
	// ChunkSize is the most bytes one request may fetch, or 0.
	ChunkSize int64 `json:"http_chunk_size"`
}

// Fetching the media.
const (
	// maxChunk is the most bytes one request fetches, since YouTube throttles larger requests.
	maxChunk = 10 << 20
	// defaultExt names a stream whose format yt-dlp does not name, which ffmpeg probes.
	defaultExt = "webm"
	// resolveLimit bounds resolving a video's audio, which yt-dlp does in a few seconds.
	resolveLimit = 30 * time.Second
	// availableLimit bounds how long after a resolve gofi waits for YouTube to serve the URL, which
	// takes as long as the ads before the video, often five seconds.
	availableLimit = 30 * time.Second
)

// The keys of yt-dlp's info dictionary that a download from it reads or gofi leaves out.
const (
	// infoID is the key of the video's ID, without which yt-dlp refuses the info.
	infoID = "id"
	// infoFormats is the key of the formats yt-dlp picks the download's from.
	infoFormats = "formats"
	// infoURL is the key of a format's media URL.
	infoURL = "url"
	// infoHeaders is the key of a format's request headers.
	infoHeaders = "http_headers"
	// infoCookies is the key yt-dlp keeps a format's cookies under, which gofi never passes on.
	infoCookies = "cookies"
	// infoAvailable is the key of the time YouTube starts to serve a format's URL, until which
	// yt-dlp's download would sleep. gofi waits for it instead.
	infoAvailable = "available_at"
)

var (
	// ErrFormatChanged is returned when a renewed media URL serves another file than the stream
	// was reading.
	ErrFormatChanged = errors.New("the renewed stream is another file")
	// direct lists the protocols gofi fetches itself.
	direct = []string{"https", "http"}
)

// Codec returns the format the audio arrives in, which ffmpeg decodes.
//
// Returns:
//   - audio.Codec: such as WebM, or the default format's when yt-dlp named none.
func (a *Audio) Codec() audio.Codec {
	ext := a.ext
	if ext == "" {
		ext = defaultExt
	}

	return audio.CodecForExtension("." + ext)
}

// Fetchable reports whether gofi fetches the media itself. That takes a plain HTTP or HTTPS file at
// an address the resolver trusts, such as an https address on one of YouTube's media hosts.
//
// Its URL is signed, so gofi asks for it without cookies even when yt-dlp holds some for its host.
// A URL YouTube refuses without them goes to yt-dlp's download instead. Media anywhere else goes
// there too, since gofi does not fetch it on yt-dlp's word.
//
// Returns:
//   - bool: whether the direct path plays it.
func (a *Audio) Fetchable() bool {
	if a.URL == "" || !slices.Contains(direct, a.protocol) {
		return false
	}

	target, err := url.Parse(a.URL)

	return err == nil && target.User == nil && a.trusts(target)
}

// Request returns a request for a range of the media.
//
// Parameters:
//   - ctx: bounds the request.
//   - first: the first byte.
//   - last: the last byte.
//
// Returns:
//   - *[http.Request]: the request, with the headers that go with the URL.
//   - error: an error for a URL that does not parse, with the URL cut to its host.
func (a *Audio) Request(ctx context.Context, first, last int64) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("request audio: %w", httpx.RedactHost(err))
	}

	req.Header = a.Header.Clone()
	req.Header.Set("Range", httpx.RangeHeader(first, last))

	return req, nil
}

// WaitAvailable waits until YouTube serves the URL, at most 30 seconds after the resolve.
//
// Parameters:
//   - ctx: cuts the wait short.
//
// Returns:
//   - error: the cause of ctx when it ended first, or nil.
func (a *Audio) WaitAvailable(ctx context.Context) error {
	timer := time.NewTimer(time.Until(a.Available))
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return fmt.Errorf("wait for the audio: %w", context.Cause(ctx))
	case <-timer.C:
		return nil
	}
}

// available returns when YouTube serves the format's URL at the latest.
//
// Returns:
//   - [time.Time]: the time yt-dlp gave, or 30 seconds from now when that is later.
func (f *format) available() time.Time {
	at, latest := time.Unix(int64(f.AvailableAt), 0), time.Now().Add(availableLimit)
	if at.After(latest) {
		return latest
	}

	return at
}

// resolve asks yt-dlp for a video's audio format and its media URL, without downloading, with the
// arguments' cookie pair or none.
//
// The media URL is at a host that DNS has an address for, when YouTube names one.
//
// Parameters:
//   - ctx: bounds the run and the DNS lookups.
//   - ref: the video ID.
//   - id: the format ID to renew, or "" for the best audio.
//   - args: the run's arguments, with the source's cookie pair or without one.
//
// Returns:
//   - *Audio: the format.
//   - error: an error for a bad ref, [ytdlp.ErrBadOutput], the cause of ctx, or the run's failure.
func (r *Resolver) resolve(ctx context.Context, ref, id string, args ytdlp.Args) (*Audio, error) {
	page, err := links.VideoPage(ref)
	if err != nil {
		return nil, err
	}

	// The controller opens a track on its own goroutine, so a slow resolve must not hold it for
	// long. The bound applies to the resolve alone, and not to the stream that follows.
	limited, cancel := context.WithTimeout(ctx, resolveLimit)
	defer cancel()

	var (
		found  resolved
		chosen format
	)

	err = r.runner.Read(limited, args.Resolve(page, id), &found)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", ref, err)
	}

	err = json.Unmarshal(found.Format, &chosen)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w: %w", ref, ytdlp.ErrBadOutput, err)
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

	// A length yt-dlp leaves out is 0, and one too long for a Duration is the longest.
	length, _ := audio.SecondsTime(chosen.Duration)

	chosen.URL = r.reachable(limited, chosen.URL)

	// A caller that stops waiting cuts the lookups short. The cache must not keep a URL whose host
	// may have no address.
	if ctx.Err() != nil {
		return nil, fmt.Errorf("resolve %s: %w", ref, context.Cause(ctx))
	}

	return &Audio{
		Header: header, URL: chosen.URL, FormatID: chosen.FormatID, ext: chosen.Ext, protocol: chosen.Protocol,
		Size: size, Chunk: chunk, Duration: length, Info: downloadInfo(&found, chosen.URL, header), trusts: r.trusts,
		Available: chosen.available(), asked: false,
	}, nil
}

// downloadInfo builds the info dictionary yt-dlp's --load-info-json reads for a download that skips
// extracting the video again.
//
// It holds the video's own details, with the chosen format as its only one. The format's headers
// are the ones gofi requests the media with, so no Cookie header and no cookies pass back to
// yt-dlp, which reads the browser's cookies itself. It leaves out the time the URL becomes
// available, which [Audio.WaitAvailable] waits for before the download starts.
//
// Parameters:
//   - found: what the resolve printed.
//   - address: the format's media URL.
//   - header: the format's request headers, without cookies.
//
// Returns:
//   - []byte: the info as JSON, or nil when the resolve printed no video ID or no format.
func downloadInfo(found *resolved, address string, header http.Header) []byte {
	var video, chosen map[string]json.RawMessage

	if json.Unmarshal(found.Video, &video) != nil || json.Unmarshal(found.Format, &chosen) != nil {
		return nil
	}

	if len(video[infoID]) == 0 || len(chosen) == 0 {
		return nil
	}

	headers := make(map[string]string, len(header))
	for name := range header {
		headers[name] = header.Get(name)
	}

	// A map of strings always encodes, and so does a string.
	encoded, _ := json.Marshal(headers)

	chosen[infoURL], _ = json.Marshal(address)

	delete(video, infoCookies)
	delete(chosen, infoCookies)
	delete(chosen, infoAvailable)

	chosen[infoHeaders] = encoded

	formats, err := json.Marshal([]map[string]json.RawMessage{chosen})
	if err != nil {
		return nil
	}

	video[infoFormats] = formats

	info, err := json.Marshal(video)
	if err != nil {
		return nil
	}

	return info
}
