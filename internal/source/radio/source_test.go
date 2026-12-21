// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// describedStation serves an MP3 stream whose response gives everything a station can say about
// itself. That is its name, genre, description, and bitrate, with ICY metadata.
//
// Parameters:
//   - t: the test.
//   - mp3: the audio bytes.
//
// Returns:
//   - *httptest.Server: the station.
func describedStation(t *testing.T, mp3 []byte) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Icy-Name", "SomaFM: Groove Salad")
		w.Header().Set("Icy-Genre", "Ambient Chill")
		w.Header().Set("Icy-Description", "Ambient beats & grooves")
		w.Header().Set("Icy-Br", "128")
		w.Header().Set("Icy-Metaint", strconv.Itoa(len(mp3)))
		_, _ = w.Write(icyStream(mp3, len(mp3), nil))
	}))

	t.Cleanup(server.Close)

	return server
}

// silentStation serves an MP3 stream whose response says nothing about it but its media type.
//
// Parameters:
//   - t: the test.
//   - mp3: the audio bytes.
//
// Returns:
//   - *httptest.Server: the station.
func silentStation(t *testing.T, mp3 []byte) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write(mp3)
	}))

	t.Cleanup(server.Close)

	return server
}

// station serves an MP3 stream with ICY metadata to clients that ask for it.
//
// Parameters:
//   - t: the test.
//   - mp3: the audio bytes.
//
// Returns:
//   - *httptest.Server: the station.
func station(t *testing.T, mp3 []byte) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/midi":
			w.Header().Set("Content-Type", "audio/midi")
		case "/gone":
			w.WriteHeader(http.StatusNotFound)

			return
		default:
			w.Header().Set("Content-Type", "audio/mpeg")
		}

		if r.Header.Get("Icy-Metadata") != "1" {
			_, _ = w.Write(mp3)

			return
		}

		w.Header().Set("Icy-Metaint", strconv.Itoa(len(mp3)/2))
		_, _ = w.Write(icyStream(mp3, len(mp3)/2, []string{"StreamTitle='Air - La femme d'argent';"}))
	}))

	t.Cleanup(server.Close)

	return server
}

// TestOpen covers a station's audio arriving without its metadata and its title being set in the
// stream's feed.
func TestOpen(t *testing.T) {
	t.Parallel()

	mp3 := bytes.Repeat([]byte("mp3!"), 100)
	server := station(t, mp3)
	stream, err := NewSource(httpx.NewClient()).Open(t.Context(), server.URL+"/live")
	require.NoError(t, err)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, mp3, got)
	assert.Equal(t, audio.CodecMP3, stream.Codec)

	waitTitle(t, stream.Live, "Air - La femme d'argent")
}

// waitTitle waits until a stream's feed has want on air.
//
// Parameters:
//   - t: the test.
//   - feed: the stream's feed.
//   - want: the title.
func waitTitle(t *testing.T, feed *audio.LiveFeed, want string) {
	t.Helper()

	require.NotNil(t, feed, "a station's stream has a feed")
	require.Eventually(t, func() bool {
		now, _ := feed.Take()

		return now.Title == want
	}, 5*time.Second, 5*time.Millisecond, "the title %q comes", want)
}

// TestOpenRefusals covers a bad URL, a station that refuses, a format gofi cannot decode yet,
// and a station that is gone.
func TestOpenRefusals(t *testing.T) {
	t.Parallel()

	server := station(t, []byte("abcd"))
	source := NewSource(httpx.NewClient())
	ctx := t.Context()

	_, err := source.Open(ctx, "ftp://station.example/live")
	require.ErrorIs(t, err, errBadURL)

	_, err = source.Open(ctx, server.URL+"/gone")
	require.ErrorIs(t, err, errStation)

	_, err = source.Open(ctx, server.URL+"/midi")
	require.ErrorIs(t, err, errUnknownFormat)

	stream, err := source.Open(ctx, server.URL+"/live")
	require.NoError(t, err)

	_, err = io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())

	server.Close()

	_, err = source.Open(ctx, server.URL+"/live")
	require.Error(t, err)
}

// TestOpenReportsStream covers what a station's response says about its stream being set in the
// stream's feed as it opens, for a station that sends every header and one that sends only its
// media type. The audio arrives intact either way.
func TestOpenReportsStream(t *testing.T) {
	t.Parallel()

	mp3 := bytes.Repeat([]byte("mp3!"), 100)

	tests := []struct {
		// name names the case.
		name string
		// server is the station.
		server *httptest.Server
		// want is the report.
		want audio.Live
	}{
		{
			name:   "every header",
			server: describedStation(t, mp3),
			want: audio.Live{
				Name: "SomaFM: Groove Salad", Genre: "Ambient Chill", Description: "Ambient beats & grooves",
				Format:   audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
				Variable: false, ICY: true,
			},
		},
		{
			name:   "no headers",
			server: silentStation(t, mp3),
			want: audio.Live{
				Name: "", Genre: "", Description: "",
				Format:   audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 0},
				Variable: false, ICY: false,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stream, err := NewSource(httpx.NewClient()).Open(t.Context(), tt.server.URL+"/live")
			require.NoError(t, err)

			got, err := io.ReadAll(stream.Body)
			require.NoError(t, err)
			require.NoError(t, stream.Body.Close())
			assert.Equal(t, mp3, got)

			require.NotNil(t, stream.Live)
			assert.Equal(t, tt.want, stream.Live.Info)
		})
	}
}

// TestOpenWaitsForAnswer covers the first connection to a station:
//   - one that never sends its headers fails as a station that did not answer, once the wait for
//     headers ends.
//   - one that answers but sends no audio fails within the wait for its first audio.
//   - a station that answers in time keeps playing well past both waits.
func TestOpenWaitsForAnswer(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	// burst is the first audio a station sends, enough to count as connected.
	burst := bytes.Repeat([]byte("mp3!"), redialPrime/4)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/late":
			<-release
		case "/mute":
			w.Header().Set("Content-Type", "audio/mpeg")
			w.WriteHeader(http.StatusOK)
			_ = http.NewResponseController(w).Flush()
			<-release
		default:
			w.Header().Set("Content-Type", "audio/mpeg")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(burst)
			_ = http.NewResponseController(w).Flush()

			time.Sleep(300 * time.Millisecond)
			_, _ = w.Write([]byte("more"))
		}
	}))

	// Cleanups run last first, so the held handlers are let go before the server closes.
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })

	source := NewSource(httpx.NewClient())
	source.backoff = backoff{
		first: 10 * time.Millisecond, limit: 20 * time.Millisecond, giveUp: time.Second,
		stall: 100 * time.Millisecond, headers: 100 * time.Millisecond,
	}

	_, err := source.Open(t.Context(), server.URL+"/late")
	require.ErrorIs(t, err, errNoAnswer)

	_, err = source.Open(t.Context(), server.URL+"/mute")
	require.ErrorIs(t, err, errSilent)

	stream, err := source.Open(t.Context(), server.URL+"/live")
	require.NoError(t, err)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, string(burst)+"more", string(got), "the stream outlives the wait for its headers")
}

// TestOpenUserAgent covers a station's request naming gofi and its version to the station.
func TestOpenUserAgent(t *testing.T) {
	t.Parallel()

	agents := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agents <- r.UserAgent()

		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("mp3!"))
	}))
	t.Cleanup(server.Close)

	stream, err := NewSource(httpx.NewClient()).Open(t.Context(), server.URL+"/live")
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, build.UserAgent(), <-agents)
}
