// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloudtest

import (
	"bytes"
	"embed"
	"net/http"
	"net/url"
	"strings"
	"time"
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
	// progressivePath is the CDN path of the progressive MP3 and of the preview.
	progressivePath = "/media/track.mp3"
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
		StreamProgressive: {StreamProgressive, "mp3/http"}, StreamMP3: {StreamMP3, "mp3/hls"},
		StreamAAC: {StreamAAC, "aac160/hls"}, StreamAAC96: {StreamAAC96, "aac96/hls"},
		StreamPreview: {StreamPreview, "mp3/http-preview"}, StreamDRM: {StreamAAC, kindDRM + "/hls"},
	}
	// mediaPaths are the CDN paths the stream links redirect to, by their paths after /streams/.
	mediaPaths = map[string]string{
		"mp3/http": progressivePath, "mp3/http-preview": progressivePath, "mp3/hls": "/media/mp3/mp3.m3u8",
		"aac160/hls": "/media/aac160/aac.m3u8", "aac96/hls": "/media/aac96/aac.m3u8",
		kindDRM + "/hls": "/media/" + kindDRM + "/aac.m3u8",
	}
)

// streams answers /tracks/{urn}/streams: the links of the track's transcodings, each on the API
// host, where the account's token opens it, and HTTP 403 for a blocked track.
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
	case track.Access == AccessBlocked:
		apiError(resp, http.StatusForbidden)

		return
	default:
	}

	base := f.APIURL() + "/tracks/" + url.PathEscape(TrackURN(track.ID)) + "/streams/"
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

	if !ok || !known || track.Access == AccessBlocked {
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
		case path == progressivePath:
			f.progressive(resp, req)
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

// progressive serves the progressive MP3 with byte ranges, and records each request's range.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) progressive(resp http.ResponseWriter, req *http.Request) {
	f.mu.Lock()

	f.ranges = append(f.ranges, req.Header.Get("Range"))
	f.mu.Unlock()

	data, err := media.ReadFile("testdata/track.mp3")
	if err != nil {
		http.Error(resp, err.Error(), http.StatusInternalServerError)

		return
	}

	resp.Header().Set("Content-Type", "audio/mpeg")
	http.ServeContent(resp, req, "track.mp3", time.Time{}, bytes.NewReader(data))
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
