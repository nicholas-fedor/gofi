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

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// fastFile uses a low work factor for scrypt, which makes the tests quick.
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
//   - storing several items in one write, and deleting several, with both in effect after a reopen.
//   - asking for the passphrase once per process.
//   - the file never holding a value in the clear.
func TestFileRoundTrip(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "secrets.age")

	require.NoError(t, createFile(path, New("correct horse"), fastFile))
	require.ErrorIs(t, createFile(path, New("again"), fastFile), ErrFileExists)

	asked := 0
	store := newFile(path, askWith("correct horse", &asked), fastFile)

	require.NoError(t, store.Check(ctx))
	require.NoError(t, store.Set(ctx, map[string]Secret{
		"source/1/token": New("plex-jwt-value"), "source/2/token": New("other"), "source/2/salt": New("salt"),
	}))
	require.NoError(t, store.Delete(ctx, "source/2/token", "source/2/salt"))
	require.NoError(t, store.Delete(ctx, "source/9/token"), "deleting a missing item is fine")
	require.NoError(t, store.Set(ctx, nil), "storing nothing is fine")
	require.NoError(t, store.Delete(ctx), "deleting nothing is fine")
	assert.Equal(t, 1, asked, "the passphrase is asked for once")

	sealed, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.False(t, bytes.Contains(sealed, []byte("plex-jwt-value")), "the value is encrypted")

	info, err := os.Stat(path)
	require.NoError(t, err)
	dirstest.AssertMode(t, fileMode, info)

	reopened := newFile(path, askWith("correct horse", &asked), fastFile)

	got, err := reopened.Get(ctx, "source/1/token")
	require.NoError(t, err)
	assert.Equal(t, "plex-jwt-value", got.Reveal())

	for _, item := range []string{"source/2/token", "source/2/salt"} {
		_, err = reopened.Get(ctx, item)
		require.ErrorIs(t, err, ErrNotFound, item)
	}
}

// TestFileFailures covers a missing file, a wrong or empty passphrase, a prompt that fails, a
// corrupt file, and bad item names. A write with one bad name among good ones stores none.
func TestFileFailures(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	dir := t.TempDir()
	asked := 0

	missing := newFile(filepath.Join(dir, "missing.age"), askWith("x", &asked), fastFile)
	require.ErrorIs(t, missing.Check(ctx), ErrNoFile)
	assert.Zero(t, asked, "no file, no prompt")

	path := filepath.Join(dir, "secrets.age")
	require.NoError(t, createFile(path, New("right"), fastFile))
	require.ErrorIs(t, createFile(filepath.Join(dir, "empty.age"), Secret{}, fastFile), ErrEmptyPassphrase)

	require.ErrorIs(t, newFile(path, askWith("wrong", &asked), fastFile).Check(ctx), errWrongPassphrase)
	require.ErrorIs(t, newFile(path, askWith("", &asked), fastFile).Check(ctx), ErrEmptyPassphrase)

	refuse := func(context.Context) (Secret, error) { return Secret{}, errFake }
	require.ErrorIs(t, newFile(path, refuse, fastFile).Check(ctx), errFake)

	corrupt := filepath.Join(dir, "corrupt.age")
	require.NoError(t, os.WriteFile(corrupt, []byte("not age"), 0o600))
	require.Error(t, newFile(corrupt, askWith("right", &asked), fastFile).Check(ctx))

	store := newFile(path, askWith("right", &asked), fastFile)
	_, err := store.Get(ctx, "Bad")
	require.ErrorIs(t, err, errBadItem)
	require.ErrorIs(t, store.Set(ctx, map[string]Secret{"Bad": New("x"), "good": New("y")}), errBadItem)
	require.ErrorIs(t, store.Delete(ctx, "good", "Bad"), errBadItem)

	_, err = store.Get(ctx, "good")
	require.ErrorIs(t, err, ErrNotFound, "a write with a bad name stores nothing")

	locked := newFile(path, refuse, fastFile)
	_, err = locked.Get(ctx, "a")
	require.ErrorIs(t, err, errFake)
	require.ErrorIs(t, locked.Set(ctx, map[string]Secret{"a": New("x")}), errFake)
	require.ErrorIs(t, locked.Delete(ctx, "a"), errFake)
}

// TestFileFailedWrite covers a write the file cannot take, whose directory is gone here. The store
// keeps what is in the file. A later read does not find the item that was not written.
func TestFileFailedWrite(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	dir := filepath.Join(t.TempDir(), "data")
	path := filepath.Join(dir, "secrets.age")

	require.NoError(t, os.Mkdir(dir, 0o700))
	require.NoError(t, createFile(path, New("right"), fastFile))

	asked := 0
	store := newFile(path, askWith("right", &asked), fastFile)
	require.NoError(t, store.Check(ctx))
	require.NoError(t, os.RemoveAll(dir))

	require.Error(t, store.Set(ctx, map[string]Secret{"source/1/token": New("lost")}))

	_, err := store.Get(ctx, "source/1/token")
	require.ErrorIs(t, err, ErrNotFound, "the store holds what the file holds")
}
