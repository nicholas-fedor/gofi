// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestNewOptions covers the options the scrobble commands run with: the services' own API roots,
// an HTTP client, a prompt on the terminal, and the secrets store of the session.
func TestNewOptions(t *testing.T) {
	t.Parallel()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	opts := newOptions(&cobra.Command{}, sess)
	assert.Equal(t, scrobble.Builtin(scrobble.DefaultEndpoints()), opts.services)
	assert.NotNil(t, opts.http)
	assert.NotNil(t, opts.ask)
	assert.NotNil(t, opts.secrets)
}
