// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestListenBrainzService covers what ListenBrainz declares: its names, its setting, its one
// credential, and the plays it takes, which are any with an artist and a title, a stream title's
// among them. Its sender needs a root it can call.
func TestListenBrainzService(t *testing.T) {
	t.Parallel()

	service := named(t, ListenBrainz)

	assert.Equal(t, "ListenBrainz", service.Label())
	assert.Equal(t, settings.ListenBrainz, service.Setting())
	assert.Equal(t, []string{itemListenBrainzToken}, service.Items())
	assert.True(t, service.Takes(&angel))
	assert.True(t, service.Takes(&Track{Source: "radio", Artist: "Bonobo", Title: "Kiara", Radio: true}))
	assert.False(t, service.Takes(&Track{Source: "local", Title: "Untitled"}), "no artist")

	_, err := service.Open([]secrets.Secret{secrets.New(lbToken)}, http.DefaultClient)
	require.NoError(t, err)

	_, err = listenBrainzService{root: "ftp://listenbrainz"}.Open([]secrets.Secret{secrets.New(lbToken)}, nil)
	require.Error(t, err)
}
