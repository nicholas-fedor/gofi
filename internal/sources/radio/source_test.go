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

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// describedStation serves an MP3 stream whose response says everything a station can say about
// it: its name, genre, description and bitrate, with ICY metadata.
//
// Parameters:
//   - t: the test.
//   - audio: the audio bytes.
//
// Returns:
//   - *httptest.Server: the station.
func describedStation(t *testing.T, audio []byte) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Icy-Name", "SomaFM: Groove Salad")
		w.Header().Set("Icy-Genre", "Ambient Chill")
		w.Header().Set("Icy-Description", "Ambient beats & grooves")
		w.Header().Set("Icy-Br", "128")
		w.Header().Set("Icy-Metaint", strconv.Itoa(len(audio)))
		_, _ = w.Write(icyStream(audio, len(audio), nil))
	}))

	t.Cleanup(server.Close)

	return server
}

// silentStation serves an MP3 stream whose response says nothing about it but its media type.
//
// Parameters:
//   - t: the test.
//   - audio: the audio bytes.
//
// Returns:
//   - *httptest.Server: the station.
func silentStation(t *testing.T, audio []byte) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write(audio)
	}))

	t.Cleanup(server.Close)

	return server
}

// station serves an MP3 stream with ICY metadata to clients that ask for it.
//
// Parameters:
//   - t: the test.
//   - audio: the audio bytes.
//
// Returns:
//   - *httptest.Server: the station.
func station(t *testing.T, audio []byte) *httptest.Server {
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
			_, _ = w.Write(audio)

			return
		}

		w.Header().Set("Icy-Metaint", strconv.Itoa(len(audio)/2))
		_, _ = w.Write(icyStream(audio, len(audio)/2, []string{"StreamTitle='Air - La femme d'argent';"}))
	}))

	t.Cleanup(server.Close)

	return server
}

// TestOpen covers a station's audio arriving without its metadata and its title reaching the
// title box under the station's URL.
func TestOpen(t *testing.T) {
	t.Parallel()

	audio := bytes.Repeat([]byte("mp3!"), 100)
	server := station(t, audio)
	titles := NewTitles()

	stream, err := NewSource(httpx.NewClient(), titles).Open(t.Context(), server.URL+"/live")
	require.NoError(t, err)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, audio, got)
	assert.Equal(t, "station.mp3", stream.Name)

	ref, title, ok := titles.Next(t.Context())
	require.True(t, ok)
	assert.Equal(t, server.URL+"/live", ref)
	assert.Equal(t, "Air - La femme d'argent", title)
}

// TestOpenRefusals covers a bad URL, a station that refuses, a format gofi cannot decode yet,
// and a station that is gone, with titles dropped when there is no box.
func TestOpenRefusals(t *testing.T) {
	t.Parallel()

	server := station(t, []byte("abcd"))
	source := NewSource(httpx.NewClient(), nil)
	ctx := t.Context()

	_, err := source.Open(ctx, "ftp://station.example/live")
	require.ErrorIs(t, err, ErrBadURL)

	_, err = source.Open(ctx, server.URL+"/gone")
	require.ErrorIs(t, err, ErrStation)

	_, err = source.Open(ctx, server.URL+"/midi")
	require.ErrorIs(t, err, ErrUnknownFormat)

	stream, err := source.Open(ctx, server.URL+"/live")
	require.NoError(t, err)

	_, err = io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())

	server.Close()

	_, err = source.Open(ctx, server.URL+"/live")
	require.Error(t, err)
}

// TestOpenReportsStream covers what a station's response says about its stream reaching the
// report box under the station's URL as the stream opens, both from a station that sends every
// header and from one that sends only its media type, with the audio arriving intact either way.
func TestOpenReportsStream(t *testing.T) {
	t.Parallel()

	audio := bytes.Repeat([]byte("mp3!"), 100)

	tests := []struct {
		// name names the case.
		name string
		// server is the station.
		server *httptest.Server
		// want is the report.
		want playback.Stream
	}{
		{
			name:   "every header",
			server: describedStation(t, audio),
			want: playback.Stream{
				Name: "SomaFM: Groove Salad", Genre: "Ambient Chill", Description: "Ambient beats & grooves",
				Format:   media.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
				Variable: false, ICY: true,
			},
		},
		{
			name:   "no headers",
			server: silentStation(t, audio),
			want: playback.Stream{
				Name: "", Genre: "", Description: "",
				Format:   media.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 0},
				Variable: false, ICY: false,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			streams := NewStreams()
			source := NewSource(httpx.NewClient(), nil)
			source.UseStreams(streams)

			stream, err := source.Open(t.Context(), tt.server.URL+"/live")
			require.NoError(t, err)

			got, err := io.ReadAll(stream.Body)
			require.NoError(t, err)
			require.NoError(t, stream.Body.Close())
			assert.Equal(t, audio, got)

			ref, report, ok := streams.Next(t.Context())
			require.True(t, ok)
			assert.Equal(t, tt.server.URL+"/live", ref)
			assert.Equal(t, tt.want, report)
		})
	}
}

// TestOpenWithoutReader covers opening stream after stream while nothing reads the reports, as
// the controller does when the next entry is a station too, without Open ever waiting.
func TestOpenWithoutReader(t *testing.T) {
	t.Parallel()

	server := describedStation(t, []byte("abcd"))
	streams := NewStreams()
	source := NewSource(httpx.NewClient(), nil)
	source.UseStreams(streams)

	for i := range 5 {
		stream, err := source.Open(t.Context(), server.URL+"/live/"+strconv.Itoa(i))
		require.NoError(t, err)
		require.NoError(t, stream.Body.Close())
	}

	for i := range 5 {
		ref, _, ok := streams.Next(t.Context())
		require.True(t, ok)
		assert.Equal(t, server.URL+"/live/"+strconv.Itoa(i), ref, "every station's report waits")
	}
}

// TestOpenWaitsForAnswer covers the first connection to a station: one that never answers with
// its headers fails with ErrNoAnswer once the wait for headers ends, one that answers but sends
// no audio fails within the wait for its first audio, and a station that answers in time keeps
// playing well past both waits.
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

	source := NewSource(httpx.NewClient(), nil)
	source.backoff = backoff{
		first: 10 * time.Millisecond, limit: 20 * time.Millisecond, giveUp: time.Second,
		stall: 100 * time.Millisecond, headers: 100 * time.Millisecond,
	}

	_, err := source.Open(t.Context(), server.URL+"/late")
	require.ErrorIs(t, err, ErrNoAnswer)

	_, err = source.Open(t.Context(), server.URL+"/mute")
	require.ErrorIs(t, err, errSilent)

	stream, err := source.Open(t.Context(), server.URL+"/live")
	require.NoError(t, err)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, string(burst)+"more", string(got), "the stream outlives the wait for its headers")
}
