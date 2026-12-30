// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// watchedFile is a file that keeps the first failure of its reads and seeks, after which it is not touched
// again. That tells a file that cannot be read from one with damaged tags. The end of its context
// counts as a failure too.
type watchedFile struct {
	io.ReadSeeker

	// ctx ends the reads.
	ctx context.Context //nolint:containedctx // Read and Seek take no context.
	// err is the first failure of the file other than its end, or nil.
	err error
}

// Read reads from the file and keeps a failure.
//
// Parameters:
//   - buf: the buffer to fill.
//
// Returns:
//   - int: how many bytes were read.
//   - error: [io.EOF] at the file's end, or the failure.
func (f *watchedFile) Read(buf []byte) (int, error) {
	err := f.check()
	if err != nil {
		return 0, err
	}

	count, err := f.ReadSeeker.Read(buf)
	if err != nil && !errors.Is(err, io.EOF) {
		f.err = err
	}

	return count, err //nolint:wrapcheck // io.EOF must stay bare.
}

// Seek moves in the file and keeps a failure.
//
// Parameters:
//   - offset: how far to move.
//   - whence: where to move from, such as [io.SeekStart].
//
// Returns:
//   - int64: the new offset.
//   - error: the failure. The offset stays the same then.
func (f *watchedFile) Seek(offset int64, whence int) (int64, error) {
	err := f.check()
	if err != nil {
		return 0, err
	}

	at, err := f.ReadSeeker.Seek(offset, whence)
	if err != nil {
		f.err = err
	}

	return at, err //nolint:wrapcheck // The tag readers name the failure.
}

// check returns the failure that stops the next read or seek. The end of the context becomes the file's
// failure.
//
// Returns:
//   - error: the first failure, or nil.
func (f *watchedFile) check() error {
	if f.err == nil {
		f.err = f.ctx.Err()
	}

	return f.err
}

// failure returns the failure of the file.
//
// Returns:
//   - error: the first failure.
func (f *watchedFile) failure() error {
	return fmt.Errorf("read tags: %w", f.err)
}

// readAt reads a part of the file.
//
// Parameters:
//   - offset: where the part starts.
//   - buf: the buffer to fill.
//
// Returns:
//   - []byte: the part, which is shorter than the buffer when the file ends or fails first.
func (f *watchedFile) readAt(offset int64, buf []byte) []byte {
	_, err := f.Seek(offset, io.SeekStart)
	if err != nil {
		return nil
	}

	read, _ := io.ReadFull(f, buf) //nolint:errcheck // The file keeps the failure.

	return buf[:read]
}

// rewind goes back to the file's start.
func (f *watchedFile) rewind() {
	_, _ = f.Seek(0, io.SeekStart) //nolint:errcheck // The file keeps the failure.
}

// size returns the file's size. It leaves the file at its end.
//
// Returns:
//   - int64: the size, or 0 when the file fails.
func (f *watchedFile) size() int64 {
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return 0
	}

	return size
}
