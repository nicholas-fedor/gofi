// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// fakeLinker answers every link with the same tracks, or fails.
type fakeLinker struct {
	// err is the failure, or nil.
	err error
	// tracks are what each link names.
	tracks []sources.Track
	// start is the index each link starts at.
	start int
}

// Link answers a link.
func (f fakeLinker) Link(context.Context, string) ([]sources.Track, int, error) {
	return f.tracks, f.start, f.err
}

// TestRegisterYouTubeWithoutYtdlp covers starting with a YouTube account where yt-dlp is not
// installed: the source is listed, offline, with the reason, registers nothing, and no source
// plays links.
func TestRegisterYouTubeWithoutYtdlp(t *testing.T) {
	t.Parallel()

	sess := addYouTube(t)
	registry := sources.NewRegistry()
	log := zerolog.Nop()

	set := registerYouTube(t.Context(), sess.Store, registry, &youtubeDeps{creds: nil, find: noYtdlp, http: nil}, &log)
	require.Len(t, set.list, 1)
	assert.Nil(t, set.paste.current())

	src := set.list[0]
	require.ErrorIs(t, src.Err, ytdlp.ErrNoYtdlp)
	assert.Equal(t, StatusOffline, src.Status)
	assert.Equal(t, "YouTube", src.Name, "the source named after its kind reads YouTube")
	assert.Equal(t, "YouTube", (&sourcesview.Source{Kind: src.Kind}).KindName())

	_, err := src.Browser.Albums(t.Context(), sources.AlbumQuery{})
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)

	_, err = registry.Open(t.Context(), &playback.Item{Source: src.Key, Ref: "dQw4w9WgXcQ"})
	require.ErrorIs(t, err, sources.ErrUnknownSource)
}

// TestRegisterYouTubeNone covers starting with no YouTube account, which lists and registers
// nothing, and looks for no yt-dlp.
func TestRegisterYouTubeNone(t *testing.T) {
	t.Parallel()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	log := zerolog.Nop()
	find := func() (*ytdlp.Runner, error) {
		t.Error("yt-dlp was looked for")

		return nil, nil //nolint:nilnil // The test fails before the runner matters.
	}

	set := registerYouTube(t.Context(), sess.Store, sources.NewRegistry(), &youtubeDeps{
		creds: nil, find: find, http: nil,
	}, &log)
	assert.Empty(t, set.list)
	assert.Nil(t, set.paste.current())
}

// TestRegisterYouTubeModes covers each account mode inside the running gofi, as gofi source add
// youtube records it: the anonymous viewer and the browser cookies read nothing from the secrets
// store, which is nil for them, and the Google account reads its client and refresh token from
// the in-memory store and lists its library through the fake Google. Every one registers, and
// the first plays links.
func TestRegisterYouTubeModes(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := youtubeDB(t)
	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 2})
	creds := secretstest.NewMemory()

	_, err := youtube.AddAnonymous(ctx, db, "Anon")
	require.NoError(t, err)

	_, err = youtube.AddCookies(ctx, db, "Browser", browsers.Cookies{Browser: "firefox", Profile: ""})
	require.NoError(t, err)

	link, err := youtube.StartGoogle(ctx, api.Client(), secrets.New(googletest.ClientID),
		secrets.New(googletest.ClientSecret))
	require.NoError(t, err)
	require.NoError(t, link.Wait(ctx, time.Millisecond))

	_, err = link.Add(ctx, db, creds, "Google", nil)
	require.NoError(t, err)

	registry, log := sources.NewRegistry(), zerolog.Nop()
	set := registerYouTube(ctx, db, registry, &youtubeDeps{creds: creds, find: anyYtdlp, http: api.Client()}, &log)
	require.Len(t, set.list, 3)

	modes := map[string]youtube.Mode{}

	for i := range set.list {
		src := &set.list[i]
		require.NoError(t, src.Err, src.Name)
		assert.Equal(t, StatusUnchecked, src.Status, src.Name)

		yt, ok := src.Searcher.(*youtube.Source)
		require.True(t, ok, src.Name)

		modes[src.Name] = yt.Login().Mode()

		_, err = registry.Open(ctx, &playback.Item{Source: src.Key, Ref: ""})
		require.NotErrorIs(t, err, sources.ErrUnknownSource, "%s registers", src.Name)
	}

	assert.Equal(t, map[string]youtube.Mode{
		"Anon": youtube.ModeNone, "Browser": youtube.ModeCookies, "Google": youtube.ModeGoogle,
	}, modes)
	assert.Same(t, set.list[0].Searcher, set.paste.current(), "the first source plays links")

	google, ok := set.list[2].Browser.(sources.PlaylistBrowser)
	require.True(t, ok)

	page, err := google.Playlists(ctx, sources.ListQuery{Offset: 0, Limit: 50})
	require.NoError(t, err)
	assert.Equal(t, 4, page.Total, "Liked Music and Liked Videos, then the account's two playlists")
	assert.Contains(t, api.Calls(), "GET /youtube/v3/playlists", "the library came through the API")
}

