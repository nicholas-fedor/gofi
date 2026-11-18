// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// fullTestModel builds a model at the 120x36 board's size in the dark appearance, showing the
// Queue board's queue. A mock controller with no expectations drives it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func fullTestModel(t *testing.T) (*Model, *mocks.MockControls) {
	t.Helper()

	m, ctrl := newTestModel(t, "dark")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m.Update(live.StateMsg(designtest.QueueState()))

	return m, ctrl
}

// sourcesModel builds a 120x36 model over the local files and one server, whose Sources view
// changes them through a fake admin. A mock controller with no expectations drives it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Model: the model.
//   - *accountstest.SourceAdmin: the admin, for checking its calls.
func sourcesModel(t *testing.T) (*Model, *accountstest.SourceAdmin) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	admin := accountstest.NewSourceAdmin()
	admin.Setting, admin.Music = secrets.BackendKeyring, []string{"/music"}
	tested := &accountstest.TestedServer{Err: nil, Tests: 0}
	lineup := []source.Connection{
		{
			Browser: listingBrowser(source.LocalKey, 2, 2), Searcher: nil, Err: nil, Key: source.LocalKey, Name: localName,
			Kind: source.LocalKey, Status: source.StatusConnected, InSearch: true,
		},
		{
			Browser: listingBrowser(designtest.ServerKey, 3, 3), Searcher: tested, Test: tested.Test, Err: nil,
			Key:  designtest.ServerKey,
			Name: boardServerName, Kind: accounts.KindSubsonic, Label: "Subsonic", Status: source.StatusUnchecked, InSearch: true,
		},
	}

	m := newModel(t.Context(), mocks.NewMockControls(t), &modelOptions{
		Listed: lineup, Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(), Admin: admin,
	})
	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))

	return m, admin
}
