// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package status

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
)

// TestFailed covers the failures the dialogs name in their own words, by the sign-in category a
// source's failure falls in. The edits the sources refused are among them. The others show as their
// error says, with its first letter in capitals.
func TestFailed(t *testing.T) {
	t.Parallel()

	// tests lists each failure with its status line.
	tests := []struct {
		err  error
		want string
	}{
		{err: fmt.Errorf("log in: %w", signin.Failure("refused", signin.ErrRefused)), want: wrongLoginCopy},
		{err: fmt.Errorf("remove x: %w", secrets.ErrNotOpen), want: noSecretsCopy},
		{err: secrets.ErrUnavailable, want: noSecretsCopy},
		{err: fmt.Errorf("open secrets: %w", secrets.ErrLocked), want: "The secrets file is locked"},
		{err: fmt.Errorf("use secrets file: %w", secrets.ErrPassphraseMismatch), want: "The passphrases do not match"},
		{err: fmt.Errorf("use secrets file: %w", secretstest.WrongPassphrase(t)), want: "Wrong passphrase"},
		{err: errors.New("élan vital"), want: "Élan vital"},
		{err: fmt.Errorf("%w: Den", accounts.ErrExists), want: NameTakenCopy},
		{err: accounts.ErrBadName, want: badNameCopy},
		{err: accounts.ErrReservedName, want: reservedNameCopy},
		{err: fmt.Errorf("edit: %w", accounts.ErrBadURL), want: badURLCopy},
		{err: signin.Failure("no user", signin.ErrNoUser), want: "Enter the username"},
		{err: signin.Failure("user given", signin.ErrUserNotTaken), want: keyNoUserCopy},
		{err: fmt.Errorf("link: %w", signin.Failure("expired", signin.ErrCodeExpired)), want: CodeExpiredCopy},
		{err: signin.Failure("off", signin.ErrMethodOff), want: quickConnectOffCopy},
	}

	for _, tt := range tests {
		assert.Equal(t, form.Status{Text: tt.want, Tone: form.ToneFailed}, Failed(tt.err), "%v", tt.err)
	}
}

// TestHardToRead covers the status line of a theme with one pair and with several pairs below
// the contrast policy.
func TestHardToRead(t *testing.T) {
	t.Parallel()

	assert.Equal(t, form.Status{Text: "Hard to read · 1 pair below the contrast policy", Tone: form.ToneFailed},
		HardToRead(1))
	assert.Equal(t, form.Status{Text: "Hard to read · 3 pairs below the contrast policy", Tone: form.ToneFailed},
		HardToRead(3))
}