// TestRegisterYouTubeGoogleSignIn covers a Google account whose sign-in the TUI cannot read: with
// no secrets store open, and with a store that lost its refresh token. The source is listed to
// sign in again, fails every call with the reason, and registers nothing.
func TestRegisterYouTubeGoogleSignIn(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := youtubeDB(t)
	api := googletest.New(t, &googletest.Options{Channel: "nick"})
	kept := secretstest.NewMemory()

	link, err := youtube.StartGoogle(ctx, api.Client(), secrets.New(googletest.ClientID),
		secrets.New(googletest.ClientSecret))
	require.NoError(t, err)
	require.NoError(t, link.Wait(ctx, time.Millisecond))

	added, err := link.Add(ctx, db, kept, "Google", nil)
	require.NoError(t, err)

	lost := secretstest.NewMemory()
	require.NoError(t, lost.Set(ctx, secrets.Item(added.ID, youtube.FieldClientID), secrets.New(googletest.ClientID)))

	for _, test := range []struct {
		creds secrets.Store
		want  error
		name  string
	}{
		{name: "no store", creds: nil, want: secrets.ErrUnavailable},
		{name: "lost token", creds: lost, want: sources.ErrSignIn},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			registry, log := sources.NewRegistry(), zerolog.Nop()
			set := registerYouTube(t.Context(), db, registry, &youtubeDeps{
				creds: test.creds, find: anyYtdlp, http: api.Client(),
			}, &log)
			require.Len(t, set.list, 1)

			src := set.list[0]
			require.ErrorIs(t, src.Err, test.want)
			assert.Equal(t, StatusSignIn, src.Status)
			assert.Nil(t, set.paste.current())

			_, err := src.Browser.Albums(t.Context(), sources.AlbumQuery{})
			require.ErrorIs(t, err, test.want)

			_, err = registry.Open(t.Context(), &playback.Item{Source: src.Key, Ref: "dQw4w9WgXcQ"})
			require.ErrorIs(t, err, sources.ErrUnknownSource)
		})
	}
}

// TestRegisterRemoteSkipsYouTube covers a YouTube account with no credentials beside no server:
// the servers' registration leaves it out and never opens the secrets store, which here is a
// secrets file that does not exist.
func TestRegisterRemoteSkipsYouTube(t *testing.T) {
	t.Parallel()

	sess := addYouTube(t)

	_, err := sess.Settings.Set(t.Context(), secretsBackendKey, []string{secrets.BackendFile})
	require.NoError(t, err)

	log := zerolog.Nop()

	conns, creds := registerServers(t.Context(), sess, sources.NewRegistry(), testConnector(), &log)
	assert.Nil(t, conns)
	assert.Nil(t, creds)
}

// TestRegisterRemoteOpensForGoogle covers a YouTube source of a Google account beside no server:
// startup opens the secrets store for its client and sign-in, which here is a secrets file that
// does not exist, so the failure is logged, and the YouTube source gets no server card.
func TestRegisterRemoteOpensForGoogle(t *testing.T) {
	t.Parallel()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	_, err = sess.Settings.Set(t.Context(), secretsBackendKey, []string{secrets.BackendFile})
	require.NoError(t, err)

	acct := accounts.Account{
		Kind: accounts.KindYouTube, Name: "YouTube", URL: youtube.Home, InSearch: true,
		Extra: map[string]string{"mode": "google"},
	}
	_, err = accounts.Add(t.Context(), sess.Store, secretstest.NewMemory(), &acct, map[string]secrets.Secret{
		youtube.FieldClientID: secrets.New(googletest.ClientID),
	})
	require.NoError(t, err)

	var logged bytes.Buffer

	log := zerolog.New(&logged)

	conns, creds := registerServers(t.Context(), sess, sources.NewRegistry(), testConnector(), &log)
	assert.Empty(t, conns, "the YouTube source is no server")
	assert.Nil(t, creds)
	assert.Contains(t, logged.String(), "sources with credentials are off")
	assert.Contains(t, logged.String(), secrets.ErrNoFile.Error())
}

