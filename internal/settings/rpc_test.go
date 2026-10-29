// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// builtinSettings returns gofi's own settings over a store in a temporary directory. It also
// returns the store, which is closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Settings: the settings.
//   - *store.Store: the store.
func builtinSettings(t *testing.T) (*Settings, *store.Store) {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	return New(st, Builtin()), st
}

// serveSettings serves the config methods of s on a socket until the test ends, and returns a
// client of it.
//
// Parameters:
//   - t: the test.
//   - s: the settings the server reads and changes.
//
// Returns:
//   - *ipc.Client: the client.
func serveSettings(t *testing.T, s *Settings) *ipc.Client {
	t.Helper()

	path := filepath.Join(t.TempDir(), "s")
	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{Attacher: nil, Quit: nil, Log: &log})
	Serve(srv, s)

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	client, err := ipc.Dial(t.Context(), path)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = client.Close()
		cancel()
		wg.Wait()
	})

	return client
}

// heard reports whether a change is waiting on ch, without waiting for one.
//
// Parameters:
//   - ch: the channel from [Settings.Changes].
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

// TestRPCSettings covers the config methods crossing the socket:
//   - every setting listed in registry order with its default.
//   - a change written through the server's own settings so that their watchers hear of it.
//   - reading the change back.
//   - an import of several settings in one write.
//   - resetting one setting and then every setting.
func TestRPCSettings(t *testing.T) {
	t.Parallel()

	cfg, _ := builtinSettings(t)
	client := serveSettings(t, cfg)
	ctx := t.Context()
	changes := cfg.Changes(ctx)

	listed, err := ipc.Call(ctx, client, listMethod, ipc.None{})
	require.NoError(t, err)
	require.Len(t, listed, len(Builtin().Defs()))
	assert.Equal(t, wireSetting{Key: "audio.sample_rate", Value: "auto", Default: true}, listed[0])

	value, err := ipc.Call(ctx, client, setMethod, setParams{Key: "audio.replaygain", Args: []string{"track"}})
	require.NoError(t, err)
	assert.Equal(t, wireSetting{Key: "audio.replaygain", Value: "track", Default: false}, value)
	assert.True(t, heard(changes), "the server's own watchers hear of the change")

	stored, err := cfg.Get(ctx, "audio.replaygain")
	require.NoError(t, err)
	assert.Equal(t, "track", stored.Text)

	value, err = ipc.Call(ctx, client, getMethod, keyParams{Key: "audio.replaygain"})
	require.NoError(t, err)
	assert.Equal(t, wireSetting{Key: "audio.replaygain", Value: "track", Default: false}, value)

	keys, err := ipc.Call(ctx, client, importMethod, importParams{Values: map[string][]string{
		"ui.theme": {"nord"}, "local.paths": {"/music/a", "/music/b"},
	}})
	require.NoError(t, err)
	assert.Equal(t, []string{"local.paths", "ui.theme"}, keys.Keys)
	assert.True(t, heard(changes))

	paths, err := Get(ctx, cfg, LocalPaths)
	require.NoError(t, err)
	assert.Equal(t, []string{"/music/a", "/music/b"}, paths)

	_, err = ipc.Call(ctx, client, resetMethod, keyParams{Key: "ui.theme"})
	require.NoError(t, err)

	value, err = ipc.Call(ctx, client, getMethod, keyParams{Key: "ui.theme"})
	require.NoError(t, err)
	assert.Equal(t, wireSetting{Key: "ui.theme", Value: "gofi", Default: true}, value)

	_, err = ipc.Call(ctx, client, resetMethod, keyParams{Key: ""})
	require.NoError(t, err)

	listed, err = ipc.Call(ctx, client, listMethod, ipc.None{})
	require.NoError(t, err)

	for _, each := range listed {
		assert.True(t, each.Default, "%s is back to its default", each.Key)
	}
}

// TestRPCSettingErrors covers an unknown key and an invalid value coming back as the caller's
// mistake with the settings' own message. Neither changes anything. It also covers a failure inside
// the instance coming back as a failed call that says what failed.
func TestRPCSettingErrors(t *testing.T) {
	t.Parallel()

	cfg, st := builtinSettings(t)
	client := serveSettings(t, cfg)
	ctx := t.Context()

	// tests lists each failing call, with the message the server answers it with.
	tests := []struct {
		// call makes the call.
		call func() error
		// name names the case.
		name string
		// want is the message the server answers with.
		want string
	}{
		{
			name: "get unknown key", want: `unknown setting: "no.such"`,
			call: func() error {
				_, err := ipc.Call(ctx, client, getMethod, keyParams{Key: "no.such"})

				return err
			},
		},
		{
			name: "set invalid value", want: "invalid value: audio.replaygain must be one of off, track, album, auto",
			call: func() error {
				_, err := ipc.Call(ctx, client, setMethod, setParams{Key: "audio.replaygain", Args: []string{"loud"}})

				return err
			},
		},
		{
			name: "reset unknown key", want: `unknown setting: "no.such"`,
			call: func() error {
				_, err := ipc.Call(ctx, client, resetMethod, keyParams{Key: "no.such"})

				return err
			},
		},
		{
			name: "import unknown key", want: `unknown setting: "no.such"`,
			call: func() error {
				_, err := ipc.Call(ctx, client, importMethod, importParams{
					Values: map[string][]string{"ui.theme": {"nord"}, "no.such": {"1"}},
				})

				return err
			},
		},
	}

	for _, tt := range tests {
		rpcErr, ok := errors.AsType[*ipc.Error](tt.call())
		require.True(t, ok, tt.name)
		assert.Equal(t, &ipc.Error{Message: tt.want, Code: ipc.CodeInvalidParams}, rpcErr, tt.name)
	}

	theme, err := cfg.Get(ctx, "ui.theme")
	require.NoError(t, err)
	assert.True(t, theme.Default, "a refused import writes nothing")

	require.NoError(t, st.Close())

	_, err = ipc.Call(ctx, client, setMethod, setParams{Key: "ui.theme", Args: []string{"nord"}})
	failed, ok := errors.AsType[*ipc.Error](err)
	require.True(t, ok)
	assert.Equal(t, ipc.CodeFailed, failed.Code)
	assert.True(t, strings.HasPrefix(failed.Message, "set setting: "), failed.Message)

	_, err = ipc.Call(ctx, client, listMethod, ipc.None{})
	failed, ok = errors.AsType[*ipc.Error](err)
	require.True(t, ok)
	assert.Equal(t, ipc.CodeFailed, failed.Code)
	assert.True(t, strings.HasPrefix(failed.Message, "list settings: "), failed.Message)
}
