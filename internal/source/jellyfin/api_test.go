// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"bytes"
	"io"
	"math"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestLogin covers a login returning a token that later calls use. It also covers a wrong
// password and a server that answers without a token.
func TestLogin(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"ServerName":"den","Version":"10.11.0"}`)
	})
	ctx := t.Context()

	client := newClient(t, server, "")

	login, err := client.Login(ctx, testUser, secrets.New(testPassword))
	require.NoError(t, err)
	assert.Equal(t, testToken, login.Token.Reveal())
	assert.Equal(t, testUserID, login.UserID)
	assert.Equal(t, "Nick", login.UserName)

	info, err := client.Info(ctx)
	require.NoError(t, err)
	assert.Equal(t, Info{Name: "den", Version: "10.11.0"}, info)

	_, err = newClient(t, server, "").Login(ctx, testUser, secrets.New("wrong"))
	require.ErrorIs(t, err, ErrBadCredentials)
}

// TestLoginWithoutToken covers a server that accepts a login but sends no token.
func TestLoginWithoutToken(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, nil)
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"User":{"Id":""},"AccessToken":""}`)
	})

	_, err := newClient(t, server, "").Login(t.Context(), testUser, secrets.New(testPassword))
	require.ErrorIs(t, err, ErrBadResponse)

	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `nope`)
	})

	_, err = newClient(t, server, "").Login(t.Context(), testUser, secrets.New(testPassword))
	require.ErrorIs(t, err, ErrBadResponse)
}

// TestSourceOpen covers a song streaming through the universal endpoint as a format gofi
// decodes, and a stream in a format it cannot.
func TestSourceOpen(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		assert.Equal(t, streamContainers, query.Get("Container"))
		assert.Equal(t, testDevice, query.Get("DeviceId"))

		switch r.URL.Path {
		case "/Audio/s1/universal":
			w.Header().Set("Content-Type", "audio/flac")
			_, _ = w.Write([]byte("fLaC"))
		case "/Audio/s2/universal":
			w.Header().Set("Content-Type", "audio/midi")
			_, _ = w.Write([]byte("midi"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	source := NewSource(newClient(t, server, testToken), testUserID)

	stream, err := source.Open(t.Context(), "s1")
	require.NoError(t, err)

	body, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, "fLaC", string(body))
	assert.Equal(t, audio.CodecFLAC, stream.Codec)

	_, err = source.Open(t.Context(), "s2")
	require.ErrorIs(t, err, ErrUnknownFormat)

	_, err = source.Open(t.Context(), "s3")
	require.ErrorIs(t, err, ErrNotFound)
}

// TestSourceFFmpegFormats covers the formats the server sends as they are. For a server opened
// with ffmpeg installed, they include those ffmpeg decodes, such as WavPack. Otherwise they are
// those gofi decodes alone.
func TestSourceFFmpegFormats(t *testing.T) {
	t.Parallel()

	var (
		mu         sync.Mutex
		containers []string
	)

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		containers = append(containers, r.URL.Query().Get("Container"))
		mu.Unlock()

		w.Header().Set("Content-Type", "audio/x-wavpack")
		_, _ = w.Write([]byte("wvpk"))
	})
	client := newClient(t, server, testToken)

	for _, src := range []*Source{
		{client: client, userID: testUserID, containers: ffmpegContainers}, NewSource(client, testUserID),
	} {
		stream, err := src.Open(t.Context(), "s1")
		require.NoError(t, err)
		require.NoError(t, stream.Body.Close())
		assert.Equal(t, audio.CodecWavPack, stream.Codec)
	}

	mu.Lock()
	defer mu.Unlock()

	assert.Equal(t, []string{ffmpegContainers, streamContainers}, containers)
}

// TestItemAdded covers reading when the server added an item in the seven fractional digits
// Jellyfin sends. It also covers the zero time for a missing or malformed date.
func TestItemAdded(t *testing.T) {
	t.Parallel()

	want := time.Date(2024, time.May, 1, 10, 0, 0, 123456700, time.UTC)
	assert.Equal(t, want, (&Item{DateCreated: "2024-05-01T10:00:00.1234567Z"}).Added().UTC())
	assert.Zero(t, (&Item{}).Added())
	assert.Zero(t, (&Item{DateCreated: "yesterday"}).Added())
}

