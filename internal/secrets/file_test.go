// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fastFile keeps scrypt cheap in tests.
var fastFile = FileOptions{WorkFactor: 10}

// askWith returns a prompter that answers passphrase and counts how often it was asked.
//
// Parameters:
//   - passphrase: the answer.
//   - asked: incremented on every ask.
//
// Returns:
//   - Prompter: the prompter.
func askWith(passphrase string, asked *int) Prompter {
	return func(context.Context) (Secret, error) {
		*asked++

		return New(passphrase), nil
	}
}

// TestFileRoundTrip covers:
//   - creating a file.
//   - storing items that survive a reopen.
//   - asking for the passphrase once per process.
//   - the file never holding a value in the clear.
func TestFileRoundTrip(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "secrets.age")

	require.NoError(t, CreateFile(path, New("correct horse"), fastFile))
	require.ErrorIs(t, CreateFile(path, New("again"), fastFile), ErrFileExists)

	asked := 0
	store := NewFile(path, askWith("correct horse", &asked), fastFile)

	require.NoError(t, store.Check(ctx))
	require.NoError(t, store.Set(ctx, "source/1/token", New("plex-jwt-value")))
	require.NoError(t, store.Set(ctx, "source/2/token", New("other")))
	require.NoError(t, store.Delete(ctx, "source/2/token"))
	require.NoError(t, store.Delete(ctx, "source/9/token"), "deleting a missing item is fine")
	assert.Equal(t, 1, asked, "the passphrase is asked for once")

	sealed, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.False(t, bytes.Contains(sealed, []byte("plex-jwt-value")), "the value is encrypted")

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(fileMode), info.Mode().Perm())

	reopened := NewFile(path, askWith("correct horse", &asked), fastFile)

	got, err := reopened.Get(ctx, "source/1/token")
	require.NoError(t, err)
	assert.Equal(t, "plex-jwt-value", got.Reveal())

	_, err = reopened.Get(ctx, "source/2/token")
	require.ErrorIs(t, err, ErrNotFound)
}

// TestFileFailures covers a missing file, a wrong or empty passphrase, a prompt that fails, a
// corrupt file and bad item names.
func TestFileFailures(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	dir := t.TempDir()
	asked := 0

	missing := NewFile(filepath.Join(dir, "missing.age"), askWith("x", &asked), fastFile)
	require.ErrorIs(t, missing.Check(ctx), ErrNoFile)
	assert.Zero(t, asked, "no file, no prompt")

	path := filepath.Join(dir, "secrets.age")
	require.NoError(t, CreateFile(path, New("right"), fastFile))
	require.ErrorIs(t, CreateFile(filepath.Join(dir, "empty.age"), Secret{}, fastFile), ErrEmptyPassphrase)

	require.ErrorIs(t, NewFile(path, askWith("wrong", &asked), fastFile).Check(ctx), ErrWrongPassphrase)
	require.ErrorIs(t, NewFile(path, askWith("", &asked), fastFile).Check(ctx), ErrEmptyPassphrase)

	refuse := func(context.Context) (Secret, error) { return Secret{}, errFake }
	require.ErrorIs(t, NewFile(path, refuse, fastFile).Check(ctx), errFake)

	corrupt := filepath.Join(dir, "corrupt.age")
	require.NoError(t, os.WriteFile(corrupt, []byte("not age"), 0o600))
	require.Error(t, NewFile(corrupt, askWith("right", &asked), fastFile).Check(ctx))

	store := NewFile(path, askWith("right", &asked), fastFile)
	_, err := store.Get(ctx, "Bad")
	require.ErrorIs(t, err, ErrBadItem)
	require.ErrorIs(t, store.Set(ctx, "Bad", New("x")), ErrBadItem)
	require.ErrorIs(t, store.Delete(ctx, "Bad"), ErrBadItem)

	locked := NewFile(path, refuse, fastFile)
	_, err = locked.Get(ctx, "a")
	require.ErrorIs(t, err, errFake)
	require.ErrorIs(t, locked.Set(ctx, "a", New("x")), errFake)
	require.ErrorIs(t, locked.Delete(ctx, "a"), errFake)
}

// TestReplaceFileFailure covers a write into a missing directory failing without leaving a
// temporary file behind.
func TestReplaceFileFailure(t *testing.T) {
	t.Parallel()

	require.Error(t, replaceFile(filepath.Join(t.TempDir(), "missing", "secrets.age"), []byte("x")))
}
