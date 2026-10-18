// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// youtubeAdminOver returns the adapter of a YouTube manager over a fresh database and a fake
// Google made with opts, whose sign-ins it checks every millisecond, finding yt-dlp with find.
//
// Parameters:
//   - t: the test.
//   - opts: the fake Google's account.
//   - find: looks for yt-dlp.
//
// Returns:
//   - youtubeAdmin: the adapter.
func youtubeAdminOver(
	t *testing.T, opts *googletest.Options, find func() (*ytdlp.Runner, error),
) youtubeAdmin {
	t.Helper()

	db := youtubeDB(t)
	api := googletest.New(t, opts)
	accts := accounts.NewManager(&accounts.ManagerOptions{
		Registry: sources.NewRegistry(), Queue: nil, Creds: secrets.NewHolder(secretstest.NewMemory(), nil, nil),
		HTTP: api.Client(), DB: db, Settings: settings.New(db, settings.Builtin()), Connector: accounts.NewConnector(nil),
	})

	return youtubeAdmin{youtubeManager: youtube.NewManager(accts, &youtube.ManagerOptions{
		Find: find, Probe: ytdlp.Probe, Links: youtube.NewLinkHolder(), Poll: time.Millisecond,
	})}
}

// TestYouTubeSource covers the source the TUI lists for a YouTube account: it keeps the name the
// user chose, browses, searches and fetches its art through its connection's source, lists
// albums in one order only, and names its host. A source whose yt-dlp is missing reads YouTube,
// is offline and fails every call with the reason.
func TestYouTubeSource(t *testing.T) {
	t.Parallel()

	acct := accounts.Account{ID: 4, Kind: accounts.KindYouTube, Name: "yt", URL: youtube.Home, InSearch: false}
	yt := youtube.New(nil, nil, acct.Key())

	src := youtubeSource(&youtube.Connection{Source: yt, Err: nil, Acct: acct})
	assert.Equal(t, "youtube:4", src.Key)
	assert.Equal(t, "yt", src.Name, "a name the user chose stays")
	assert.Equal(t, youtubeHost, src.Host)
	assert.Equal(t, []sources.AlbumSort{sources.SortAdded}, src.Sorts)
	assert.False(t, src.InSearch)
	assert.True(t, src.PlaylistsOnly)
	assert.Equal(t, accounts.StatusUnchecked, src.Status)
	require.NoError(t, src.Err)
	assert.Same(t, yt, src.Browser, "the browser is the source itself, with no cache in front")
	assert.Same(t, yt, src.Searcher)
	assert.Same(t, yt, src.Art)
	assert.Same(t, yt, src.Lists)

	acct.Name = "youtube"
	missing := fmt.Errorf("find yt-dlp: %w", ytdlp.ErrNoYtdlp)

	down := youtubeSources([]youtube.Connection{{Source: nil, Err: missing, Acct: acct}})
	require.Len(t, down, 1)
	require.ErrorIs(t, down[0].Err, ytdlp.ErrNoYtdlp)
	assert.Equal(t, accounts.StatusOffline, down[0].Status)
	assert.Equal(t, "YouTube", down[0].Name, "the source named after its kind reads YouTube")
	assert.Equal(t, "YouTube", (&sourcesview.Source{Kind: down[0].Kind}).KindName())
	assert.Nil(t, down[0].Art)

	_, err := down[0].Browser.Albums(t.Context(), sources.AlbumQuery{})
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)

	signIn := youtubeSource(&youtube.Connection{Source: nil, Err: fmt.Errorf("connect yt: %w", sources.ErrSignIn), Acct: acct})
	assert.Equal(t, accounts.StatusSignIn, signIn.Status)
}

// TestYouTubeName covers the source named after its kind in any case reading YouTube, and a name
// the user chose staying as it is.
func TestYouTubeName(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"youtube": "YouTube", "YOUTUBE": "YouTube", "YouTube": "YouTube", "yt": "yt", "youtube-2": "youtube-2",
	} {
		assert.Equal(t, want, youtubeName(name), name)
	}
}

// TestYouTubeAdmin covers the adapter handing the YouTube dialogs the sources the TUI lists for
// what the manager adds, signs in to again and edits, and handing back the manager's failures.
func TestYouTubeAdmin(t *testing.T) {
	t.Parallel()

	admin := youtubeAdminOver(t, &googletest.Options{Channel: "nick"}, anyYtdlp)
	ctx := t.Context()

	anon, err := admin.AddYouTube(ctx)
	require.NoError(t, err)
	assert.Equal(t, "YouTube", anon.Name)
	assert.Equal(t, youtubeHost, anon.Host)
	assert.IsType(t, &youtube.Source{}, anon.Searcher)

	cookies, err := admin.AddYouTubeCookies(ctx, browsers.Cookies{Browser: "firefox", Profile: ""})
	require.NoError(t, err)
	assert.Equal(t, "YouTube-2", cookies.Name)

	edited, err := admin.EditYouTube(ctx, cookies.Key, "Tubes", youtube.Login{Cookies: nil, Google: false})
	require.NoError(t, err)
	assert.Equal(t, "Tubes", edited.Name)
	assert.Equal(t, cookies.Key, edited.Key)

	link, err := admin.StartYouTube(ctx, secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.NoError(t, err)

	google, err := admin.AddYouTubeGoogle(ctx, link, nil)
	require.NoError(t, err)
	assert.Equal(t, "YouTube-2", google.Name, "the second source took a name of its own")

	again, err := admin.StartYouTubeAgain(ctx, google.Key)
	require.NoError(t, err)

	relinked, err := admin.RelinkYouTube(ctx, google.Key, again)
	require.NoError(t, err)
	assert.Equal(t, google.Key, relinked.Key)

	link, err = admin.StartYouTube(ctx, secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.NoError(t, err)

	mine, err := admin.EditYouTubeGoogle(ctx, anon.Key, "Mine", link, nil)
	require.NoError(t, err)
	assert.Equal(t, "Mine", mine.Name)

	_, err = admin.EditYouTube(ctx, "youtube:99", "Ours", youtube.Login{Cookies: nil, Google: false})
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	missing := youtubeAdminOver(t, &googletest.Options{}, noYtdlp)

	src, err := missing.AddYouTube(ctx)
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)
	assert.Equal(t, Source{}, src)

	_, err = missing.AddYouTubeCookies(ctx, browsers.Cookies{Browser: "firefox", Profile: ""})
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)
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
