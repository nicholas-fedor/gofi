// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"fmt"
)

// Interface holds the TUI settings the TUI starts with.
type Interface struct {
	// Theme is the theme family, or a single theme.
	Theme string
	// Appearance is the dark or light variant, or auto.
	Appearance string
	// CoverArt is how covers draw.
	CoverArt string
	// Mouse reports whether gofi takes the mouse.
	Mouse bool
}

// Interface reads the TUI settings the TUI starts with.
//
// Parameters:
//   - ctx: bounds the reads.
//
// Returns:
//   - Interface: the settings.
//   - error: the first read that failed.
func (s *Settings) Interface(ctx context.Context) (Interface, error) {
	none := Interface{Theme: "", Appearance: "", CoverArt: "", Mouse: false}

	name, err := s.Get(ctx, ThemeKey)
	if err != nil {
		return none, fmt.Errorf("read theme: %w", err)
	}

	appearance, err := s.Get(ctx, AppearanceKey)
	if err != nil {
		return none, fmt.Errorf("read appearance: %w", err)
	}

	mouse, err := s.Bool(ctx, MouseKey)
	if err != nil {
		return none, fmt.Errorf("read mouse: %w", err)
	}

	coverArt, err := s.Get(ctx, CoverArtKey)
	if err != nil {
		return none, fmt.Errorf("read cover art: %w", err)
	}

	return Interface{Theme: name.Text, Appearance: appearance.Text, CoverArt: coverArt.Text, Mouse: mouse}, nil
}

// FirstRunDue reports whether the settings ask for the first run: ui.first_run is on and gofi
// has no music folders. The first run also needs gofi to have no servers, which the caller
// checks.
//
// Parameters:
//   - ctx: bounds the reads.
//
// Returns:
//   - bool: whether the settings ask for the first run.
//   - error: the read failure.
func (s *Settings) FirstRunDue(ctx context.Context) (bool, error) {
	on, err := s.Bool(ctx, FirstRunKey)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", FirstRunKey, err)
	}

	folders, err := s.Paths(ctx, LibraryPathsKey)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", LibraryPathsKey, err)
	}

	return on && len(folders) == 0, nil
}
