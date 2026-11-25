// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/specs"
)

// newDialogs returns the host of the model's dialogs, which run their work under the model's
// context and clock, push their toasts onto the model's and open over the specs of the moment.
//
// Returns:
//   - *dialog.Host: the host.
func (m *Model) newDialogs() *dialog.Host {
	return dialog.NewHost(&dialog.HostDeps{
		Runtime: &dialog.Runtime{Ctx: m.ctx, Run: m.run, Now: func() time.Time { return m.view.now() }},
		Toasts:  &m.view.toasts, Specs: m.dialogSpecs, Repaint: m.repaint,
		CloseSettings: func() { m.view.panel.Cover().CloseSettings() },
	})
}

// dialogSpecs returns the spec of every dialog over the model's options as they are now, so a
// dialog opens over the themes, the window and the pick of the moment it is asked for.
//
// Returns:
//   - []dialog.Spec: the specs.
func (m *Model) dialogSpecs() []dialog.Spec {
	return specs.List(&specs.Deps{
		Playlists: m.opts.Playlists, Stations: m.opts.Radio.Stations, Secrets: m.opts.Secrets,
		Refused:  func() bool { return m.view.dialogs.Refuse(m.width, m.height) },
		Scrobble: m.opts.Hooks.Scrobble, Accounts: m.opts.SignIn, Logins: m.view.panel.SourcesView().YouTubeLogin,
		Tools: &m.opts.YouTube,
		Listed: func(key string) bool {
			_, ok := m.follower.ByKey(key)

			return ok
		},
		Themes:     func() []*theme.Theme { return m.opts.Themes },
		ThemeFiles: m.opts.ThemeFiles, ReadTheme: m.opts.ReadTheme, Repaint: m.repaint,
		Setup: m.opts.Setup, Settings: m.opts.Settings, Apply: m.applyTheme, KeepTheme: m.keepPick,
		Kept: func() theme.Pick { return m.held }, Folder: m.opts.Folder, Detected: m.detected,
	})
}