// TestYouTubeSource covers the source the TUI lists for a YouTube account: it keeps the name the
// user chose, browses, searches and fetches its art itself, lists albums in one order only, and
// names its host.
func TestYouTubeSource(t *testing.T) {
	t.Parallel()

	acct := accounts.Account{ID: 4, Kind: accounts.KindYouTube, Name: "yt", URL: youtube.Home, InSearch: false}

	src := youtubeSource(t.Context(), &acct, &youtubeKit{creds: nil, runner: nil, missing: nil, http: nil})
	assert.Equal(t, "youtube:4", src.Key)
	assert.Equal(t, "yt", src.Name, "a name the user chose stays")
	assert.Equal(t, youtubeHost, src.Host)
	assert.Equal(t, []sources.AlbumSort{sources.SortAdded}, src.Sorts)
	assert.False(t, src.InSearch)
	assert.Equal(t, StatusUnchecked, src.Status)
	require.NoError(t, src.Err)

	yt, ok := src.Browser.(*youtube.Source)
	require.True(t, ok, "the browser is the source itself, with no cache in front")
	assert.Same(t, yt, src.Searcher)
	assert.Same(t, yt, src.Art)

	_, isPlaylists := src.Browser.(sources.PlaylistBrowser)
	assert.True(t, isPlaylists)
}

// TestWithServices covers placing YouTube sources among the servers by name, ignoring case,
// after the local files.
func TestWithServices(t *testing.T) {
	t.Parallel()

	named := func(names ...string) []Source {
		list := make([]Source, 0, len(names))
		for _, name := range names {
			list = append(list, Source{Name: name, Key: name})
		}

		return list
	}

	names := func(list []Source) []string {
		out := make([]string, 0, len(list))
		for i := range list {
			out = append(out, list[i].Name)
		}

		return out
	}

	lineup := named("Local", "attic", "Zebra")

	assert.Equal(t, []string{"Local", "attic", "youtube", "Zebra"}, names(withServices(lineup, named("youtube"))))
	assert.Equal(t, []string{"Local", "attic", "Zebra"}, names(lineup), "the lineup is not changed")
	assert.Equal(t, []string{"Local", "attic", "Zebra"}, names(withServices(lineup, nil)))
	assert.Equal(t, []string{"youtube"}, names(withServices(nil, named("youtube"))))
}

// TestStoreLibraryLinks covers the links a remote command plays: every link's tracks, in order,
// from the start the first one names, and the failures: no YouTube source, and a link that does
// not read.
func TestStoreLibraryLinks(t *testing.T) {
	t.Parallel()

	tracks := []sources.Track{
		{Source: "youtube:4", Ref: "nTR4o5Qy9dk", Title: "Night Drive", AlbumRef: "nTR4o5Qy9dk", Duration: time.Minute},
		{Source: "youtube:4", Ref: "Hw7-lights0", Title: "Highway Lights"},
	}

	lib := storeLibrary{db: nil, paste: newLinkHolder(fakeLinker{err: nil, tracks: tracks, start: 1})}

	items, start, err := lib.Links(t.Context(), []string{"https://a", "https://b"})
	require.NoError(t, err)
	assert.Equal(t, 1, start)
	require.Len(t, items, 4)
	assert.Equal(t, tracks[0].Item(), items[0])
	assert.Equal(t, "Hw7-lights0", items[3].Ref)

	_, _, err = storeLibrary{db: nil, paste: nil}.Links(t.Context(), []string{"https://a"})
	require.ErrorIs(t, err, errNoLinks)

	_, _, err = storeLibrary{db: nil, paste: newLinkHolder(nil)}.Links(t.Context(), []string{"https://a"})
	require.ErrorIs(t, err, errNoLinks)

	broken := errors.New("not a YouTube link")

	_, _, err = storeLibrary{db: nil, paste: newLinkHolder(fakeLinker{err: broken})}.Links(t.Context(), []string{"https://a"})
	require.ErrorIs(t, err, broken)
}

// TestAccountAdminRemoveYouTube covers removing a YouTube source from the Sources view while no
// secrets store can be opened, which a source with no credentials never needs.
func TestAccountAdminRemoveYouTube(t *testing.T) {
	t.Parallel()

	f := newAdminFixture(t)
	f.admin.creds = newSecretsHolder(nil, nil)

	acct := accounts.Account{Kind: accounts.KindYouTube, Name: "youtube", URL: youtube.Home, InSearch: true}
	added, err := accounts.Add(t.Context(), f.db, secretstest.NewMemory(), &acct, nil)
	require.NoError(t, err)

	require.NoError(t, f.admin.Remove(t.Context(), added.Key()))

	_, err = accounts.Find(t.Context(), f.db, "youtube")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}
