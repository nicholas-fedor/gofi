// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source/local"
)

// readResult is what a read of one queued file gave.
type readResult struct {
	// err is the read failure, or nil.
	err error
	// track is what was read.
	track local.Track
}

// stall records the first file of a tree whose read stalled, and stops the tree's walk and
// reads.
type stall struct {
	// err is the stalled read's failure, or nil.
	err error
	// stop ends the context of the tree's walk and reads.
	stop context.CancelFunc
	// mu guards err.
	mu sync.Mutex
}

// defaultFileDeadline is how long a scan waits for one file, far past what reading a file's tags
// and header takes, even over a slow network share.
const defaultFileDeadline = time.Minute

// errStalled is wrapped by the failure of a file whose read did not finish within its deadline,
// as a file on a network share that stopped answering does.
var errStalled = errors.New("reading the file stalled")

// readWithin reads one queued file as read does, giving up once the scanner's file deadline
// passes. A read that blocks in the kernel cannot be ended, as on a hard-mounted share that
// stopped answering. Each read runs on a goroutine of its own, where a blocked one finishes later
// and its result is dropped. The scan then stops the tree, so at most one such read for each worker
// waits on a stuck share.
//
// Parameters:
//   - ctx: bounds the read, and gives up the wait when it is done.
//   - dir: the folder being scanned.
//   - queued: the file.
//
// Returns:
//   - Track: what was read.
//   - error: an error for a read that did not finish within its deadline, a minute by default,
//     ctx's error, or the read failure.
func (s *Scanner) readWithin(ctx context.Context, dir *os.Root, queued job) (local.Track, error) {
	// One slot lets a read that finishes after the wait was given up end without a reader.
	done := make(chan readResult, 1)

	go func() {
		track, err := s.reader(ctx, dir, queued)
		done <- readResult{err: err, track: track}
	}()

	timer := time.NewTimer(s.fileDeadline)
	defer timer.Stop()

	select {
	case got := <-done:
		return got.track, got.err
	case <-timer.C:
		return local.Track{}, readError(queued.path, fmt.Errorf("%w after %s", errStalled, s.fileDeadline))
	case <-ctx.Done():
		return local.Track{}, readError(queued.path, ctx.Err())
	}
}

// newStall returns a stall that stops the walk and reads of a tree, and their context.
//
// Parameters:
//   - ctx: the scan's context.
//
// Returns:
//   - *stall: the stall.
//   - [context.Context]: the context of the tree's walk and reads, which the stall ends.
func newStall(ctx context.Context) (*stall, context.Context) {
	readCtx, stop := context.WithCancel(ctx)

	return &stall{err: nil, stop: stop, mu: sync.Mutex{}}, readCtx
}

// failed returns the stalled read's failure.
//
// Returns:
//   - error: the failure, or nil when no read stalled.
func (s *stall) failed() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.err
}

// record keeps a stalled read's failure, unless one is kept already, and stops the tree.
//
// Parameters:
//   - err: the failure.
func (s *stall) record(err error) {
	s.mu.Lock()

	if s.err == nil {
		s.err = err
	}

	s.mu.Unlock()

	s.stop()
}
