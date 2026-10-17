// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner/mocks"
)

// TestPrintFailures covers each command failing when the settings fail, and the table failing
// when its output cannot be written.
func TestPrintFailures(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	cfg := mocks.NewMockSettingsWriter(t)
	cfg.EXPECT().List(mock.Anything).Return(nil, errRefused)

	var out bytes.Buffer

	require.ErrorIs(t, listSettings(ctx, &out, cfg), errRefused)
	require.ErrorIs(t, resetSettings(ctx, &out, cfg, ""), errRefused)
	require.ErrorIs(t, exportSettings(ctx, &out, cfg, ""), errRefused)

	path := filepath.Join(t.TempDir(), "settings.toml")
	require.NoError(t, os.WriteFile(path, []byte("[ui]\ntheme = \"nord\"\n"), 0o600))
	require.ErrorIs(t, importSettings(ctx, &out, cfg, path), errRefused)

	failing := mocks.NewMockSettingsWriter(t)
	failing.EXPECT().List(mock.Anything).Return([]settings.Value{}, nil).Once()
	failing.EXPECT().Reset(mock.Anything, "ui.theme").Return(errRefused).Once()
	failing.EXPECT().SetAll(mock.Anything, map[string][]string{"ui.theme": {"nord"}}).Return(nil, errRefused).Once()
	failing.EXPECT().List(mock.Anything).Return([]settings.Value{}, nil).Once()

	require.ErrorIs(t, resetSettings(ctx, &out, failing, "ui.theme"), errRefused)
	require.ErrorIs(t, importSettings(ctx, &out, failing, path), errRefused)

	require.ErrorIs(t, listSettings(ctx, brokenWriter{}, newSettings(t)), errBroken)
}
