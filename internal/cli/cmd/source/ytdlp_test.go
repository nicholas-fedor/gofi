// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	sourceflags "github.com/nicholas-fedor/gofi/internal/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/playback/resume/resumetest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
)

// TestYouTubeLifecycle covers turning YouTube on, which reports yt-dlp and records a source with no
// credentials, listing and testing the source, and turning YouTube off, which drops its videos from
// the saved queue. No step opens the secrets store.
func TestYouTubeLifecycle(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)
	opts := youTubeOptions(t, installed(t))
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addYouTube(ctx, &out, sess, "", noAccount(), opts))
	assert.Equal(t, "Added YouTube (no account, yt-dlp 2026.08.19). It shows in gofi from its next start.\n",
		out.String())

	acct, err := accounts.Find(ctx, sess.Store, "YouTube")
	require.NoError(t, err)
	assert.Equal(t, accounts.KindYouTube, acct.Kind)
	assert.Empty(t, acct.Fields)
	assert.True(t, acct.InSearch)

	out.Reset()
	require.NoError(t, listSources(ctx, &out, sess))
	assert.Regexp(t, `^YouTube +youtube +https://www\.youtube\.com`, out.String())

	out.Reset()
	require.NoError(t, testAccount(ctx, &out, sess, "YouTube", opts))
	assert.Equal(t, "YouTube works (yt-dlp 2026.08.19).\n", out.String())

	local := queue.Item{Source: "local", Ref: "/music/a.flac", Title: "a"}
	queued := queue.Saved{
		Items:   []queue.Item{{Source: acct.Key(), Ref: "dQw4w9WgXcQ", Title: "b"}, local},
		Order:   []int{0, 1},
		Current: 1,
		Volume:  1,
	}
	resumetest.Save(t, sess.Store, &queued)

	out.Reset()
	require.NoError(t, removeSource(ctx, &out, sess, "YouTube", opts))
	assert.Equal(t, "Removed YouTube.\n", out.String())

	loaded, err := resume.LoadFrom(sess.Store)(ctx)
	require.NoError(t, err)
	assert.Equal(t, []queue.Item{local}, loaded.Items)

	_, err = accounts.Find(ctx, sess.Store, "YouTube")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestAddYouTubeCookies covers turning YouTube on with a browser's cookies. The database keeps
// the browser and the profile, and the add does not open the secrets store.
func TestAddYouTubeCookies(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)
	opts := youTubeOptions(t, installed(t))
	ctx := t.Context()

	var out bytes.Buffer

	login := sourceflags.AddFlags{Cookies: "Firefox:work"}
	require.NoError(t, addYouTube(ctx, &out, sess, "yt", login, opts))
	assert.Equal(t, "Added yt (cookies from Firefox (work), yt-dlp 2026.08.19). It shows in gofi from its next "+
		"start.\n", out.String())

	acct, err := accounts.Find(ctx, sess.Store, "yt")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "cookies", "browser": "firefox", "profile": "work"}, acct.Extra)
	assert.Empty(t, acct.Fields)

	out.Reset()
	require.NoError(t, testAccount(ctx, &out, sess, "yt", opts))
}

// TestAddYouTubeWithoutYtdlp covers turning YouTube on without yt-dlp. A source without cookies is
// added, and the report says that there is no yt-dlp. An edit that turns cookies on says to install
// it, and changes nothing.
func TestAddYouTubeWithoutYtdlp(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)
	opts := youTubeOptions(t, ytdlptest.Missing())
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addYouTube(ctx, &out, sess, "", noAccount(), opts))
	assert.Equal(t, "Added YouTube (no account, no yt-dlp). It shows in gofi from its next start.\n", out.String())

	err := editSource(ctx, &out, sess, "YouTube", &edit{Cookies: "firefox"}, opts)
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)
	assert.Contains(t, err.Error(), "edit YouTube: read browser cookies: yt-dlp is not installed")
	assert.Contains(t, err.Error(), "(install yt-dlp, then try again)")

	acct, err := accounts.Find(ctx, sess.Store, "YouTube")
	require.NoError(t, err)
	assert.NotContains(t, acct.Extra, "browser")
}

