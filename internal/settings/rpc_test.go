// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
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
	srv := ipc.NewServer(&ipc.ServerOptions{Takeover: nil, Quit: nil, Log: &log})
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
	assert.NotEqual(t, ipc.CodeInvalidParams, failed.Code, "the failure is no refusal")
	assert.True(t, strings.HasPrefix(failed.Message, "set setting: "), failed.Message)

	_, err = ipc.Call(ctx, client, listMethod, ipc.None{})
	failed, ok = errors.AsType[*ipc.Error](err)
	require.True(t, ok)
	assert.NotEqual(t, ipc.CodeInvalidParams, failed.Code, "the failure is no refusal")
	assert.True(t, strings.HasPrefix(failed.Message, "list settings: "), failed.Message)
}

// TestRemoteSendsCanonicalValues covers a change checked here before it is sent:
//   - the paths of a path list made absolute against this command's working directory and without
//     repeats.
//   - a number in its canonical text.
//   - an unknown key or invalid value failing as it does without an instance, before any call.
func TestRemoteSendsCanonicalValues(t *testing.T) {
	t.Parallel()

	cwd, err := os.Getwd()
	require.NoError(t, err)

	ctx := t.Context()
	live, _ := builtinSettings(t)
	cfg := Remote{Client: serveSettings(t, live), Registry: Builtin()}
	absolute := []string{filepath.Join(cwd, "rel", "dir"), "/music/a"}

	value, err := cfg.Set(ctx, "local.paths", []string{"rel/dir", "/music/a", "rel/dir"})
	require.NoError(t, err)
	assert.Equal(t, absolute[0]+"\n/music/a", value.Display())
	assert.Equal(t, "local.paths", value.Def.Key)

	paths, err := Get(ctx, live, LocalPaths)
	require.NoError(t, err)
	assert.Equal(t, absolute, paths, "the instance stores the paths made absolute here")

	value, err = cfg.Set(ctx, "audio.replaygain_preamp", []string{"+3.50"})
	require.NoError(t, err)
	assert.Equal(t, "3.5", value.Text)

	_, err = cfg.Set(ctx, "audio.replaygain", []string{"loud"})
	require.ErrorIs(t, err, ErrInvalidValue)

	_, err = cfg.Set(ctx, "no.such", []string{"1"})
	require.ErrorIs(t, err, ErrUnknownKey)

	keys, err := cfg.SetAll(ctx, map[string][]string{
		"local.paths": {"rel/dir"}, "audio.sample_rate": {" 48000 "},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"audio.sample_rate", "local.paths"}, keys)

	rate, err := live.Get(ctx, "audio.sample_rate")
	require.NoError(t, err)
	assert.Equal(t, "48000", rate.Text)

	_, err = cfg.SetAll(ctx, map[string][]string{"ui.theme": {"nord"}, "no.such": {"1"}})
	require.ErrorIs(t, err, ErrUnknownKey)

	_, err = cfg.SetAll(ctx, map[string][]string{"audio.sample_rate": {"22050"}})
	require.ErrorIs(t, err, ErrInvalidValue)

	theme, err := live.Get(ctx, "ui.theme")
	require.NoError(t, err)
	assert.True(t, theme.Default, "a refused import sends nothing")
}

// TestRemoteReads covers:
//   - reading the instance's settings with this gofi's definitions, so the restart note and path
//     lists show as they do without an instance.
//   - a setting this gofi does not define, left out of the list.
//   - an unknown key failing before any call.
//   - resetting one setting and every setting.
func TestRemoteReads(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	live, _ := builtinSettings(t)

	_, err := live.Set(ctx, "local.paths", []string{"/a", "/b"})
	require.NoError(t, err)

	// This gofi defines every setting the instance does but ui.mouse.
	own := newRegistry(slices.DeleteFunc(Builtin().Defs(), func(def Def) bool { return def.Key == MouseKey }))
	cfg := Remote{Client: serveSettings(t, live), Registry: own}

	values, err := cfg.List(ctx)
	require.NoError(t, err)
	require.Len(t, values, len(Builtin().Defs())-1, "a setting this gofi does not define is left out")
	assert.Equal(t, "audio.sample_rate", values[0].Def.Key)
	assert.True(t, values[0].Def.Restart, "the definition is this gofi's own")

	value, err := cfg.Get(ctx, "local.paths")
	require.NoError(t, err)
	assert.Equal(t, "/a\n/b", value.Display())

	_, err = cfg.Get(ctx, MouseKey)
	require.ErrorIs(t, err, ErrUnknownKey, "a key this gofi does not define fails before any call")

	_, err = cfg.Set(ctx, "ui.theme", []string{"nord"})
	require.NoError(t, err)
	require.NoError(t, cfg.Reset(ctx, "ui.theme"))

	theme, err := live.Get(ctx, "ui.theme")
	require.NoError(t, err)
	assert.True(t, theme.Default)

	require.NoError(t, cfg.Reset(ctx, ""))

	paths, err := live.Get(ctx, "local.paths")
	require.NoError(t, err)
	assert.True(t, paths.Default, "a reset of every setting reaches the instance")

	require.ErrorIs(t, cfg.Reset(ctx, "no.such"), ErrUnknownKey)
}

// TestRemoteFailures covers each call to the instance failing once the connection is gone, with
// an error that says the running gofi did not answer.
func TestRemoteFailures(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	live, _ := builtinSettings(t)
	client := serveSettings(t, live)
	cfg := Remote{Client: client, Registry: Builtin()}

	require.NoError(t, client.Close())

	_, err := cfg.List(ctx)
	require.ErrorContains(t, err, "running gofi: ")

	_, err = cfg.Get(ctx, "ui.theme")
	require.ErrorContains(t, err, "running gofi: ")

	_, err = cfg.Set(ctx, "ui.theme", []string{"nord"})
	require.ErrorContains(t, err, "running gofi: ")

	require.ErrorContains(t, cfg.Reset(ctx, "ui.theme"), "running gofi: ")

	_, err = cfg.SetAll(ctx, map[string][]string{"ui.theme": {"nord"}})
	require.ErrorContains(t, err, "running gofi: ")
}

// TestDefaults covers the settings of a data directory without a database:
//   - each setting reads its default.
//   - every setting lists at its default in registry order.
//   - an unknown key fails.
func TestDefaults(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	cfg := Defaults{Registry: Builtin()}

	value, err := cfg.Get(ctx, "ui.theme")
	require.NoError(t, err)
	assert.Equal(t, "gofi", value.Text)
	assert.True(t, value.Default)

	_, err = cfg.Get(ctx, "no.such")
	require.ErrorIs(t, err, ErrUnknownKey)

	values, err := cfg.List(ctx)
	require.NoError(t, err)
	require.Len(t, values, len(Builtin().Defs()))
	assert.Equal(t, "audio.sample_rate", values[0].Def.Key)

	for _, each := range values {
		assert.True(t, each.Default, "%s is at its default", each.Def.Key)
	}
}
