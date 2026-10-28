// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package status

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestFailed covers the failures the dialogs name in their own words, by the sign-in category a
// source's failure falls in, the edits the sources refused among them, and the others shown as their error says with its first letter in
// capitals.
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
		{err: fmt.Errorf("use secrets file: %w", secrets.ErrWrongPassphrase), want: "Wrong passphrase"},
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