// TestAddYouTubeRefuses covers turning YouTube on:
//   - with a browser's cookies and no yt-dlp.
//   - with a browser's cookies and a yt-dlp that does not run.
//   - under a name no source may take.
//   - twice under one name.
//   - with both ways to access the account.
//   - with a browser yt-dlp does not support, or a profile that would read as an option.
//
// None leaves a source behind.
func TestAddYouTubeRefuses(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)
	ctx := t.Context()

	var out bytes.Buffer

	cookies := sourceflags.AddFlags{Cookies: "firefox"}

	err := addYouTube(ctx, &out, sess, "", cookies, youTubeOptions(t, ytdlptest.Missing()))
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)
	assert.Contains(t, err.Error(), "install yt-dlp")

	broken := ytdlptest.New(t, ytdlptest.Rule{Stderr: "Traceback (most recent call last):\n", Exit: 1}).Runner()
	require.ErrorIs(t, addYouTube(ctx, &out, sess, "", cookies, youTubeOptions(t, broken)), ytdlp.ErrFailed)

	ready := youTubeOptions(t, installed(t))

	require.ErrorIs(t, addYouTube(ctx, &out, sess, "Local", noAccount(), ready), accounts.ErrReservedName)
	require.ErrorIs(t, addYouTube(ctx, &out, sess, "bad name", noAccount(), ready), accounts.ErrBadName)

	both := sourceflags.AddFlags{Cookies: "netscape", Google: true}
	require.ErrorIs(t, addYouTube(ctx, &out, sess, "", both, ready), browsers.ErrUnknown,
		"the browser is checked before the Google sign-in starts")

	browser := sourceflags.AddFlags{Cookies: "netscape"}
	require.ErrorIs(t, addYouTube(ctx, &out, sess, "", browser, ready), browsers.ErrUnknown)

	profile := sourceflags.AddFlags{Cookies: "firefox:--exec"}
	require.ErrorIs(t, addYouTube(ctx, &out, sess, "", profile, ready), browsers.ErrBadProfile)

	all, err := accounts.List(ctx, sess.Store)
	require.NoError(t, err)
	assert.Empty(t, all)

	working := youTubeOptions(t, installed(t))
	require.NoError(t, addYouTube(ctx, &out, sess, "yt", noAccount(), working))
	require.ErrorIs(t, addYouTube(ctx, &out, sess, "yt", noAccount(), ready), accounts.ErrExists)
}

// TestAddYouTubeDefaultName covers the name a YouTube source gets when the user names none. That is
// the kind's own and then a free variant of it once a source has it, so turning YouTube on twice
// adds a second source.
func TestAddYouTubeDefaultName(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)
	opts := youTubeOptions(t, installed(t))
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addYouTube(ctx, &out, sess, "", noAccount(), opts))
	require.NoError(t, addYouTube(ctx, &out, sess, "", noAccount(), opts))
	assert.Contains(t, out.String(), "Added YouTube-2 (no account, yt-dlp 2026.08.19).")

	_, err := accounts.Find(ctx, sess.Store, "YouTube-2")
	require.NoError(t, err)
}

// errSecretsOpened is what the tests' secrets store returns, since no YouTube command without a
// Google account opens it.
var errSecretsOpened = errors.New("the secrets store was opened")

// checkedKind is the YouTube kind with its check replaced, which lets a test check a source without
// running yt-dlp.
type checkedKind struct {
	accounts.Kind

	// check replaces the kind's check, with the secrets store the check is given.
	check func(creds secrets.Store) (signin.Result, error)
}

// Check checks the source as the test's check does.
//
// Parameters:
//   - creds: the secrets store the check is given.
//
// Returns:
//   - signin.Result: what the test's check found.
//   - error: what the test's check fails with.
func (k checkedKind) Check(
	_ context.Context, _ *accounts.Account, _ map[string]secrets.Secret, creds secrets.Store, _ *http.Client,
) (signin.Result, error) {
	return k.check(creds)
}

// installed returns a yt-dlp 2026.08.19 that runs.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *ytdlp.Runner: its runner.
func installed(t *testing.T) *ytdlp.Runner {
	t.Helper()

	return ytdlptest.New(t, ytdlptest.Rule{Match: "--version", Stdout: "2026.08.19\n"}).Runner()
}

// describing returns base with a check of its own. The check summarizes the source as summary, or
// fails with err, and checks the secrets store it is given.
//
// Parameters:
//   - base: the YouTube kind the sign-ins go through.
//   - summary: what the check summarizes.
//   - err: what the check fails with, or nil.
//   - check: checks the secrets store the check is given.
//
// Returns:
//   - accounts.Kind: the kind.
func describing(base accounts.Kind, summary string, err error, check func(creds secrets.Store)) accounts.Kind {
	return checkedKind{Kind: base, check: func(creds secrets.Store) (signin.Result, error) {
		check(creds)

		if err != nil {
			return signin.Result{}, err
		}

		return signin.Result{Summary: summary}, nil
	}}
}

// youTubeOptions returns options whose YouTube sources run yt-dlp through runner.
//
// The sources check as yt-dlp 2026.08.19, whatever runner finds, and their secrets store fails the test
// that opens it.
//
// Parameters:
//   - t: the test.
//   - runner: runs yt-dlp.
//
// Returns:
//   - *options: the options.
func youTubeOptions(t *testing.T, runner *ytdlp.Runner) *options {
	t.Helper()

	return &options{
		Secrets: func(context.Context) (secrets.Store, error) { return nil, errSecretsOpened },
		Ask:     answers(),
		HTTP:    httpx.NewClient(),
		Kinds: map[string]accounts.Kind{
			accounts.KindYouTube: describing(youtube.Kind{Ytdlp: runner}, "yt-dlp 2026.08.19", nil,
				func(creds secrets.Store) {
					assert.Nil(t, creds, "a source without a Google account gets no secrets store")
				}),
		},
	}
}

// noAccount returns the flags of a source with no account.
//
// Returns:
//   - sourceflags.AddFlags: the flags.
func noAccount() sourceflags.AddFlags {
	return sourceflags.AddFlags{}
}
