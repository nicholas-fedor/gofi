// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/sourcecli/mocks"
)

// errSecretsOpened is what the tests' secrets store returns, since no YouTube command without a
// Google account opens it.
var errSecretsOpened = errors.New("the secrets store was opened")

// answering returns a yt-dlp that answers its version without running anything.
//
// Parameters:
//   - t: the test.
//   - version: the version it answers.
//   - err: the failure it answers, or nil.
//
// Returns:
//   - *mocks.MockYtdlp: the yt-dlp.
func answering(t *testing.T, version string, err error) *mocks.MockYtdlp {
	t.Helper()

	runner := mocks.NewMockYtdlp(t)
	runner.EXPECT().Version(mock.Anything).Return(version, err)

	return runner
}

// describing returns a source builder whose source describes itself as described, or fails
// with err, and which checks the secrets store it is given.
//
// Parameters:
//   - t: the test.
//   - described: what Describe returns.
//   - err: what Describe fails with, or nil.
//   - check: checks the secrets store the source is built with.
//
// Returns:
//   - func(context.Context, secrets.Store, *accounts.Account) (YouTube, error): the builder.
func describing(
	t *testing.T, described string, err error, check func(creds secrets.Store),
) func(context.Context, secrets.Store, *accounts.Account) (YouTube, error) {
	t.Helper()

	return func(_ context.Context, creds secrets.Store, _ *accounts.Account) (YouTube, error) {
		check(creds)

		src := mocks.NewMockYouTube(t)
		src.EXPECT().Describe(mock.Anything).Return(described, err)

		return src, nil
	}
}

// youTubeOptions returns options whose yt-dlp is runner, whose YouTube sources describe
// themselves with yt-dlp 2026.08.19, and whose secrets store fails the test that opens it.
//
// Parameters:
//   - t: the test.
//   - ytdlp: the yt-dlp found, or nil for none.
//
// Returns:
//   - *Options: the options.
func youTubeOptions(t *testing.T, runner Ytdlp) *Options {
	t.Helper()

	return &Options{
		Secrets: func(context.Context) (secrets.Store, error) { return nil, errSecretsOpened },
		Ask:     answers(),
		HTTP:    nil,
		Ytdlp: func() (Ytdlp, error) {
			if runner == nil {
				return nil, ytdlp.ErrNoYtdlp
			}

			return runner, nil
		},
		YouTube: describing(t, "yt-dlp 2026.08.19", nil, func(creds secrets.Store) {
			assert.Nil(t, creds, "a source without a Google account gets no secrets store")
		}),
	}
}

// noAccount is a login with no account.
//
// Returns:
//   - *YouTubeLogin: the login.
func noAccount() *YouTubeLogin {
	return &YouTubeLogin{Cookies: "", Poll: 0, Wait: 0, Google: false}
}

