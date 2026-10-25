// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/source/mocks"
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
//   - *options: the options.
func youTubeOptions(t *testing.T, runner Ytdlp) *options {
	t.Helper()

	return &options{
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
//   - *youTubeLogin: the login.
func noAccount() *youTubeLogin {
	return &youTubeLogin{Cookies: "", Poll: 0, Wait: 0, Google: false}
}

// TestFindYtdlpMissing covers looking for yt-dlp on a PATH without it, also when the source
// test builds a source.
func TestFindYtdlpMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := findYtdlp()
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)

	acct := accounts.Account{ID: 1, Kind: accounts.KindYouTube, Name: "yt"}

	_, err = connectYouTube(nil, youtube.Endpoints{})(t.Context(), nil, &acct)
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)
	assert.Contains(t, err.Error(), "install yt-dlp")
}
