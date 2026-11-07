// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	"github.com/nicholas-fedor/gofi/internal/cli/cmd/source/steps"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// addRefused names the manager's refusal of an add before anything is asked. A name no source may
// take, or one another source has, fails as it is. A kind that is not ready fails as its sign-in's
// failures do, so a missing yt-dlp says to install it.
//
// Parameters:
//   - add: the kind's addition, whose failed names the refusal.
//   - name: the source's name.
//   - err: the refusal.
//
// Returns:
//   - error: the refusal, wrapped as it reads.
func addRefused(add *addition, name string, err error) error {
	switch {
	case errors.Is(err, accounts.ErrBadName), errors.Is(err, accounts.ErrReservedName),
		errors.Is(err, accounts.ErrExists), errors.Is(err, manager.ErrUnknownKind):
		return err
	default:
		return add.failed(name, "", err)
	}
}

// addFailed names the failure of a sign-in as a failure to add the source.
//
// Parameters:
//   - name: the source's name.
//   - _: the method, which every failure reads alike for.
//   - err: the failure.
//
// Returns:
//   - error: the failure, wrapped with the name.
func addFailed(name, _ string, err error) error {
	return fmt.Errorf("add %s: %w", name, err)
}

// keptFailure names the failure of a sign-in again as it is.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - error: err.
func keptFailure(err error) error {
	return err
}

// logInAgainFailed names the failure of a server's sign-in again as a failure to log in.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - error: the failure, wrapped.
func logInAgainFailed(err error) error {
	return fmt.Errorf("log in: %w", err)
}

// googleAgainFailed names the failure of a YouTube source's sign-in again as a sign-in to Google.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - error: the failure, wrapped.
func googleAgainFailed(err error) error {
	return fmt.Errorf("sign in to Google: %w", err)
}

// soundCloudAgainFailed names the failure of a SoundCloud source's sign-in again as a sign-in to
// SoundCloud.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - error: the failure, wrapped.
func soundCloudAgainFailed(err error) error {
	return fmt.Errorf("sign in to SoundCloud: %w", err)
}

// logInFailed names the failure of a sign-in as a failure to log in to the server.
//
// Parameters:
//   - name: the source's name.
//   - _: the method, which every failure reads alike for.
//   - err: the failure.
//
// Returns:
//   - error: the failure, wrapped with the name.
func logInFailed(name, _ string, err error) error {
	return fmt.Errorf("log in to %s: %w", name, err)
}

// plexFailed names the failure of a Plex sign-in, saying how to name the server for an account
// with several.
//
// Parameters:
//   - name: the source's name.
//   - _: the method, which every Plex failure reads alike for.
//   - err: the failure.
//
// Returns:
//   - error: the failure, wrapped with the name.
func plexFailed(name, _ string, err error) error {
	if errors.Is(err, signin.ErrSeveralChoices) {
		return fmt.Errorf("add %s: %w (name one with --server)", name, err)
	}

	return fmt.Errorf("add %s: %w", name, err)
}

// youTubeFailed names the failure of a YouTube sign-in. A missing yt-dlp says to install it. A
// Google sign-in's failure reads as a sign-in to Google. A Google sign-in the user did not approve
// in time, or one the terminal cannot take, fails as it is. Any other failure is named with the
// source's name.
//
// Parameters:
//   - name: the source's name.
//   - method: the sign-in method.
//   - err: the failure.
//
// Returns:
//   - error: the failure, wrapped.
func youTubeFailed(name, method string, err error) error {
	switch {
	case errors.Is(err, toolchain.ErrNoYtdlp):
		return fmt.Errorf("add %s: %w (install yt-dlp, then try again)", name, err)
	case method != signin.MethodGoogle:
		return fmt.Errorf("add %s: %w", name, err)
	case errors.Is(err, steps.ErrNotApproved), errors.Is(err, signin.ErrNeedsUser):
		return err
	default:
		return fmt.Errorf("sign in to Google: %w", err)
	}
}
