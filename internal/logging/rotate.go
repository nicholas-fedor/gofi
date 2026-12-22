// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"fmt"
	"os"
	"sync"
)

// rotatingFile is the log file. It moves the file aside once it grows past 5 MiB and starts
// anew. The log of a gofi that runs for weeks is then no larger than that of one that starts
// every day.
type rotatingFile struct {
	// file is the log file being written.
	file *os.File
	// path is the log file's path.
	path string
	// size is how many bytes the file holds.
	size int64
	// mu guards the file and its size, since every goroutine logs.
	mu sync.Mutex
}

// openRotating opens the log file at path for appending, rotating it first when it is over 5 MiB.
//
// Parameters:
//   - path: the log file.
//
// Returns:
//   - *rotatingFile: the file.
//   - error: the rotate or open failure.
func openRotating(path string) (*rotatingFile, error) {
	err := rotate(path)
	if err != nil {
		return nil, err
	}

	file, size, err := openLog(path)
	if err != nil {
		return nil, err
	}

	return &rotatingFile{file: file, path: path, size: size, mu: sync.Mutex{}}, nil
}

// Close closes the file.
//
// Returns:
//   - error: the close failure.
func (r *rotatingFile) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.file == nil {
		return nil
	}

	err := r.file.Close()
	if err != nil {
		return fmt.Errorf("close log: %w", err)
	}

	return nil
}

// Write writes one log line and then rotates the file when it has grown past 5 MiB. A failed
// rotation is tried again after the next line.
//
// Parameters:
//   - line: the line.
//
// Returns:
//   - int: how many bytes were written.
//   - error: the failure to open the log again after a rotation, or the write failure.
func (r *rotatingFile) Write(line []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.file == nil {
		err := r.open()
		if err != nil {
			return 0, err
		}
	}

	written, err := r.file.Write(line)

	r.size += int64(written)

	if err != nil {
		return written, fmt.Errorf("write log: %w", err)
	}

	if r.size > maxSize {
		r.rotateOpen()
	}

	return written, nil
}

// open opens the file at the log's path for appending.
//
// Returns:
//   - error: the open failure.
func (r *rotatingFile) open() error {
	file, size, err := openLog(r.path)
	if err != nil {
		return err
	}

	r.file, r.size = file, size

	return nil
}

// rotateOpen moves the full file aside and opens a new one in its place. It closes the file first,
// because Windows does not move an open one. A file that cannot be moved is opened again, and one
// that cannot be opened is left for the next line to open.
func (r *rotatingFile) rotateOpen() {
	_ = r.file.Close()
	r.file = nil

	_ = rotate(r.path) //nolint:errcheck // The next line tries again.
	_ = r.open()       //nolint:errcheck // The next line tries again.
}

// openLog opens the log file at path for appending, creating it private to the user.
//
// Parameters:
//   - path: the log file.
//
// Returns:
//   - *[os.File]: the file.
//   - int64: how many bytes it holds already.
//   - error: the open failure.
func openLog(path string) (*os.File, int64, error) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, fileMode)
	if err != nil {
		return nil, 0, fmt.Errorf("open log: %w", err)
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()

		return nil, 0, fmt.Errorf("open log: %w", err)
	}

	return file, info.Size(), nil
}
