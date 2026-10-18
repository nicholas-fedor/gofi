// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// themesReadMsg delivers the themes the themes directory keeps, read again for a pick whose
// theme the TUI did not know.
type themesReadMsg struct {
	// err is why some themes did not load, or nil.
	err error
	// pick is the pick the themes were read for.
	pick theme.Pick
	// themes are the themes read.
	themes []*theme.Theme
}

// knowThemes adds the themes the TUI does not have yet, by ID, to the themes it paints with and
// to the Settings view's list while it shows.
//
// Parameters:
//   - read: the themes the themes directory keeps.
func (m *Model) knowThemes(read []*theme.Theme) {
	var added []*theme.Theme

	for _, th := range read {
		known := slices.ContainsFunc(m.opts.Themes, func(have *theme.Theme) bool { return have.ID == th.ID })
		if !known {
			added = append(added, th)
		}
	}

	if len(added) == 0 {
		return
	}

	m.opts.Themes = append(slices.Clone(m.opts.Themes), added...)

	if m.view.settings != nil {
		m.view.settings.Offer(added)
		m.view.settings.Resize(panelHeight(m.height))
	}
}

// knowsTheme reports whether a ui.theme value names a theme or a family the TUI has.
//
// Parameters:
//   - name: the ui.theme value.
//
// Returns:
//   - bool: whether the value resolves to a theme.
func (m *Model) knowsTheme(name string) bool {
	_, err := theme.Resolve(m.opts.Themes, name, theme.Dark)

	return err == nil
}

// landThemes takes in the themes the themes directory keeps, read again for a pick: the TUI
// paints with the new ones and the Settings view lists them, and the pick is taken in unless the
// settings changed again meanwhile. A pick whose theme is still unknown paints with the gofi
// theme, as at start. A theme that did not load is logged.
//
// Parameters:
//   - msg: the themes.
func (m *Model) landThemes(msg *themesReadMsg) {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Msg("some imported themes did not load")
	}

	m.knowThemes(msg.themes)

	if msg.pick == m.held {
		m.takePick(msg.pick)
	}
}

// readThemes reads the themes directory again, outside the update loop, for a pick whose theme
// the TUI does not know.
//
// Parameters:
//   - pick: the pick the settings hold.
//
// Returns:
//   - tea.Cmd: the read, which delivers a themesReadMsg.
func (m *Model) readThemes(pick theme.Pick) tea.Cmd {
	files := m.opts.ThemeFiles

	return m.run(func(ctx context.Context) tea.Msg {
		read, err := files.LoadThemes(ctx)

		return themesReadMsg{err: err, themes: read, pick: pick}
	})
}

// loadThemes returns the themes to choose from: the built-in set and the ones the user
// imported. An imported theme that does not load is left out, and logged.
//
// Parameters:
//   - dir: the themes directory, which holds the imported themes.
//   - log: the logger for the themes that did not load.
//
// Returns:
//   - []*theme.Theme: the themes, the built-in ones first.
//   - error: the failure to load the built-in themes.
func loadThemes(dir string, log *zerolog.Logger) ([]*theme.Theme, error) {
	themes, err := theme.Builtin()
	if err != nil {
		return nil, fmt.Errorf("load themes: %w", err)
	}

	kept, err := theme.LoadDir(dir, themes)
	if err != nil {
		log.Warn().Err(err).Msg("some imported themes did not load")
	}

	return append(themes, kept...), nil
}