// TestItemCodec covers naming a track's codec from its audio stream, or from its container when
// the response lists no streams. It names nothing for a container that lists several formats.
func TestItemCodec(t *testing.T) {
	t.Parallel()

	// tests lists each item and the name Codec should give.
	tests := []struct {
		// name names the case.
		name string
		// item is the track.
		item Item
		// want is the name.
		want string
	}{
		{
			name: "audio stream",
			item: Item{Container: "mov,mp4,m4a", MediaStreams: []MediaStream{
				{Type: "EmbeddedImage", Codec: "mjpeg"}, {Type: "Audio", Codec: "alac"},
			}},
			want: "ALAC",
		},
		{name: "container", item: Item{Container: "flac"}, want: "FLAC"},
		{name: "several containers", item: Item{Container: "mov,mp4,m4a"}, want: ""},
		{name: "stream without a codec", item: Item{MediaStreams: []MediaStream{{Type: "Audio"}}}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.item.Codec())
		})
	}
}

// TestItemKbps covers a track's bitrate from its audio stream, rounded to the nearest kilobit.
// It also covers 0 for a track without an audio stream or whose stream names no bitrate.
func TestItemKbps(t *testing.T) {
	t.Parallel()

	// tests lists each item and the bitrate Kbps should give.
	tests := []struct {
		// name names the case.
		name string
		// item is the track.
		item Item
		// want is the bitrate in kbps.
		want int
	}{
		{
			name: "rounded up", want: 1011,
			item: Item{MediaStreams: []MediaStream{{Type: "EmbeddedImage", BitRate: 5}, {Type: "Audio", BitRate: 1010626}}},
		},
		{name: "rounded down", item: Item{MediaStreams: []MediaStream{{Type: "Audio", BitRate: 320499}}}, want: 320},
		{name: "no bitrate", item: Item{MediaStreams: []MediaStream{{Type: "Audio"}}}, want: 0},
		{name: "negative", item: Item{MediaStreams: []MediaStream{{Type: "Audio", BitRate: -1}}}, want: 0},
		{name: "no streams", item: Item{}, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.item.Kbps())
		})
	}
}

// TestItemLength covers a run time in 100 ns ticks, and the run times that read as unknown: none,
// a negative one, and one too long for a duration, which would otherwise wrap.
func TestItemLength(t *testing.T) {
	t.Parallel()

	// tests lists each run time and the length it gives.
	tests := []struct {
		// name names the case.
		name string
		// ticks is the run time the server sends.
		ticks int64
		// want is the length.
		want time.Duration
	}{
		{name: "known", ticks: 1_800_000_000, want: 3 * time.Minute},
		{name: "none", ticks: 0, want: 0},
		{name: "negative", ticks: -10_000_000, want: 0},
		{name: "too long", ticks: math.MaxInt64, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, (&Item{RunTimeTicks: tt.ticks}).Length())
		})
	}
}

// TestItemGenre covers an item's first genre, and an item without genres.
func TestItemGenre(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Trip Hop", (&Item{Genres: []string{"Trip Hop", "Electronic"}}).Genre())
	assert.Empty(t, (&Item{}).Genre())
}

// TestStreamFrom covers asking again for a song's audio from a byte. It sends the universal
// request a stream opens with, with the same query. It adds a Range header for the rest of the
// file, which the server answers with those bytes.
func TestStreamFrom(t *testing.T) {
	t.Parallel()

	file := []byte("0123456789")

	var (
		mu     sync.Mutex
		ranges []string
		paths  []string
	)

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		ranges = append(ranges, r.Header.Get("Range"))
		paths = append(paths, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()

		w.Header().Set("Content-Type", "audio/flac")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(file))
	})

	client, err := New(server.URL, testDevice, secrets.New(testToken), httpx.NewClient())
	require.NoError(t, err)

	opened, err := client.Stream(t.Context(), testUserID, "s1", streamContainers)
	require.NoError(t, err)
	require.NoError(t, opened.Body.Close())

	resp, err := client.StreamFrom(t.Context(), testUserID, "s1", streamContainers, 4)
	require.NoError(t, err)

	t.Cleanup(func() { _ = resp.Body.Close() })

	_, err = httpx.Partial(resp, 4)
	require.NoError(t, err)

	rest, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "456789", string(rest))

	mu.Lock()
	defer mu.Unlock()

	assert.Equal(t, []string{"", "bytes=4-"}, ranges)
	require.Len(t, paths, 2)
	assert.Equal(t, paths[0], paths[1], "the rest is asked for with the request the stream opened with")
}
