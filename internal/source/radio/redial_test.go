// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// testStation is the URL the scripted stations answer for.
const testStation = "http://station.example/live"

// errRefused is what a scripted station that is down fails with.
var errRefused = errors.New("connection refused")

// scriptedTransport answers each request with what answer gives for its number, without a network.
// It records when each request came, so redials can run in a synctest bubble.
type scriptedTransport struct {
	// start is when the drop happened.
	start time.Time
	// answer gives the response to the request numbered n from 0.
	answer func(n int) (*http.Response, error)
	// at lists when each request came, after start.
	at []time.Duration
	// mu guards at.
	mu sync.Mutex
}

// flakyStation is a station whose first listener hears a while and is cut off mid-frame, and whose
// second listener is refused. Its later listeners hear it with another metadata interval and
// another title.
type flakyStation struct {
	// conns counts the connections.
	conns int
	// mu guards conns.
	mu sync.Mutex
}

// RoundTrip records the request and answers it.
//
// Returns:
//   - *http.Response: the scripted response.
//   - error: the scripted failure.
func (s *scriptedTransport) RoundTrip(*http.Request) (*http.Response, error) {
	s.mu.Lock()
	n := len(s.at)
	s.at = append(s.at, time.Since(s.start))
	s.mu.Unlock()

	return s.answer(n)
}

// times returns when each request came.
//
// Returns:
//   - []time.Duration: the time of each request since the test began.
func (s *scriptedTransport) times() []time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.at)
}

// serve answers one listener.
//
// Parameters:
//   - w: receives the answer.
//   - r: the request.
func (f *flakyStation) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.conns++
	n := f.conns
	f.mu.Unlock()

	w.Header().Set("Content-Type", "audio/mpeg")

	switch n {
	case 1:
		w.Header().Set("Icy-Metaint", "1000")

		// 100 frames, the last cut short, are about 2.6 seconds of audio, which the listener plays
		// before it meets the drop after them.
		mp3 := append(silentFrames(100), silentFrames(1)[:200]...)
		_, _ = w.Write(icyStream(mp3, 1000, []string{"StreamTitle='First';"}))

		_ = http.NewResponseController(w).Flush()

		// Ends the connection mid-frame.
		panic(http.ErrAbortHandler)
	case 2:
		w.WriteHeader(http.StatusServiceUnavailable)
	default:
		w.Header().Set("Icy-Metaint", "700")
		_, _ = w.Write(icyStream(silentFrames(400), 700, []string{"StreamTitle='Second';"}))

		<-r.Context().Done()
	}
}

// connections returns how many listeners connected.
//
// Returns:
//   - int: the count.
func (f *flakyStation) connections() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.conns
}

// silentFrames returns n silent MPEG-1 layer III frames at 128 kbit/s and 44.1 kHz in mono.
//
// Parameters:
//   - n: how many frames to return.
//
// Returns:
//   - []byte: the frames.
func silentFrames(n int) []byte {
	frame := make([]byte, 417)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0xc0})

	return bytes.Repeat(frame, n)
}

// audioResponse is a station's answer with body as its audio.
//
// Parameters:
//   - body: the audio.
//
// Returns:
//   - *http.Response: the response.
func audioResponse(body io.ReadCloser) *http.Response {
	header := http.Header{}
	header.Set("Content-Type", "audio/mpeg")

	return &http.Response{StatusCode: http.StatusOK, Header: header, Body: body}
}

// scripted returns a source whose requests transport answers.
//
// Parameters:
//   - transport: answers the requests.
//
// Returns:
//   - *Source: the source.
func scripted(transport *scriptedTransport) *Source {
	return NewSource(&http.Client{Transport: transport})
}

// TestRedialBackoff covers the waits between redials of a station that stays down. They are 1, 2,
// 4, 8, and 16 seconds and then 30 seconds at most. Once two minutes have passed since the drop,
// the redials give up with the last failure.
func TestRedialBackoff(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		transport := &scriptedTransport{start: time.Now(), answer: func(int) (*http.Response, error) {
			return nil, errRefused
		}}

		_, err := scripted(transport).redial(t.Context(), testStation, new(audio.LiveFeed))
		require.ErrorIs(t, err, errDropped)
		require.ErrorIs(t, err, errRefused)

		seconds := []int{1, 3, 7, 15, 31, 61, 91, 121}
		want := make([]time.Duration, 0, len(seconds))

		for _, s := range seconds {
			want = append(want, time.Duration(s)*time.Second)
		}

		assert.Equal(t, want, transport.times())
	})
}

