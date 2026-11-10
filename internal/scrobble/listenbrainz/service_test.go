// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestListenBrainzService covers what ListenBrainz declares: its names, which are the ones the
// scrobbler knows it by, its setting, its one credential, and the plays it takes, which are any
// with an artist and a title, a stream title's among them. Its sender needs a root it can call.
func TestListenBrainzService(t *testing.T) {
	t.Parallel()

	service := NewService(DefaultURL)

	assert.Equal(t, scrobble.ListenBrainz, service.Name())
	assert.Equal(t, "ListenBrainz", service.Label())
	assert.Equal(t, scrobble.LabelOf(scrobble.ListenBrainz), service.Label())
	assert.Equal(t, settings.ListenBrainz, service.Setting())
	assert.Equal(t, []string{itemListenBrainzToken}, service.Items())
	assert.Equal(t, []string{"scrobble/listenbrainz/token"}, service.Items(),
		"the item keeps its name, so a link stays readable")
	assert.True(t, service.Takes(&scrobble.Track{Source: "local", Artist: "Massive Attack", Title: "Angel"}))
	assert.True(t, service.Takes(&scrobble.Track{Source: "radio", Artist: "Bonobo", Title: "Kiara", Radio: true}))
	assert.False(t, service.Takes(&scrobble.Track{Source: "local", Title: "Untitled"}), "no artist")

	_, err := service.Open([]secrets.Secret{secrets.New(testToken)}, http.DefaultClient)
	require.NoError(t, err)

	_, err = NewService("ftp://listenbrainz").Open([]secrets.Secret{secrets.New(testToken)}, nil)
	require.Error(t, err)
}
