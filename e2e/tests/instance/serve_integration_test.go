// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package instance_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TestServe covers gofi serve, which runs the player with no terminal:
//   - the gofi commands play a folder, list the queue it filled, and skip through it.
//   - a second gofi serve is refused while the first runs on the same data directory.
//   - gofi quit ends it cleanly.
func TestServe(t *testing.T) {
	t.Parallel()

	sb, err := harness.NewSandbox(suite.Binary, nil)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sb.Remove()) })

	require.NoError(t, setup.SeedLibrary(t.Context(), sb, fixture.DefaultLibrary()))

	svc, err := sb.Serve(t.Context())
	require.NoError(t, err)

	stopped := false

	t.Cleanup(func() {
		if !stopped {
			assert.NoError(t, svc.Stop())
		}
	})

	out, err := sb.Run(t.Context(), "", "status")
	require.NoError(t, err)
	assert.Contains(t, out, "nothing queued")

	_, err = sb.Run(t.Context(), "", "play", sb.Music)
	require.NoError(t, err)

	out, err = sb.Run(t.Context(), "", "queue")
	require.NoError(t, err)
	assert.Contains(t, out, "Angel")

	_, err = sb.Run(t.Context(), "", "next")
	require.NoError(t, err)

	out, err = sb.Run(t.Context(), "", "status")
	require.NoError(t, err)
	assert.NotContains(t, out, "nothing queued")

	out, err = sb.Run(t.Context(), "", "serve")
	require.Error(t, err)
	assert.Contains(t, out, "already running")

	stopped = true

	_, err = sb.Run(t.Context(), "", "quit")
	require.NoError(t, err)
	require.NoError(t, svc.Wait(), "gofi quit stops gofi serve")
}

// TestCommandDuringStart covers a command sent while gofi serve starts. An ffmpeg that takes a
// second to answer holds the start up, right after the audio output opened. gofi status waits for
// gofi serve and reports its state.
func TestCommandDuringStart(t *testing.T) {
	t.Parallel()

	tools := t.TempDir()
	asked := filepath.Join(tools, "asked")
	script := "#!/bin/sh\n: >'" + asked + "'\nsleep 1\n"

	require.NoError(t, os.WriteFile(filepath.Join(tools, "ffmpeg"), []byte(script), 0o700))

	sb, err := harness.NewSandbox(suite.Binary, []string{
		"PATH=" + tools + string(os.PathListSeparator) + os.Getenv("PATH"),
	})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sb.Remove()) })

	var wg sync.WaitGroup

	wg.Go(func() {
		if !assert.Eventually(t, func() bool {
			_, statErr := os.Stat(asked)

			return statErr == nil
		}, suite.StartTimeout, 5*time.Millisecond, "gofi serve looks for ffmpeg") {
			return
		}

		out, runErr := sb.Run(t.Context(), "", "status")
		if assert.NoError(t, runErr) {
			assert.Contains(t, out, "nothing queued")
		}
	})

	svc, err := sb.Serve(t.Context())
	wg.Wait()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, svc.Stop()) })
}

// TestCommandDuringPassphrase covers a command sent while gofi asks for the secrets passphrase as it
// starts. gofi status says that gofi is not running, since the passphrase can take any time to
// arrive. It reports gofi's state once the passphrase is typed.
func TestCommandDuringPassphrase(t *testing.T) {
	t.Parallel()

	server := subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	sb, err := harness.NewSandbox(suite.Binary, nil)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sb.Remove()) })

	require.NoError(t, setup.AddSubsonic(t.Context(), sb, "Navidrome", server, suite.Passphrase))

	term, err := terminal.Spawn(t.Context(), &terminal.Spec{
		Binary: sb.Binary, Dir: sb.Home, Args: nil, Env: sb.Env(), Width: 0, Height: 0,
	})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, term.Close()) })

	ctx, cancel := context.WithTimeout(t.Context(), suite.StartTimeout)
	defer cancel()

	require.NoError(t, term.WaitFor(ctx, suite.SecretsPrompt))

	out, err := sb.Run(ctx, "", "status")
	require.Error(t, err)
	assert.Contains(t, out, "gofi is not running")

	_, err = term.Answer(ctx, suite.SecretsPrompt, suite.Passphrase)
	require.NoError(t, err)
	require.NoError(t, term.Ready(ctx))

	out, err = sb.Run(ctx, "", "status")
	require.NoError(t, err)
	assert.Contains(t, out, "nothing queued")
}
