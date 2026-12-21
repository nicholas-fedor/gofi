// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package readahead

import (
	"errors"
	"io"
	"sync/atomic"
	"time"
)

// StallGuard reads a response body and closes it when one read waits longer than its idle limit.
//
// A server that keeps a connection open but stops sending then ends the read with a failure saying
// the stream stopped sending. A live station then redials and a track refetches its rest. A
// read-ahead buffer that is full stops reading, so a paused stream never counts as stalled.
type StallGuard struct {
	// body is the response body.
	body io.ReadCloser
	// idle is how long one read may wait for its first byte.
	idle time.Duration
	// stalled reports whether a read waited too long and the body was closed.
	stalled atomic.Bool
}

// StreamIdle is how long a stream may send nothing before [StallGuard] ends it, far longer than any
// gap a station or a server leaves while it plays, and short enough to reconnect before the
// read-ahead runs out at low bitrates.
const StreamIdle = 20 * time.Second

// errStalled is returned by a read of a stream that sent nothing for its idle limit.
var errStalled = errors.New("the stream stopped sending")

// NewStallGuard returns a reader of body that ends a read waiting longer than idle.
//
// Parameters:
//   - body: the response body, which the guard closes.
//   - idle: how long one read may wait, such as [StreamIdle].
//
// Returns:
//   - *StallGuard: the reader.
func NewStallGuard(body io.ReadCloser, idle time.Duration) *StallGuard {
	return &StallGuard{body: body, idle: idle, stalled: atomic.Bool{}}
}

// Close closes the body.
//
// Returns:
//   - error: the close failure.
func (g *StallGuard) Close() error {
	return g.body.Close() //nolint:wrapcheck // The body's close failure passes through as it is.
}

// Read reads the body, closing it when the read waits longer than the idle limit.
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: a failure saying the stream stopped sending for a read that waited too long, or the
//     body's read failure, with a bare [io.EOF] at its end.
func (g *StallGuard) Read(dst []byte) (int, error) {
	if g.stalled.Load() {
		return 0, errStalled
	}

	timer := time.AfterFunc(g.idle, func() {
		g.stalled.Store(true)

		_ = g.body.Close()
	})

	read, err := g.body.Read(dst)
	if !timer.Stop() && g.stalled.Load() {
		return read, errStalled
	}

	return read, err //nolint:wrapcheck // The body's io.EOF stays bare.
}
