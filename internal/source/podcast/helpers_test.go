// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// host is a fake podcast host that serves a public feed and a private one, and their episodes, some
// with byte ranges.
type host struct {
	// server is the HTTP server.
	server *httptest.Server
	// audio is the MP3 episode's file.
	audio []byte
	// feeds counts the private feed's requests.
	feeds atomic.Int64
	// dropOnce makes the next request for the whole ranged episode end its connection halfway.
	dropOnce atomic.Bool
}

// Episode files.
const (
	// frameSize is the size of one silent MP3 frame at 128 kbit/s and 44.1 kHz.
	frameSize = 417
	// episodeFrames is how many frames the MP3 episode holds, about 26 seconds.
	episodeFrames = 1000
	// spliceLead is how far before the offset a splice of the episode starts. That is 10 frames of
	// 1152 samples at 44.1 kHz, the 9 the decoder refills its state from, and 1 more for the caller
	// to drop.
	spliceLead = 10 * 1152 * time.Second / 44100
)

// hostFeed is the host's feed, in which %[1]s becomes the host's address. Its episodes are:
//   - an MP3 file served with ranges, with an image of its own.
//   - the same file served without ranges, without an image.
//   - an M4A file, whose image the host does not have.
//   - a file of an unknown format, whose image is audio.
//   - a file the host does not have.
const hostFeed = `<?xml version="1.0"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel>
  <title>Song Exploder</title><itunes:author>Hrishikesh Hirway</itunes:author>
  <itunes:image href="%[1]s/cover.png"/>
  <item><title>Ranged</title><guid>e1</guid><pubDate>Fri, 09 Oct 2026 07:00:00 GMT</pubDate>
    <itunes:image href="%[1]s/episode.png"/>
    <itunes:duration>26</itunes:duration><enclosure url="%[1]s/ranged.mp3" type="audio/mpeg"/></item>
  <item><title>Whole</title><guid>e2</guid><pubDate>Thu, 08 Oct 2026 07:00:00 GMT</pubDate>
    <enclosure url="%[1]s/whole.mp3?token=secret" type="audio/mpeg"/></item>
  <item><title>Apple</title><guid>e3</guid><pubDate>Wed, 07 Oct 2026 07:00:00 GMT</pubDate>
    <itunes:image href="%[1]s/gone.png"/>
    <enclosure url="%[1]s/apple.m4a" type="audio/x-m4a"/></item>
  <item><title>Mystery</title><guid>e4</guid><pubDate>Tue, 06 Oct 2026 07:00:00 GMT</pubDate>
    <itunes:image href="%[1]s/ranged.mp3"/>
    <enclosure url="%[1]s/mystery" type="audio/x-unknown"/></item>
  <item><title>Gone</title><guid>e5</guid><pubDate>Mon, 05 Oct 2026 07:00:00 GMT</pubDate>
    <enclosure url="%[1]s/gone.mp3" type="audio/mpeg"/></item>
</channel></rss>`

// newHost starts a fake podcast host, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *host: the host.
func newHost(t *testing.T) *host {
	t.Helper()

	served := &host{server: nil, audio: silentFrames(episodeFrames), feeds: atomic.Int64{}, dropOnce: atomic.Bool{}}
	modified := time.Date(2026, time.October, 1, 0, 0, 0, 0, time.UTC)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /feed.xml", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, hostFeed, served.server.URL)
	})
	mux.HandleFunc("GET /p/"+testToken+"/feed.xml", func(w http.ResponseWriter, _ *http.Request) {
		served.feeds.Add(1)

		_, _ = fmt.Fprintf(w, privateFeed, served.server.URL, testToken)
	})
	mux.HandleFunc("GET /ranged.mp3", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")

		if r.Header.Get("Range") == "" && served.dropOnce.CompareAndSwap(true, false) {
			w.Header().Set("Content-Length", strconv.Itoa(len(served.audio)))
			_, _ = w.Write(served.audio[:len(served.audio)/2])

			panic(http.ErrAbortHandler)
		}

		http.ServeContent(w, r, "ranged.mp3", modified, bytes.NewReader(served.audio))
	})
	mux.HandleFunc("GET /whole.mp3", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(served.audio)
	})
	mux.HandleFunc("GET /apple.m4a", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mp4")
		http.ServeContent(w, r, "apple.m4a", modified, bytes.NewReader([]byte("....ftypM4A not audio at all")))
	})
	mux.HandleFunc("GET /mystery", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("?"))
	})
	for _, name := range []string{"cover", "episode"} {
		mux.HandleFunc("GET /"+name+".png", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte(name + " picture"))
		})
	}

	served.server = httptest.NewServer(mux)
	t.Cleanup(served.server.Close)

	return served
}