// TestRedialRecovers covers a station that answers again after two refusals. The third redial
// comes three seconds after the drop and returns its audio.
func TestRedialRecovers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		mp3 := silentFrames(20)
		transport := &scriptedTransport{start: time.Now(), answer: func(n int) (*http.Response, error) {
			if n < 2 {
				return &http.Response{StatusCode: http.StatusServiceUnavailable, Header: http.Header{}, Body: http.NoBody}, nil
			}

			return audioResponse(io.NopCloser(bytes.NewReader(mp3))), nil
		}}

		stream, err := scripted(transport).redial(t.Context(), testStation, new(audio.LiveFeed))
		require.NoError(t, err)

		got, err := io.ReadAll(stream.Body)
		require.NoError(t, err)
		require.NoError(t, stream.Body.Close())

		assert.Equal(t, mp3, got)
		assert.Equal(t, []time.Duration{time.Second, 3 * time.Second, 7 * time.Second}, transport.times())
		assert.NotNil(t, stream.Redial, "the new connection redials in turn")
	})
}

// TestRedialLogsOnce covers each failed attempt to reconnect to a dropped station being logged once
// and then the attempt that answers.
func TestRedialLogsOnce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		transport := &scriptedTransport{start: time.Now(), answer: func(n int) (*http.Response, error) {
			if n < 2 {
				return nil, errRefused
			}

			return audioResponse(io.NopCloser(bytes.NewReader(silentFrames(20)))), nil
		}}

		var logged bytes.Buffer

		log := zerolog.New(&logged).Level(zerolog.DebugLevel)

		stream, err := scripted(transport).redial(log.WithContext(t.Context()), testStation, new(audio.LiveFeed))
		require.NoError(t, err)
		require.NoError(t, stream.Body.Close())

		var messages []string

		for line := range bytes.Lines(logged.Bytes()) {
			var entry struct {
				Message string `json:"message"`
			}

			require.NoError(t, json.Unmarshal(line, &entry))

			messages = append(messages, entry.Message)
		}

		assert.Equal(t, []string{"a station did not answer", "a station did not answer", "a station answered"}, messages)
	})
}

// TestRedialNeedsAudio covers a station that answers but sends no audio, at once or ever. Such a
// connection does not count, and the redials go on until they give up.
func TestRedialNeedsAudio(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// body returns the connection's audio.
		body func() io.ReadCloser
	}{
		{name: "hangs up", body: func() io.ReadCloser { return http.NoBody }},
		{name: "stalls", body: func() io.ReadCloser {
			reader, _ := io.Pipe()

			return reader
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				transport := &scriptedTransport{start: time.Now(), answer: func(int) (*http.Response, error) {
					return audioResponse(tt.body()), nil
				}}

				_, err := scripted(transport).redial(t.Context(), testStation, new(audio.LiveFeed))
				require.ErrorIs(t, err, errDropped)
				require.ErrorIs(t, err, errSilent)
			})
		})
	}
}

// TestRedialCanceled covers the stream closing while its station redials. The redials stop at
// once with ctx's error rather than giving up later.
func TestRedialCanceled(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		transport := &scriptedTransport{start: time.Now(), answer: func(int) (*http.Response, error) {
			return nil, errRefused
		}}

		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()

		_, err := scripted(transport).redial(ctx, testStation, new(audio.LiveFeed))
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.NotErrorIs(t, err, errDropped)
		assert.Len(t, transport.times(), 1)
	})
}

// TestStationDropsAndRecovers covers a station whose connection drops mid-frame and that refuses
// before it answers again. The stream plays on without ending, with silence and a report of
// reconnecting until it does. The new connection's metadata, at another interval, gives its title.
func TestStationDropsAndRecovers(t *testing.T) {
	t.Parallel()

	flaky := &flakyStation{}
	server := httptest.NewServer(http.HandlerFunc(flaky.serve))
	t.Cleanup(server.Close)

	src := NewSource(httpx.NewClient())
	src.backoff = backoff{first: 10 * time.Millisecond, limit: 20 * time.Millisecond, giveUp: 5 * time.Second, stall: time.Second, headers: time.Second}

	registry := source.NewRegistry()
	registry.Register(source.RadioKey, source.Player{Open: src})

	dec, err := open.New(registry, nil, nil).Open(t.Context(), &queue.Item{Source: source.RadioKey, Ref: server.URL + "/live"})
	require.NoError(t, err)

	t.Cleanup(func() { _ = dec.Stream.Close() })

	live, ok := dec.Stream.(*decode.Live)
	require.True(t, ok)

	waitTitle(t, dec.Live, "First")

	out := make([][2]float64, 4096)
	reconnected := false

	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		n, playing := live.Stream(out)
		require.True(t, playing, "the stream plays on through the drop")
		require.Equal(t, len(out), n)

		reconnected = reconnected || live.Reconnecting()

		if reconnected && flaky.connections() >= 3 && !live.Reconnecting() {
			break
		}

		require.True(t, time.Now().Before(deadline), "the station never came back")
	}

	// The new connection's metadata parses from its own first interval, into the same feed.
	waitTitle(t, dec.Live, "Second")
	assert.Equal(t, 3, flaky.connections())
}
