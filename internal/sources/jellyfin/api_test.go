// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestLogin covers a login returning a token that later calls use, a wrong password, and a
// server that answers without a token.
func TestLogin(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"ServerName":"den","Version":"10.11.0"}`)
	})
	ctx := t.Context()

	client := newClient(t, server, "")

	login, err := client.Login(ctx, testUser, secrets.New(testPassword))
	require.NoError(t, err)
	assert.Equal(t, testToken, login.Token.Reveal())
	assert.Equal(t, testUserID, login.UserID)
	assert.Equal(t, "Nick", login.UserName)

	info, err := client.Info(ctx)
	require.NoError(t, err)
	assert.Equal(t, Server{Name: "den", Version: "10.11.0"}, info)

	_, err = newClient(t, server, "").Login(ctx, testUser, secrets.New("wrong"))
	require.ErrorIs(t, err, ErrBadCredentials)
}

// TestLoginWithoutToken covers a server that accepts a login but sends no token.
func TestLoginWithoutToken(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, nil)
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"User":{"Id":""},"AccessToken":""}`)
	})

	_, err := newClient(t, server, "").Login(t.Context(), testUser, secrets.New(testPassword))
	require.ErrorIs(t, err, ErrBadResponse)

	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `nope`)
	})

	_, err = newClient(t, server, "").Login(t.Context(), testUser, secrets.New(testPassword))
	require.ErrorIs(t, err, ErrBadResponse)
}

// TestSongs covers listing the user's audio items in pages and decoding their fields.
func TestSongs(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		assert.Equal(t, "/Items", r.URL.Path)
		assert.Equal(t, testUserID, query.Get("userId"))
		assert.Equal(t, "Audio", query.Get("IncludeItemTypes"))
		assert.Equal(t, "20", query.Get("StartIndex"))
		assert.Equal(t, "10", query.Get("Limit"))

		writeJSON(w, `{"Items":[{"Id":"s1","Name":"Angel","Album":"Mezzanine","AlbumArtist":"Massive Attack",
			"Artists":["Massive Attack"],"Container":"flac","DateCreated":"2024-05-01T10:00:00.0000000Z",
			"Genres":["Trip hop"],"RunTimeTicks":3790000000,"IndexNumber":1,"ParentIndexNumber":1,
			"ProductionYear":1998}],"TotalRecordCount":21}`)
	})

	songs, err := newClient(t, server, testToken).Songs(t.Context(), testUserID, 20, 10)
	require.NoError(t, err)
	require.Len(t, songs, 1)

	song := songs[0]
	assert.Equal(t, "Angel", song.Name)
	assert.Equal(t, []string{"Massive Attack"}, song.Artists)
	assert.Equal(t, 379*time.Second, song.Length())
	assert.Equal(t, time.Date(2024, time.May, 1, 10, 0, 0, 0, time.UTC), song.Added())
	assert.True(t, (&Song{DateCreated: "soon"}).Added().IsZero())
}

// TestSourceOpen covers a song streaming through the universal endpoint as a format gofi
// decodes, and a stream in a format it cannot.
func TestSourceOpen(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		assert.Equal(t, streamContainers, query.Get("Container"))
		assert.Equal(t, testDevice, query.Get("DeviceId"))

		switch r.URL.Path {
		case "/Audio/s1/universal":
			w.Header().Set("Content-Type", "audio/flac")
			_, _ = w.Write([]byte("fLaC"))
		case "/Audio/s2/universal":
			w.Header().Set("Content-Type", "audio/midi")
			_, _ = w.Write([]byte("midi"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	source := NewSource(newClient(t, server, testToken), testUserID)

	stream, err := source.Open(t.Context(), "s1")
	require.NoError(t, err)

	body, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, "fLaC", string(body))
	assert.Equal(t, "s1.flac", stream.Name)

	_, err = source.Open(t.Context(), "s2")
	require.ErrorIs(t, err, ErrUnknownFormat)

	_, err = source.Open(t.Context(), "s3")
	require.ErrorIs(t, err, ErrNotFound)
}
