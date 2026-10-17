// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestFailedStatus covers the failures the flows name in their own words, the edits the
// sources refused among them, and the others shown as their error says with its first letter in
// capitals.
func TestFailedStatus(t *testing.T) {
	t.Parallel()

	// tests lists each failure with its status line.
	tests := []struct {
		err  error
		want string
	}{
		{err: fmt.Errorf("log in: %w", subsonic.ErrBadCredentials), want: wrongLoginCopy},
		{err: subsonic.ErrBadURL, want: badURLCopy},
		{err: fmt.Errorf("remove x: %w", errNoSecrets), want: noSecretsCopy},
		{err: secrets.ErrUnavailable, want: noSecretsCopy},
		{err: fmt.Errorf("open secrets: %w", errSecretsLocked), want: "The secrets file is locked"},
		{err: fmt.Errorf("use secrets file: %w", session.ErrPassphraseMismatch), want: "The passphrases do not match"},
		{err: fmt.Errorf("use secrets file: %w", secrets.ErrWrongPassphrase), want: "Wrong passphrase"},
		{err: errors.New("élan vital"), want: "Élan vital"},
		{err: fmt.Errorf("%w: Den", accounts.ErrExists), want: nameTakenCopy},
		{err: accounts.ErrBadName, want: badNameCopy},
		{err: accounts.ErrReservedName, want: reservedNameCopy},
		{err: fmt.Errorf("edit: %w", accounts.ErrBadURL), want: badURLCopy},
		{err: subsonic.ErrNoUser, want: "Enter the username"},
		{err: subsonic.ErrKeyHasNoUser, want: keyNoUserCopy},
	}

	for _, tt := range tests {
		assert.Equal(t, form.Status{Text: tt.want, Tone: form.ToneFailed}, failedStatus(tt.err), "%v", tt.err)
	}

	assert.Empty(t, capitalized(""))
}
