// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package assembly

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
)

// Start is what a TUI reads of the settings and the sources as it starts.
type Start struct {
	// UI are the "ui" settings.
	UI *settings.Interface
	// Themes are the themes to choose from.
	Themes []*theme.Theme
	// Listed are the sources the TUI lists, in display order, the local files first and then the
	// servers by name.
	Listed []source.Connection
	// Welcome shows the first run's Welcome dialog.
	Welcome bool
	// Quits is the ui.q setting, whether q quits gofi serve rather than closing the TUI.
	Quits bool
}

// ReadStart reads what the TUI starts with:
//   - the "ui" settings.
//   - the themes the user imported.
//   - what q does.
//   - the sources with the music folders' place in search.
//   - whether the first run shows.
//
// An imported theme that does not load, a ui.q, and a search.local that cannot be read are logged.
//
// Parameters:
//   - ctx: bounds the reads.
//   - opts: the options, with the settings, the themes directory, the sources, and the log.
//
// Returns:
//   - *Start: what the TUI starts with.
//   - error: the theme or settings failure.
func ReadStart(ctx context.Context, opts *Options) (*Start, error) {
	known, err := keeper.LoadAll(opts.Hooks.Dirs.Themes())
	if known == nil {
		return nil, fmt.Errorf("load themes: %w", err)
	}

	if err != nil {
		opts.Log.Warn().Err(err).Msg("some imported themes did not load")
	}

	ui, err := opts.Settings.Interface(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // settings errors already say what failed.
	}

	// A ui.q that cannot be read leaves q closing the TUI.
	quits, err := settings.QuitsServe(ctx, opts.Settings)
	if err != nil {
		opts.Log.Warn().Err(err).Msg("could not read what q does")
	}

	listed := opts.Sources.All()

	// A search.local that cannot be read leaves the music folders as listed.
	localSearch, err := settings.LocalSearch(ctx, opts.Settings)
	if err != nil {
		opts.Log.Warn().Err(err).Msg("the music folders stay in search")
	} else {
		sourcelist.ApplyLocalSearch(listed, localSearch)
	}

	// The first run shows only while gofi has no servers, so only the local files are listed then.
	welcome := false
	if len(listed) <= 1 {
		welcome, err = opts.Settings.FirstRunDue(ctx)
		if err != nil {
			return nil, err //nolint:wrapcheck // settings errors already say what failed.
		}
	}

	return &Start{UI: &ui, Themes: known, Listed: listed, Welcome: welcome, Quits: quits}, nil
}
