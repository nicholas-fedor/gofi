// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestLastfmService covers what Last.fm declares:
//   - its names and its setting.
//   - its three credentials in the order its sender reads them.
//   - the most plays one submission takes.
//   - the plays it takes.
//
// The scrobbler knows it by those names. The plays are those with an artist and a title that are no
// stream title.
//
// Its sender needs a root it can call.
func TestLastfmService(t *testing.T) {
	t.Parallel()

	service := NewService(DefaultURL)
	creds := []secrets.Secret{secrets.New("k"), secrets.New("s"), secrets.New("sk")}
	angel := scrobble.Track{
		Source: "local", Ref: "/music/angel.flac", Artist: "Massive Attack", Title: "Angel", Album: "Mezzanine",
		Length: 6*time.Minute + 19*time.Second, Radio: false,
	}

	assert.Equal(t, scrobble.Lastfm, service.Name())
	assert.Equal(t, "Last.fm", service.Label())
	assert.Equal(t, scrobble.LabelOf(scrobble.Lastfm), service.Label())
	assert.Equal(t, settings.Lastfm, service.Setting())
	assert.Equal(t, []string{itemLastfmKey, itemLastfmSecret, itemLastfmSession}, service.Items())
	assert.Equal(t, []string{"scrobble/lastfm/api-key", "scrobble/lastfm/secret", "scrobble/lastfm/session"},
		service.Items(), "the items keep their names, so a link stays readable")
	assert.Equal(t, 50, service.Batch(), "one track.scrobble call takes 50 plays")
	assert.True(t, service.Takes(&angel))
	assert.False(t, service.Takes(&scrobble.Track{Source: "radio", Artist: "Bonobo", Title: "Kiara", Radio: true}))
	assert.False(t, service.Takes(&scrobble.Track{Source: "local", Artist: "Bonobo"}), "no title")

	_, err := service.Open(creds, http.DefaultClient)
	require.NoError(t, err)

	_, err = NewService("ftp://last.fm").Open(creds, nil)
	require.Error(t, err)
}
