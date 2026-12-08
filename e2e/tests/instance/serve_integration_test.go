// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package instance_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
)

// TestServe covers gofi serve, which runs the player with no terminal:
//   - the gofi commands play a folder and list the queue it filled. They skip through it too.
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
