// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package owner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner/mocks"
)

// TestRemoteSendsCanonicalValues covers a change checked here before it is sent: the paths of a
// path list made absolute against this command's working directory and without repeats, a
// number in its canonical text, and an unknown key or invalid value failing as it does without an
// instance, before any call.
func TestRemoteSendsCanonicalValues(t *testing.T) {
	t.Parallel()

	cwd, err := os.Getwd()
	require.NoError(t, err)

	ctx := t.Context()
	instance := mocks.NewMockSettingsInstance(t)
	cfg := newRemoteSettings(instance, settings.Builtin())
	absolute := []string{filepath.Join(cwd, "rel", "dir"), "/music/a"}

	instance.EXPECT().SetSetting(mock.Anything, "library.paths", absolute).
		Return(ipc.Setting{Key: "library.paths", Value: `["` + absolute[0] + `","/music/a"]`, Default: false}, nil).
		Once()
	instance.EXPECT().SetSetting(mock.Anything, "audio.replaygain_preamp", []string{"3.5"}).
		Return(ipc.Setting{Key: "audio.replaygain_preamp", Value: "3.5", Default: false}, nil).Once()

	value, err := cfg.Set(ctx, "library.paths", []string{"rel/dir", "/music/a", "rel/dir"})
	require.NoError(t, err)
	assert.Equal(t, absolute[0]+"\n/music/a", value.Display())
	assert.Equal(t, "library.paths", value.Def.Key)

	value, err = cfg.Set(ctx, "audio.replaygain_preamp", []string{"+3.50"})
	require.NoError(t, err)
	assert.Equal(t, "3.5", value.Text)

	_, err = cfg.Set(ctx, "audio.replaygain", []string{"loud"})
	require.ErrorIs(t, err, settings.ErrInvalidValue)

	_, err = cfg.Set(ctx, "no.such", []string{"1"})
	require.ErrorIs(t, err, settings.ErrUnknownKey)

	instance.EXPECT().ImportSettings(mock.Anything, map[string][]string{
		"library.paths": absolute, "audio.sample_rate": {"48000"},
	}).Return([]string{"audio.sample_rate", "library.paths"}, nil).Once()

	keys, err := cfg.SetAll(ctx, map[string][]string{
		"library.paths": {"rel/dir", "/music/a"}, "audio.sample_rate": {" 48000 "},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"audio.sample_rate", "library.paths"}, keys)

	_, err = cfg.SetAll(ctx, map[string][]string{"ui.theme": {"nord"}, "no.such": {"1"}})
	require.ErrorIs(t, err, settings.ErrUnknownKey)

	_, err = cfg.SetAll(ctx, map[string][]string{"audio.sample_rate": {"22050"}})
	require.ErrorIs(t, err, settings.ErrInvalidValue)
}

// TestRemoteReads covers reading the instance's settings with this gofi's definitions, so the
// restart note and path lists show as they do without an instance, a setting this gofi does not
// define left out of the list, and an unknown key failing before any call.
func TestRemoteReads(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	instance := mocks.NewMockSettingsInstance(t)
	cfg := newRemoteSettings(instance, settings.Builtin())

	instance.EXPECT().Settings(mock.Anything).Return([]ipc.Setting{
		{Key: "audio.sample_rate", Value: "48000", Default: false},
		{Key: "future.setting", Value: "on", Default: false},
		{Key: "ui.theme", Value: "gofi", Default: true},
	}, nil).Once()
	instance.EXPECT().Setting(mock.Anything, "library.paths").
		Return(ipc.Setting{Key: "library.paths", Value: `["/a","/b"]`, Default: false}, nil).Once()

	values, err := cfg.List(ctx)
	require.NoError(t, err)
	require.Len(t, values, 2)
	assert.Equal(t, "audio.sample_rate", values[0].Def.Key)
	assert.True(t, values[0].Def.Restart, "the definition is this gofi's own")
	assert.Equal(t, settings.Value{Text: "gofi", Def: values[1].Def, Default: true}, values[1])

	value, err := cfg.Get(ctx, "library.paths")
	require.NoError(t, err)
	assert.Equal(t, "/a\n/b", value.Display())

	_, err = cfg.Get(ctx, "no.such")
	require.ErrorIs(t, err, settings.ErrUnknownKey)

	instance.EXPECT().ResetSetting(mock.Anything, "").Return(nil).Once()
	instance.EXPECT().ResetSetting(mock.Anything, "ui.theme").Return(nil).Once()

	require.NoError(t, cfg.Reset(ctx, ""))
	require.NoError(t, cfg.Reset(ctx, "ui.theme"))
	require.ErrorIs(t, cfg.Reset(ctx, "no.such"), settings.ErrUnknownKey)
}

// TestRemoteFailures covers each call to the instance failing, with an error that says the
// running gofi refused it.
func TestRemoteFailures(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	instance := mocks.NewMockSettingsInstance(t)
	cfg := newRemoteSettings(instance, settings.Builtin())
	refused := &ipc.Error{Message: "set setting: disk full", Code: ipc.CodeFailed}

	instance.EXPECT().Settings(mock.Anything).Return(nil, refused).Once()
	instance.EXPECT().Setting(mock.Anything, "ui.theme").Return(ipc.Setting{}, refused).Once()
	instance.EXPECT().SetSetting(mock.Anything, "ui.theme", []string{"nord"}).Return(ipc.Setting{}, refused).Once()
	instance.EXPECT().ResetSetting(mock.Anything, "ui.theme").Return(refused).Once()
	instance.EXPECT().ImportSettings(mock.Anything, map[string][]string{"ui.theme": {"nord"}}).
		Return(nil, refused).Once()

	_, err := cfg.List(ctx)
	require.ErrorIs(t, err, refused)
	require.EqualError(t, err, "running gofi: set setting: disk full")

	_, err = cfg.Get(ctx, "ui.theme")
	require.ErrorIs(t, err, refused)

	_, err = cfg.Set(ctx, "ui.theme", []string{"nord"})
	require.ErrorIs(t, err, refused)

	require.ErrorIs(t, cfg.Reset(ctx, "ui.theme"), refused)

	_, err = cfg.SetAll(ctx, map[string][]string{"ui.theme": {"nord"}})
	require.ErrorIs(t, err, refused)
}
