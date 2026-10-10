// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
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

// addYouTube records a YouTube account in a fresh session, beside a Subsonic one, as gofi
// source add youtube does.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *session.Session: the session.
func addYouTube(t *testing.T) *session.Session {
	t.Helper()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	for _, acct := range []accounts.Account{
		{Kind: accounts.KindYouTube, Name: "youtube", URL: youtube.Home, InSearch: true},
	} {
		_, err = accounts.Add(t.Context(), sess.Store, nil, &acct, nil)
		require.NoError(t, err)
	}

	return sess
}

// TestRegisterYouTubeWithoutYtdlp covers starting with a YouTube account where yt-dlp is not
// installed: the source is listed, offline, with the reason, registers nothing, and no source
// plays links. The PATH holds nothing, so no real program runs.
func TestRegisterYouTubeWithoutYtdlp(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	sess := addYouTube(t)
	registry := sources.NewRegistry()
	log := zerolog.Nop()

	set := registerYouTube(t.Context(), sess.Store, registry, &log)
	found, paste := set.list, set.paste
	require.Len(t, found, 1)
	assert.Nil(t, paste)

	src := found[0]
	require.ErrorIs(t, src.Err, youtube.ErrNoYtdlp)
	assert.Equal(t, StatusOffline, src.Status)
	assert.Equal(t, "YouTube", src.Name, "the source named after its kind reads YouTube")
	assert.Equal(t, "YouTube", kindCopy(src.Kind))

	_, err := src.Browser.Albums(t.Context(), sources.AlbumQuery{})
	require.ErrorIs(t, err, youtube.ErrNoYtdlp)

	_, err = registry.Open(t.Context(), &playback.Item{Source: src.Key, Ref: "dQw4w9WgXcQ"})
	require.ErrorIs(t, err, sources.ErrUnknownSource)
}

// TestRegisterYouTubeNone covers starting with no YouTube account, which lists and registers
// nothing.
func TestRegisterYouTubeNone(t *testing.T) {
	t.Parallel()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	log := zerolog.Nop()

	_, set := newRegistry(t.Context(), sess.Store, nil, nil, &log)
	found, paste := set.list, set.paste
	assert.Empty(t, found)
	assert.Nil(t, paste)
}

// TestRegisterRemoteSkipsYouTube covers a YouTube account beside no server: the servers'
// registration leaves it out and never opens the secrets store, which here is a secrets file
// that does not exist.
func TestRegisterRemoteSkipsYouTube(t *testing.T) {
	t.Parallel()

	sess := addYouTube(t)

	_, err := sess.Settings.Set(t.Context(), secretsBackendKey, []string{secrets.BackendFile})
	require.NoError(t, err)

	log := zerolog.Nop()

	conns, creds := registerRemote(t.Context(), sess, sources.NewRegistry(), &log)
	assert.Nil(t, conns)
	assert.Nil(t, creds)
}

// TestYouTubeSource covers the source the TUI lists for a YouTube account: it keeps the name the
// user chose, browses, searches and fetches its art itself, lists albums in one order only, and
// names its host.
func TestYouTubeSource(t *testing.T) {
	t.Parallel()

	acct := accounts.Account{ID: 4, Kind: accounts.KindYouTube, Name: "yt", URL: youtube.Home, InSearch: false}

	src := youtubeSource(&acct, nil, nil)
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

	lib := storeLibrary{db: nil, paste: fakeLinker{err: nil, tracks: tracks, start: 1}}

	items, start, err := lib.Links(t.Context(), []string{"https://a", "https://b"})
	require.NoError(t, err)
	assert.Equal(t, 1, start)
	require.Len(t, items, 4)
	assert.Equal(t, tracks[0].Item(), items[0])
	assert.Equal(t, "Hw7-lights0", items[3].Ref)

	_, _, err = storeLibrary{db: nil, paste: nil}.Links(t.Context(), []string{"https://a"})
	require.ErrorIs(t, err, errNoLinks)

	broken := errors.New("not a YouTube link")

	_, _, err = storeLibrary{db: nil, paste: fakeLinker{err: broken}}.Links(t.Context(), []string{"https://a"})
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

	require.NoError(t, f.admin.Remove(t.Context(), remote.Key(&added)))

	_, err = accounts.Find(t.Context(), f.db, "youtube")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}
