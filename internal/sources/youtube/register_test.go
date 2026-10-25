// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// youtubeAccount returns a database holding one YouTube source with no account.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func youtubeAccount(t *testing.T) *store.Store {
	t.Helper()

	db := openDB(t)

	_, err := accounts.Add(t.Context(), db, nil, &accounts.Account{
		Kind: accounts.KindYouTube, Name: "youtube", URL: Home, InSearch: true,
	}, nil)
	require.NoError(t, err)

	return db
}

// TestRegisterWithoutYtdlp covers a YouTube source whose yt-dlp is missing: it comes back with
// the reason, registers nothing, plays no links, and the missing yt-dlp is logged.
func TestRegisterWithoutYtdlp(t *testing.T) {
	t.Parallel()

	db := youtubeAccount(t)
	registry, links := sources.NewRegistry(), NewLinkHolder()

	var logged bytes.Buffer

	log := zerolog.New(&logged)

	conns := Register(t.Context(), db, registry, &RegisterOptions{
		Creds: nil, Find: noYtdlp, HTTP: nil, Links: links,
	}, &log)
	require.Len(t, conns, 1)
	assert.Nil(t, links.current())
	assert.Nil(t, conns[0].Source)
	require.ErrorIs(t, conns[0].Err, ytdlp.ErrNoYtdlp)
	assert.Equal(t, accounts.StatusOffline, accounts.StatusOf(conns[0].Err))
	assert.Contains(t, logged.String(), "YouTube is off")

	_, err := open.New(registry, nil, nil).Open(t.Context(), &playback.Item{Source: conns[0].Acct.Key(), Ref: "dQw4w9WgXcQ"})
	require.ErrorIs(t, err, sources.ErrUnknownSource)
}

// TestRegisterNone covers a gofi with no YouTube source, which never looks for yt-dlp.
func TestRegisterNone(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()
	find := func() (*ytdlp.Runner, error) {
		t.Error("yt-dlp was looked for")

		return nil, nil //nolint:nilnil // The test fails before the runner matters.
	}

	links := NewLinkHolder()
	conns := Register(t.Context(), openDB(t), sources.NewRegistry(), &RegisterOptions{
		Creds: nil, Find: find, HTTP: nil, Links: links,
	}, &log)
	assert.Empty(t, conns)
	assert.Nil(t, links.current())
}

// TestRegisterModes covers registering a source of each way to reach YouTube: no account, a
// browser's cookies and a Google account, whose library comes through the API. The first source
// plays links.
func TestRegisterModes(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openDB(t)
	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 2})
	creds := secretstest.NewMemory()

	_, err := AddAnonymous(ctx, db, "Anon")
	require.NoError(t, err)

	_, err = AddCookies(ctx, db, "Browser", browsers.Cookies{Browser: "firefox", Profile: ""})
	require.NoError(t, err)

	link, err := StartGoogle(ctx, api.Client(), "", secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.NoError(t, err)
	require.NoError(t, link.Wait(ctx, time.Millisecond))

	_, err = link.Add(ctx, db, creds, "Google", nil)
	require.NoError(t, err)

	registry, links, log := sources.NewRegistry(), NewLinkHolder(), zerolog.Nop()
	conns := Register(ctx, db, registry, &RegisterOptions{
		Creds: creds, Find: anyYtdlp, HTTP: api.Client(), Links: links,
	}, &log)
	require.Len(t, conns, 3)

	modes := map[string]Mode{}

	for i := range conns {
		conn := &conns[i]
		require.NoError(t, conn.Err, conn.Acct.Name)

		modes[conn.Acct.Name] = conn.Source.Login().Mode()

		assert.True(t, holds(t, registry, conn.Acct.Key()), "%s registers", conn.Acct.Name)
	}

	assert.Equal(t, map[string]Mode{"Anon": ModeNone, "Browser": ModeCookies, "Google": ModeGoogle}, modes)
	assert.Same(t, conns[0].Source, links.current(), "the first source plays links")

	page, err := conns[2].Source.Playlists(ctx, media.ListQuery{Offset: 0, Limit: 50})
	require.NoError(t, err)
	assert.Equal(t, 4, page.Total, "Liked Music and Liked Videos, then the account's two playlists")
	assert.Contains(t, api.Calls(), "GET /youtube/v3/playlists", "the library came through the API")
}

// TestRegisterGoogleSignIn covers a Google account whose sign-in cannot be read, with no secrets
// store or with the refresh token lost: it comes back with a reason that asks to sign in again,
// registers nothing and plays no links.
func TestRegisterGoogleSignIn(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openDB(t)
	api := googletest.New(t, &googletest.Options{Channel: "nick"})
	kept := secretstest.NewMemory()

	link, err := StartGoogle(ctx, api.Client(), "", secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.NoError(t, err)
	require.NoError(t, link.Wait(ctx, time.Millisecond))

	added, err := link.Add(ctx, db, kept, "Google", nil)
	require.NoError(t, err)

	lost := secretstest.NewMemory()
	require.NoError(t, lost.Set(ctx, secrets.Item(added.ID, FieldClientID), secrets.New(googletest.ClientID)))

	// tests lists each secrets store and the reason its source cannot be built.
	tests := []struct {
		// creds is the secrets store, or nil for none.
		creds secrets.Store
		// want is the reason.
		want error
		// name names the case.
		name string
	}{
		{name: "no store", creds: nil, want: secrets.ErrUnavailable},
		{name: "lost token", creds: lost, want: sources.ErrSignIn},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			registry, links, log := sources.NewRegistry(), NewLinkHolder(), zerolog.Nop()
			conns := Register(t.Context(), db, registry, &RegisterOptions{
				Creds: tt.creds, Find: anyYtdlp, HTTP: api.Client(), Links: links,
			}, &log)
			require.Len(t, conns, 1)
			require.ErrorIs(t, conns[0].Err, tt.want)
			assert.Equal(t, accounts.StatusSignIn, accounts.StatusOf(conns[0].Err))
			assert.Nil(t, links.current())
			assert.False(t, holds(t, registry, added.Key()))
		})
	}
}

// TestRegisterListFails covers a database whose accounts cannot be listed, which registers
// nothing and logs why.
func TestRegisterListFails(t *testing.T) {
	t.Parallel()

	db := openDB(t)
	require.NoError(t, db.Close())

	var logged bytes.Buffer

	log := zerolog.New(&logged)

	assert.Empty(t, Register(t.Context(), db, sources.NewRegistry(), &RegisterOptions{
		Creds: nil, Find: anyYtdlp, HTTP: nil, Links: NewLinkHolder(),
	}, &log))
	assert.Contains(t, logged.String(), "YouTube is off")
}
