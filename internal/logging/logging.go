// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package logging writes gofi's log to a file, never to the terminal, which the TUI owns.
package logging

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/rs/zerolog"
)

const (
	// maxSize is the log size at which the next start rotates it.
	maxSize = 5 << 20
	// fileMode keeps the log private, since it can name files and servers.
	fileMode = 0o600
)

// Open opens the log file at path for appending, after moving it to path.1 when it is larger
// than 5 MB. The returned closer closes the file.
//
// Params:
//   - path: the log file.
//   - level: the lowest level written, such as "info" or "debug".
//
// Returns:
//   - The logger and the closer, or an error.
func Open(path, level string) (zerolog.Logger, io.Closer, error) {
	parsed, err := zerolog.ParseLevel(level)
	if err != nil {
		return zerolog.Nop(), nil, fmt.Errorf("open log: %w", err)
	}

	err = rotate(path)
	if err != nil {
		return zerolog.Nop(), nil, err
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, fileMode)
	if err != nil {
		return zerolog.Nop(), nil, fmt.Errorf("open log: %w", err)
	}

	logger := zerolog.New(file).Level(parsed).With().Timestamp().Logger()

	return logger, file, nil
}

// rotate moves an oversized log aside, replacing the previous rotation.
func rotate(path string) error {
	info, err := os.Stat(path)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("rotate log: %w", err)
	case info.Size() <= maxSize:
		return nil
	}

	err = os.Rename(path, path+".1")
	if err != nil {
		return fmt.Errorf("rotate log: %w", err)
	}

	return nil
}
