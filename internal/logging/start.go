// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"context"
	"fmt"

	"github.com/rs/zerolog"
)

// Start opens the log file at path, as [Open] does. It sends what the standard library's log
// package prints to it, as [CaptureStd] does. This way libraries that print with the standard
// logger never draw over the TUI.
//
// Parameters:
//   - ctx: ends the capture when it is canceled, as stop does.
//   - path: the log file, such as [dirs.Dirs.Log] names it.
//   - level: the lowest level written, such as "info" or "debug".
//
// Returns:
//   - zerolog.Logger: the logger.
//   - func() error: puts the standard logger back and closes the file.
//   - error: the failure to open the log.
func Start(ctx context.Context, path, level string) (zerolog.Logger, func() error, error) {
	logger, file, err := Open(path, level)
	if err != nil {
		return zerolog.Nop(), nil, err
	}

	stopStd := CaptureStd(ctx, &logger)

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
