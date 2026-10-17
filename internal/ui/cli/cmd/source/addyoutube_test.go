// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
)

// TestYouTubeLifecycle covers turning YouTube on, which checks yt-dlp and records a source with
// no credentials, then listing and testing it, and turning it off, which drops its videos from
// the saved queue. No step opens the secrets store.
func TestYouTubeLifecycle(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)
	opts := youTubeOptions(t, answering(t, "2026.08.19", nil))
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addYouTube(ctx, &out, sess, "", noAccount(), opts))
	assert.Equal(t, "Added YouTube, which plays YouTube through yt-dlp 2026.08.19. It shows in gofi from its next "+
		"start.\n", out.String())

	acct, err := accounts.Find(ctx, sess.Store, youTubeName)
	require.NoError(t, err)
	assert.Equal(t, accounts.KindYouTube, acct.Kind)
	assert.Empty(t, acct.Fields)
	assert.True(t, acct.InSearch)

	out.Reset()
	require.NoError(t, listSources(ctx, &out, sess))
	assert.Regexp(t, `^YouTube +youtube +https://www\.youtube\.com`, out.String())

	out.Reset()
	require.NoError(t, testAccount(ctx, &out, sess, youTubeName, opts))
	assert.Equal(t, "YouTube works (yt-dlp 2026.08.19).\n", out.String())

	local := playback.Item{Source: "local", Ref: "/music/a.flac", Title: "a"}
	queued := playback.Saved{
		Items:   []playback.Item{{Source: acct.Key(), Ref: "dQw4w9WgXcQ", Title: "b"}, local},
		Order:   []int{0, 1},
		Current: 1,
		Volume:  1,
	}
	require.NoError(t, resume.Save(ctx, sess.Store, &queued))

	out.Reset()
	require.NoError(t, removeSource(ctx, &out, sess, youTubeName, opts))
	assert.Equal(t, "Removed YouTube.\n", out.String())

	loaded, err := resume.Load(ctx, sess.Store)
	require.NoError(t, err)
	assert.Equal(t, []playback.Item{local}, loaded.Items)

	_, err = accounts.Find(ctx, sess.Store, youTubeName)
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestAddYouTubeCookies covers turning YouTube on with a browser's cookies: the database keeps
// the browser and the profile, and the secrets store is never opened.
func TestAddYouTubeCookies(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)
	opts := youTubeOptions(t, answering(t, "2026.08.19", nil))
	ctx := t.Context()

	var out bytes.Buffer

	login := &youTubeLogin{Cookies: "Firefox:work", Poll: 0, Wait: 0, Google: false}
	require.NoError(t, addYouTube(ctx, &out, sess, "yt", login, opts))
	assert.Equal(t, "Added yt, which plays YouTube through yt-dlp 2026.08.19 with cookies from Firefox. It shows in "+
		"gofi from its next start.\n", out.String())

	acct, err := accounts.Find(ctx, sess.Store, "yt")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "cookies", "browser": "firefox", "profile": "work"}, acct.Extra)
	assert.Empty(t, acct.Fields)

	out.Reset()
	require.NoError(t, testAccount(ctx, &out, sess, "yt", opts))
}

// TestAddYouTubeRefuses covers turning YouTube on without yt-dlp, with a yt-dlp that does not
// run, under a name no source may take, twice under one name, with both ways to reach the
// account, and with a browser yt-dlp does not support or a profile that would read as an
// option. None leaves a source behind.
func TestAddYouTubeRefuses(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)
	ctx := t.Context()

	var out bytes.Buffer

	err := addYouTube(ctx, &out, sess, "", noAccount(), youTubeOptions(t, nil))
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)
	assert.Contains(t, err.Error(), "install yt-dlp")

	broken := errors.New("exit status 1")
	require.ErrorIs(t, addYouTube(ctx, &out, sess, "", noAccount(), youTubeOptions(t, answering(t, "", broken))),
		broken)

	unchecked := youTubeOptions(t, nil)

	require.ErrorIs(t, addYouTube(ctx, &out, sess, "Local", noAccount(), unchecked), accounts.ErrReservedName)
	require.ErrorIs(t, addYouTube(ctx, &out, sess, "bad name", noAccount(), unchecked), accounts.ErrBadName)

	both := &youTubeLogin{Cookies: "netscape", Poll: 0, Wait: 0, Google: true}
	require.ErrorIs(t, addYouTube(ctx, &out, sess, "", both, unchecked), browsers.ErrUnknown,
		"the browser is checked before the Google sign-in starts")

	browser := &youTubeLogin{Cookies: "netscape", Poll: 0, Wait: 0, Google: false}
	require.ErrorIs(t, addYouTube(ctx, &out, sess, "", browser, unchecked), browsers.ErrUnknown)

	profile := &youTubeLogin{Cookies: "firefox:--exec", Poll: 0, Wait: 0, Google: false}
	require.ErrorIs(t, addYouTube(ctx, &out, sess, "", profile, unchecked), browsers.ErrBadProfile)

	all, err := accounts.List(ctx, sess.Store)
	require.NoError(t, err)
	assert.Empty(t, all)

	working := youTubeOptions(t, answering(t, "2026.08.19", nil))
	require.NoError(t, addYouTube(ctx, &out, sess, "yt", noAccount(), working))
	require.ErrorIs(t, addYouTube(ctx, &out, sess, "yt", noAccount(), unchecked), accounts.ErrExists)
}
