// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"fmt"
)

const (
	// qCloses is the ui.q value that makes q close the TUI and keep gofi serve playing.
	qCloses = "close"
	// quitsServe is the ui.q value that makes q quit gofi serve.
	quitsServe = "quit"
)

// QuitsServe reads whether ui.q makes q quit gofi serve.
//
// Parameters:
//   - ctx: bounds the read.
//   - cfg: the settings.
//
// Returns:
//   - bool: whether q quits gofi serve.
//   - error: the read failure.
func QuitsServe(ctx context.Context, cfg Reader) (bool, error) {
	action, err := Get(ctx, cfg, QAction)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", QAction.Name(), err)
	}

	return action == quitsServe, nil
}

// LocalSearch reads whether a search of every source asks the music folders.
//
// Parameters:
//   - ctx: bounds the read.
//   - cfg: the settings.
//
// Returns:
//   - bool: the search.local value.
//   - error: the read failure.
func LocalSearch(ctx context.Context, cfg Reader) (bool, error) {
	on, err := Get(ctx, cfg, SearchLocal)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", SearchLocal.Name(), err)
	}

	return on, nil
}
