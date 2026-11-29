// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloudtest

import (
	"bytes"
	"embed"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// The media the CDN serves.
const (
	// kindDRM is the path of AAC under a DRM key.
	kindDRM = "aacdrm"
	// drmKey is the key tag the DRM stream's playlist names, as a Widevine stream's does.
	drmKey = "#EXT-X-KEY:METHOD=SAMPLE-AES,URI=\"data:text/plain;base64,AAAA\"," +
		"KEYFORMAT=\"urn:uuid:edef8ba9-79d6-4ace-a3c8-27dcd51d21ed\",KEYFORMATVERSIONS=\"1\"\n"
	// fakeJPEG is the artwork the CDN serves: the start of a JPEG.
	fakeJPEG = "\xff\xd8\xff\xe0\x00\x10JFIF\x00"
	// previewPath is the CDN path of the preview.
	previewPath = "/media/preview/track.mp3"
)

var (
	// media holds the audio the CDN serves.
	//
	//go:embed testdata/*.mp3 testdata/*.m3u8 testdata/*.mp4 testdata/*.m4s
	media embed.FS
	// links are the stream links the streams answer names, by the transcoding's own field: the
	// field the link goes under, and its path after /streams/. The DRM stream goes under the
	// AAC field, as a DRM transcoding would.
	links = map[string][2]string{
		streamAAC: {streamAAC, "aac160/hls"}, streamAAC96: {streamAAC96, "aac96/hls"},
		streamPreview: {streamPreview, "mp3/http-preview"}, streamDRM: {streamAAC, kindDRM + "/hls"},
	}
	// mediaPaths are the CDN paths the stream links redirect to, by their paths after /streams/.
	mediaPaths = map[string]string{
		"mp3/http-preview": previewPath,
		"aac160/hls":       "/media/aac160/aac.m3u8", "aac96/hls": "/media/aac96/aac.m3u8",
		kindDRM + "/hls": "/media/" + kindDRM + "/aac.m3u8",
	}
)

// CDNCalls returns the CDN's requests so far, as method and path.
//
// Returns:
//   - []string: the requests, in order.
func (f *Fake) CDNCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.cdnCalls...)
}

// Leaks returns how many CDN requests carried an Authorization header, which none may.
//
// Returns:
//   - int: the count.
func (f *Fake) Leaks() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.leaks
}

// streams answers /tracks/{urn}/streams with the links of the track's transcodings. Each link is
// on the API host, where the account's token opens it. A blocked track gets HTTP 403.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) streams(resp http.ResponseWriter, req *http.Request) {
	track, ok := trackByURN(req.PathValue(keyURN))

	switch {
	case !ok:
		apiError(resp, http.StatusNotFound)

		return
	case track.Access == accessBlocked:
		apiError(resp, http.StatusForbidden)

		return
	default:
	}

	base := f.apiURL() + "/tracks/" + url.PathEscape(TrackURN(track.ID)) + "/streams/"
	named := map[string]string{}

	for _, stream := range track.Streams {
		if link, known := links[stream]; known {
			named[link[0]] = base + link[1]
		}
	}

	reply(resp, http.StatusOK, named)
}

// streamLink answers a stream link with a redirect to the signed CDN address of its media, as
// SoundCloud's links do for a request with the account's token.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) streamLink(resp http.ResponseWriter, req *http.Request) {
	track, ok := trackByURN(req.PathValue(keyURN))
	path, known := mediaPaths[req.PathValue("kind")+"/"+req.PathValue("transport")]

	if !ok || !known || track.Access == accessBlocked {
		apiError(resp, http.StatusNotFound)

		return
	}

	signed := f.cdnURL() + path + "?Policy=fake&Signature=" + Signature + "&Key-Pair-Id=fake"

	http.Redirect(resp, req, signed, http.StatusFound)
}

// cdnHandler serves the media and the artwork, and refuses any request that carries an
// Authorization header, which counts as a leak.
//
// Returns:
//   - [http.Handler]: the handler.
func (f *Fake) cdnHandler() http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		f.mu.Lock()

		f.cdnCalls = append(f.cdnCalls, req.Method+" "+req.URL.Path)

		leaked := req.Header.Get("Authorization") != ""
		if leaked {
			f.leaks++
		}

		f.mu.Unlock()

		switch path := req.URL.Path; {
		case leaked:
			http.Error(resp, "the CDN takes no token", http.StatusBadRequest)
		case strings.HasPrefix(path, "/media/"):
			serveMedia(resp, req, path)
		case strings.HasSuffix(path, "-t500x500.jpg"):
			resp.Header().Set("Content-Type", "image/jpeg")

			_, _ = resp.Write([]byte(fakeJPEG)) //nolint:errcheck // A test server's answer.
		default:
			http.NotFound(resp, req)
		}
	})
}

// InitSection returns the initialization section the fake's AAC playlist sends first, for tests to
// compare a stream's start with.
//
// Returns:
//   - []byte: the fragmented MP4 initialization section.
//   - error: the read's failure.
func InitSection() ([]byte, error) {
	data, err := media.ReadFile("testdata/init.mp4")
	if err != nil {
		return nil, fmt.Errorf("read init section: %w", err)
	}

	return data, nil
}

// serveMedia serves a playlist or a segment under /media/<kind>/, the DRM stream's playlist with
// its key tag.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - path: the request's path.
func serveMedia(resp http.ResponseWriter, req *http.Request, path string) {
	kind, name, ok := strings.Cut(strings.TrimPrefix(path, "/media/"), "/")
	if !ok || strings.Contains(name, "/") {
		http.NotFound(resp, req)

		return
	}

	data, err := media.ReadFile("testdata/" + name)
	if err != nil {
		http.NotFound(resp, req)

		return
	}

	if strings.HasSuffix(name, ".m3u8") {
		if kind == kindDRM {
			data = bytes.Replace(data, []byte("#EXTM3U\n"), []byte("#EXTM3U\n"+drmKey), 1)
		}

		resp.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	}

	//nolint:errcheck,gosec // A test server's answer: the embedded fixtures it holds.
	_, _ = resp.Write(data)
}
