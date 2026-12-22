// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/rs/zerolog"
)

const (
	// maxSize is the log size past which the log is moved aside and started anew.
	maxSize = 5 << 20
	// fileMode keeps the log private, since it can name files and servers.
	fileMode = 0o600
)

// open opens the log file at path for appending, as [Start] describes.
//
// The returned closer closes the file.
//
// Parameters:
//   - path: the log file.
//   - level: the lowest level written, such as "info" or "debug".
//   - recent: keeps the recent entries beside the file, or is nil.
//
// Returns:
//   - zerolog.Logger: the logger.
//   - [io.Closer]: closes the file.
//   - error: the failure to read the level, or to open or move the file.
func open(path, level string, recent *Recent) (zerolog.Logger, io.Closer, error) {
	parsed, err := zerolog.ParseLevel(level)
	if err != nil {
		return zerolog.Nop(), nil, fmt.Errorf("open log: %w", err)
	}

	file, err := openRotating(path)
	if err != nil {
		return zerolog.Nop(), nil, err
	}

	var out io.Writer = file

	if recent != nil {
		out = zerolog.MultiLevelWriter(file, recent)
	}

	logger := zerolog.New(out).Level(parsed).With().Timestamp().Logger()

	return logger, file, nil
}

// rotate moves a log over 5 MiB aside, replacing the previous rotation.
//
// Parameters:
//   - path: the log file, which may not exist.
//
// Returns:
//   - error: the failure to look at the log or to move it.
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

// Start opens the log file at path for appending.
//
// The log moves to path.1, in place of the one before it, and starts anew whenever it grows past 5
// MiB, at the start or while gofi runs.
//
// Start also sends what the standard library's log package prints to the log, a line at a time.
// This way libraries that print with the standard logger never draw over the TUI. A [Recent] keeps
// the last entries from info up as well, for the TUI to show.
//
// Parameters:
//   - ctx: ends the capture when it is canceled.
//   - path: the log file, such as [dirs.Dirs.Log] names it.
//   - level: the lowest level written, such as "info" or "debug".
//   - recent: keeps the recent entries, or is nil.
//
// Returns:
//   - zerolog.Logger: the logger.
//   - func() error: puts the standard logger back and closes the file.
//   - error: the failure to open the log.
func Start(ctx context.Context, path, level string, recent *Recent) (zerolog.Logger, func() error, error) {
	logger, file, err := open(path, level, recent)
	if err != nil {
		return zerolog.Nop(), nil, err
	}

	stopStd := captureStd(ctx, &logger)

	stop := func() error {
		stopStd()

		closeErr := file.Close()
		if closeErr != nil {
			return fmt.Errorf("close log: %w", closeErr)
		}

		return nil
	}

	return logger, stop, nil
}
