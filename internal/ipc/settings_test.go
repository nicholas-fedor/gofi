// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// newConfigClient returns a client talking over an in-memory connection to a server whose
// settings are gofi's own, in a database that is closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Client: the greeted client.
//   - *settings.Settings: the server's settings.
func newConfigClient(t *testing.T) (*Client, *settings.Settings) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	cfg := settings.New(db, settings.Builtin())

	client, err := greet(t.Context(), serveOnPipe(t, mocks.NewMockController(t), mocks.NewMockResolver(t), cfg))
	require.NoError(t, err)

	return client, cfg
}

// heard reports whether a change is waiting on ch, without waiting for one.
//
// Parameters:
//   - ch: the channel from [settings.Settings.Changes].
//
// Returns:
//   - bool: whether a change was waiting.
func heard(ch <-chan struct{}) bool {
	select {
	case _, ok := <-ch:
		return ok
	default:
		return false
	}
}

// TestClientSettings covers the config methods crossing the socket: every setting listed in
// registry order with its default, a change written through the server's own settings so that
// their watchers hear of it, reading it back, an import of several settings in one write, and
// resetting one setting and then every setting.
func TestClientSettings(t *testing.T) {
	t.Parallel()

	client, cfg := newConfigClient(t)
	ctx := t.Context()
	changes := cfg.Changes(ctx)

	listed, err := client.Settings(ctx)
	require.NoError(t, err)
	require.Len(t, listed, len(settings.Builtin().Defs()))
	assert.Equal(t, Setting{Key: "audio.sample_rate", Value: "auto", Default: true}, listed[0])

	value, err := client.SetSetting(ctx, "audio.replaygain", []string{"track"})
	require.NoError(t, err)
	assert.Equal(t, Setting{Key: "audio.replaygain", Value: "track", Default: false}, value)
	assert.True(t, heard(changes), "the server's own watchers hear of the change")

	stored, err := cfg.Get(ctx, "audio.replaygain")
	require.NoError(t, err)
	assert.Equal(t, "track", stored.Text)

	value, err = client.Setting(ctx, "audio.replaygain")
	require.NoError(t, err)
	assert.Equal(t, Setting{Key: "audio.replaygain", Value: "track", Default: false}, value)

	keys, err := client.ImportSettings(ctx, map[string][]string{
		"ui.theme": {"nord"}, "local.paths": {"/music/a", "/music/b"},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"local.paths", "ui.theme"}, keys)
	assert.True(t, heard(changes))

	paths, err := settings.Get(ctx, cfg, settings.LocalPaths)
	require.NoError(t, err)
	assert.Equal(t, []string{"/music/a", "/music/b"}, paths)

	require.NoError(t, client.ResetSetting(ctx, "ui.theme"))

	value, err = client.Setting(ctx, "ui.theme")
	require.NoError(t, err)
	assert.Equal(t, Setting{Key: "ui.theme", Value: "gofi", Default: true}, value)

	require.NoError(t, client.ResetSetting(ctx, ""))

	listed, err = client.Settings(ctx)
	require.NoError(t, err)

	for _, each := range listed {
		assert.True(t, each.Default, "%s is back to its default", each.Key)
	}
}

// TestClientSettingErrors covers an unknown key and an invalid value coming back as invalid
// params with the settings' own message, without changing anything, and a failure inside the
// instance coming back as a failed call that says what failed.
func TestClientSettingErrors(t *testing.T) {
	t.Parallel()

	client, cfg := newConfigClient(t)
	ctx := t.Context()

	// tests lists each failing call, with the message the server answers it with.
	tests := []struct {
		call func() error
		name string
		want string
	}{
		{
			name: "get unknown key", want: `unknown setting: "no.such"`,
			call: func() error {
				_, err := client.Setting(ctx, "no.such")

				return err
			},
		},
		{
			name: "set invalid value", want: "invalid value: audio.replaygain must be one of off, track, album, auto",
			call: func() error {
				_, err := client.SetSetting(ctx, "audio.replaygain", []string{"loud"})

				return err
			},
		},
		{
			name: "reset unknown key", want: `unknown setting: "no.such"`,
			call: func() error { return client.ResetSetting(ctx, "no.such") },
		},
		{
			name: "import unknown key", want: `unknown setting: "no.such"`,
			call: func() error {
				_, err := client.ImportSettings(ctx, map[string][]string{"ui.theme": {"nord"}, "no.such": {"1"}})

				return err
			},
		},
	}

	for _, tt := range tests {
		rpcErr, ok := errors.AsType[*Error](tt.call())
		require.True(t, ok, tt.name)
		assert.Equal(t, &Error{Message: tt.want, Code: CodeInvalidParams}, rpcErr, tt.name)
	}

	theme, err := cfg.Get(ctx, "ui.theme")
	require.NoError(t, err)
	assert.True(t, theme.Default, "a refused import writes nothing")

	failing := mocks.NewMockConfigurer(t)
	failing.EXPECT().Set(mock.Anything, "ui.theme", []string{"nord"}).Return(settings.Value{}, errRefused).Once()
	failing.EXPECT().List(mock.Anything).Return(nil, errRefused).Once()

	broken, err := greet(ctx, serveOnPipe(t, mocks.NewMockController(t), mocks.NewMockResolver(t), failing))
	require.NoError(t, err)

	_, err = broken.SetSetting(ctx, "ui.theme", []string{"nord"})
	require.Equal(t, &Error{Message: "set setting: refused", Code: CodeFailed}, err)

	_, err = broken.Settings(ctx)
	require.Equal(t, &Error{Message: "list settings: refused", Code: CodeFailed}, err)
}

// TestConfigRejectsBadParams covers config calls whose params are missing or of the wrong shape
// getting an invalid params error without reaching the settings.
func TestConfigRejectsBadParams(t *testing.T) {
	t.Parallel()

	got := exchange(t, serveMocks(t),
		`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":13}}`,
		`{"jsonrpc":"2.0","id":2,"method":"config.get"}`,
		`{"jsonrpc":"2.0","id":3,"method":"config.set","params":{"key":"ui.theme","args":"nord"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"config.import","params":{"values":["ui.theme"]}}`,
		`{"jsonrpc":"2.0","id":5,"method":"config.reset","params":{"key":7}}`,
	)

	assert.Equal(t, []string{
		`{"jsonrpc":"2.0","result":{"proto":13,"hostsTerminals":false},"id":1}`,
		`{"error":{"message":"invalid params","code":-32602},"jsonrpc":"2.0","id":2}`,
		`{"error":{"message":"invalid params","code":-32602},"jsonrpc":"2.0","id":3}`,
		`{"error":{"message":"invalid params","code":-32602},"jsonrpc":"2.0","id":4}`,
		`{"error":{"message":"invalid params","code":-32602},"jsonrpc":"2.0","id":5}`,
	}, got)
}
