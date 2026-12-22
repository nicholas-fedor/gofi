// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// TestNewOptions covers the options the scrobble commands run with. Those are the services they are
// given, an HTTP client, a prompt on the terminal, and the secrets store of the session.
func TestNewOptions(t *testing.T) {
	t.Parallel()

	sess, err := session.Open(t.Context(), storetest.DataDir(t))
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	services := servicesAt(listenbrainz.DefaultURL, lastfm.DefaultURL)
	opts := newOptions(&cobra.Command{}, sess, services)
	assert.Equal(t, services, opts.services)
	assert.NotNil(t, opts.http)
	assert.NotNil(t, opts.ask)
	assert.NotNil(t, opts.secrets)
}