// TestYouTubeLifecycle covers turning YouTube on, which checks yt-dlp and records a source with
// no credentials, then listing and testing it, and turning it off, which drops its videos from
// the saved queue. No step opens the secrets store.
func TestYouTubeLifecycle(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)
	opts := youTubeOptions(t, answering(t, "2026.08.19", nil))
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, AddYouTube(ctx, &out, sess, "", noAccount(), opts))
	assert.Equal(t, "Added YouTube, which plays YouTube through yt-dlp 2026.08.19. It shows in gofi from its next "+
		"start.\n", out.String())

	acct, err := accounts.Find(ctx, sess.Store, YouTubeName)
	require.NoError(t, err)
	assert.Equal(t, accounts.KindYouTube, acct.Kind)
	assert.Empty(t, acct.Fields)
	assert.True(t, acct.InSearch)

	out.Reset()
	require.NoError(t, List(ctx, &out, sess))
	assert.Regexp(t, `^YouTube +youtube +https://www\.youtube\.com`, out.String())

	out.Reset()
	require.NoError(t, Test(ctx, &out, sess, YouTubeName, opts))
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
	require.NoError(t, Remove(ctx, &out, sess, YouTubeName, opts))
	assert.Equal(t, "Removed YouTube.\n", out.String())

	loaded, err := resume.Load(ctx, sess.Store)
	require.NoError(t, err)
	assert.Equal(t, []playback.Item{local}, loaded.Items)

	_, err = accounts.Find(ctx, sess.Store, YouTubeName)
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

	login := &YouTubeLogin{Cookies: "Firefox:work", Poll: 0, Wait: 0, Google: false}
	require.NoError(t, AddYouTube(ctx, &out, sess, "yt", login, opts))
	assert.Equal(t, "Added yt, which plays YouTube through yt-dlp 2026.08.19 with cookies from Firefox. It shows in "+
		"gofi from its next start.\n", out.String())

	acct, err := accounts.Find(ctx, sess.Store, "yt")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "cookies", "browser": "firefox", "profile": "work"}, acct.Extra)
	assert.Empty(t, acct.Fields)

	out.Reset()
	require.NoError(t, Test(ctx, &out, sess, "yt", opts))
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

	err := AddYouTube(ctx, &out, sess, "", noAccount(), youTubeOptions(t, nil))
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)
	assert.Contains(t, err.Error(), "install yt-dlp")

	broken := errors.New("exit status 1")
	require.ErrorIs(t, AddYouTube(ctx, &out, sess, "", noAccount(), youTubeOptions(t, answering(t, "", broken))),
		broken)

	unchecked := youTubeOptions(t, nil)

	require.ErrorIs(t, AddYouTube(ctx, &out, sess, "Local", noAccount(), unchecked), accounts.ErrReservedName)
	require.ErrorIs(t, AddYouTube(ctx, &out, sess, "bad name", noAccount(), unchecked), accounts.ErrBadName)

	both := &YouTubeLogin{Cookies: "netscape", Poll: 0, Wait: 0, Google: true}
	require.ErrorIs(t, AddYouTube(ctx, &out, sess, "", both, unchecked), browsers.ErrUnknown,
		"the browser is checked before the Google sign-in starts")

	browser := &YouTubeLogin{Cookies: "netscape", Poll: 0, Wait: 0, Google: false}
	require.ErrorIs(t, AddYouTube(ctx, &out, sess, "", browser, unchecked), browsers.ErrUnknown)

	profile := &YouTubeLogin{Cookies: "firefox:--exec", Poll: 0, Wait: 0, Google: false}
	require.ErrorIs(t, AddYouTube(ctx, &out, sess, "", profile, unchecked), browsers.ErrBadProfile)

	all, err := accounts.List(ctx, sess.Store)
	require.NoError(t, err)
	assert.Empty(t, all)

	working := youTubeOptions(t, answering(t, "2026.08.19", nil))
	require.NoError(t, AddYouTube(ctx, &out, sess, "yt", noAccount(), working))
	require.ErrorIs(t, AddYouTube(ctx, &out, sess, "yt", noAccount(), unchecked), accounts.ErrExists)
}

// TestTestYouTubeFails covers testing a YouTube source whose yt-dlp is gone.
func TestTestYouTubeFails(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)

	var out bytes.Buffer

	require.NoError(t, AddYouTube(t.Context(), &out, sess, "", noAccount(), youTubeOptions(t, answering(t, "1", nil))))

	gone := youTubeOptions(t, nil)
	gone.YouTube = func(context.Context, secrets.Store, *accounts.Account) (YouTube, error) {
		return nil, ytdlp.ErrNoYtdlp
	}

	require.ErrorIs(t, Test(t.Context(), &out, sess, YouTubeName, gone), ytdlp.ErrNoYtdlp)
}

// TestFindYtdlpMissing covers looking for yt-dlp on a PATH without it, also when the source
// test builds a source.
func TestFindYtdlpMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := FindYtdlp()
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)

	acct := accounts.Account{ID: 1, Kind: accounts.KindYouTube, Name: "yt"}

	_, err = ConnectYouTube(nil)(t.Context(), nil, &acct)
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)
	assert.Contains(t, err.Error(), "install yt-dlp")
}