// silentFrames returns n silent MPEG-1 layer III frames at 128 kbit/s and 44.1 kHz in mono.
//
// Parameters:
//   - n: how many frames to return.
//
// Returns:
//   - []byte: the frames.
func silentFrames(n int) []byte {
	frame := make([]byte, frameSize)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0xc0})

	return bytes.Repeat(frame, n)
}

// subscribed opens a database in a temporary directory with the host's podcast added, and a source
// of it.
//
// Parameters:
//   - t: the test.
//   - served: the host.
//
// Returns:
//   - *Source: the source.
//   - *store.Store: the database, closed when the test ends.
//   - map[string]podcasts.Episode: the episodes by title.
func subscribed(t *testing.T, served *host) (*Source, *store.Store, map[string]podcasts.Episode) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	lib := podcasts.NewLibrary(db, httpx.NewClient())

	podcast, err := lib.Add(t.Context(), served.server.URL+"/feed.xml")
	require.NoError(t, err)

	return NewSource(db, httpx.NewClient(), lib), db, episodesOf(t, db, podcast.ID)
}

// testToken is the private feed's token, which only the secrets store may hold.
const testToken = "tok-91be44d0c7"

// privateFeed is the host's feed at an address with the token in its path.
//
// Its audio and cover art addresses have the token in their query strings. It lists an MP3 episode
// served with ranges and one the host does not have. %[1]s becomes the host's address and %[2]s the
// token.
const privateFeed = `<?xml version="1.0"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel>
  <title>Members Only</title><itunes:image href="%[1]s/cover.png?sig=%[2]s"/>
  <item><title>Ranged</title><guid>m1</guid><pubDate>Fri, 09 Oct 2026 07:00:00 GMT</pubDate>
    <itunes:duration>26</itunes:duration><enclosure url="%[1]s/ranged.mp3?sig=%[2]s" type="audio/mpeg"/></item>
  <item><title>Gone</title><pubDate>Thu, 08 Oct 2026 07:00:00 GMT</pubDate>
    <enclosure url="%[1]s/gone.mp3?sig=%[2]s" type="audio/mpeg"/></item>
</channel></rss>`

// subscribedPrivate opens a database in a temporary directory with the host's private podcast
// added.
//
// The podcast's address is in an in-memory secrets store. The source it returns has a library that
// is not the one that added the podcast, so it knows no audio address until it fetches the feed.
//
// Parameters:
//   - t: the test.
//   - served: the host.
//
// Returns:
//   - *Source: the source.
//   - podcasts.Podcast: the podcast.
//   - map[string]podcasts.Episode: the episodes by title.
func subscribedPrivate(t *testing.T, served *host) (*Source, podcasts.Podcast, map[string]podcasts.Episode) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	creds := secretstest.NewMemory()
	opener := func(context.Context) (secrets.Store, error) { return creds, nil }

	adder := podcasts.NewLibrary(db, httpx.NewClient())
	adder.UseSecrets(opener)

	podcast, err := adder.AddPrivate(t.Context(), served.server.URL+"/p/"+testToken+"/feed.xml")
	require.NoError(t, err)

	lib := podcasts.NewLibrary(db, httpx.NewClient())
	lib.UseSecrets(opener)

	return NewSource(db, httpx.NewClient(), lib), podcast, episodesOf(t, db, podcast.ID)
}

// episodesOf returns a podcast's episodes by title.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - podcastID: the podcast's ID.
//
// Returns:
//   - map[string]podcasts.Episode: the episodes.
func episodesOf(t *testing.T, db *store.Store, podcastID int64) map[string]podcasts.Episode {
	t.Helper()

	episodes, err := podcasts.Episodes(t.Context(), db, podcastID, 0)
	require.NoError(t, err)

	byTitle := map[string]podcasts.Episode{}
	for _, episode := range episodes {
		byTitle[episode.Title] = episode
	}

	return byTitle
}

// refOf returns the ref of an episode in db.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - episode: the episode.
//
// Returns:
//   - string: the ref.
func refOf(t *testing.T, db *store.Store, episode podcasts.Episode) string {
	t.Helper()

	podcast, err := podcasts.Get(t.Context(), db, episode.PodcastID)
	require.NoError(t, err)

	episodes, err := podcasts.Episodes(t.Context(), db, podcast.ID, 0)
	require.NoError(t, err)

	number := slices.IndexFunc(episodes, func(listed podcasts.Episode) bool { return listed.ID == episode.ID })
	require.GreaterOrEqual(t, number, 0, "the podcast lists the episode")

	return ipctest.Played(t, db, podcast.Title, strconv.Itoa(number+1)).Ref
}
