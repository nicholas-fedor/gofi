// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package notify

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/settings/mocks"
)

// sent is one notification the fake sender was asked to show.
type sent struct {
	// at is when it was sent.
	at time.Time
	// summary is the title line.
	summary string
	// body is the text under the title.
	body string
}

// fakeSender records what a watcher sends, failing each send with err when it is set.
type fakeSender struct {
	// err is what each send returns.
	err error
	// list holds the sends so far.
	list []sent
	// mu guards list.
	mu sync.Mutex
}

// syncBuffer is a log destination that the watcher and the test can share.
type syncBuffer struct {
	// buf is the log's text.
	buf bytes.Buffer
	// mu guards the buffer.
	mu sync.Mutex
}

// errNoDaemon is the failure of a fake sender with no service behind it.
var errNoDaemon = errors.New("no notification daemon")

// send records a send.
//
// Parameters:
//   - _: the unused context.
//   - summary: the title line.
//   - body: the body.
//
// Returns:
//   - error: the fake's err.
func (f *fakeSender) send(_ context.Context, summary, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.list = append(f.list, sent{at: time.Now(), summary: summary, body: body})

	return f.err
}

// sends returns the sends so far.
//
// Returns:
//   - []sent: a copy of the sends.
func (f *fakeSender) sends() []sent {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.list)
}

// Write appends to the log.
//
// Parameters:
//   - p: the bytes.
//
// Returns:
//   - int: the bytes written.
//   - error: always nil.
func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

// String returns the log so far.
//
// Returns:
//   - string: the log.
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// nopLog returns a logger that drops everything.
//
// Returns:
//   - *zerolog.Logger: the logger.
func nopLog() *zerolog.Logger {
	log := zerolog.Nop()

	return &log
}

// snapshot returns a snapshot of a queue of five tracks with entry current, in state status.
//
// Parameters:
//   - status: the transport status.
//   - current: the ID of the current entry, from 1 to 5, or 0 for none.
//
// Returns:
//   - *playback.State: the snapshot.
func snapshot(status playback.Status, current uint64) *playback.State {
	entries := make([]queue.Entry, 0, 5)
	for id := range uint64(5) {
		entries = append(entries, queue.Entry{ID: id + 1, Item: queue.Item{
			Source: "local", Ref: "/music/track.flac", Title: "Track " + string(rune('1'+id)), Artist: "Artist",
			Album: "Album", Format: audio.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0},
			Year: 2001, Duration: time.Minute,
		}})
	}

	return &playback.State{
		Err: nil, StreamTitle: "", Queue: entries, Stream: audio.Live{}, Version: 1, Current: current,
		Position: 0, Duration: time.Minute, Volume: 1, Status: status, Repeat: queue.RepeatOff, Shuffle: false,
	}
}

// enabled returns the notifications.enabled setting with a value.
//
// Parameters:
//   - t: the test.
//   - on: the value.
//
// Returns:
//   - settings.Value: the setting.
func enabled(t *testing.T, on bool) settings.Value {
	t.Helper()

	def, err := settings.Builtin().Lookup(settings.NotificationsKey)
	require.NoError(t, err)

	return settings.Value{Text: strconv.FormatBool(on), Def: def, Default: false}
}

// notificationsOn returns settings with notifications on.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *mocks.MockReader: the settings.
func notificationsOn(t *testing.T) *mocks.MockReader {
	t.Helper()

	cfg := mocks.NewMockReader(t)
	cfg.EXPECT().Get(mock.Anything, settings.NotificationsKey).Return(enabled(t, true), nil).Maybe()

	return cfg
}
