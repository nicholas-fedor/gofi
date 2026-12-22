// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// memChoice is a choice of backend held in memory.
type memChoice struct {
	// err fails every read and record of the choice when set.
	err error
	// backend is the chosen backend.
	backend string
	// mu guards backend.
	mu sync.Mutex
}

var _ Choice = (*memChoice)(nil)

// Backend returns the chosen backend, or the failure set.
//
// Returns:
//   - string: the backend's name.
//   - error: the failure set, or nil.
func (c *memChoice) Backend(context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.backend, c.err
}

// SetBackend records backend, or returns the failure set.
//
// Parameters:
//   - backend: the backend's name.
//
// Returns:
//   - error: the failure set, or nil.
func (c *memChoice) SetBackend(_ context.Context, backend string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.err != nil {
		return c.err
	}

	c.backend = backend

	return nil
}

// chosen returns a choice of backend, held in memory.
//
// Parameters:
//   - backend: the chosen backend.
//
// Returns:
//   - *memChoice: the choice.
func chosen(backend string) *memChoice {
	return &memChoice{err: nil, backend: backend, mu: sync.Mutex{}}
}

// answer returns an asker that gives reply to every question.
//
// Parameters:
//   - reply: the answer.
//
// Returns:
//   - Asker: the asker.
func answer(reply string) Asker {
	return func(string) Prompter {
		return func(context.Context) (Secret, error) { return New(reply), nil }
	}
}

// TestOpenChosen covers opening the store the choice names:
//   - the file store requests its passphrase.
//   - the file store fails closed when the file is missing or the passphrase is wrong.
//   - a choice that cannot be read fails the open.
func TestOpenChosen(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "secrets.age")
	choice := chosen(BackendFile)

	_, err := OpenChosen(ctx, choice, path, answer("pw"))
	require.ErrorIs(t, err, ErrNoFile)

	require.NoError(t, createFile(path, New("pw"), fastFile))

	store, err := OpenChosen(ctx, choice, path, answer("pw"))
	require.NoError(t, err)
	require.NoError(t, store.Check(ctx))

	_, err = OpenChosen(ctx, choice, path, answer("nope"))
	require.ErrorIs(t, err, errWrongPassphrase)

	_, err = OpenChosen(ctx, chosen("vault"), path, answer("pw"))
	require.ErrorIs(t, err, ErrUnknownBackend)

	_, err = OpenChosen(ctx, &memChoice{err: errFake, backend: "", mu: sync.Mutex{}}, path, answer("pw"))
	require.ErrorIs(t, err, errFake)
}

// TestTerminal covers opening the chosen store before the TUI starts, where a missing secrets file
// fails before anything is asked and the choice is read again at each open.
func TestTerminal(t *testing.T) {
	t.Parallel()

	choice := chosen(BackendFile)
	open := Terminal(choice, filepath.Join(t.TempDir(), "secrets.age"), os.Stdin, os.Stderr)

	_, err := open(t.Context())
	require.ErrorIs(t, err, ErrNoFile)

	require.NoError(t, choice.SetBackend(t.Context(), "vault"))

	_, err = open(t.Context())
	require.ErrorIs(t, err, ErrUnknownBackend, "the choice made since applies")
}

// TestLocked covers opening the chosen store while the TUI runs. The secrets file fails closed,
// missing or locked, since its passphrase is never asked for on the terminal the TUI is using.
func TestLocked(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "secrets.age")
	open := Locked(chosen(BackendFile), path)

	_, err := open(t.Context())
	require.ErrorIs(t, err, ErrNoFile)

	require.NoError(t, createFile(path, New("pw"), fastFile))

	_, err = open(t.Context())
	require.ErrorIs(t, err, ErrLocked)
	assert.FileExists(t, path)
}

// TestOpen covers each backend name opening its store and an unknown name failing rather than
// falling back.
func TestOpen(t *testing.T) {
	t.Parallel()

	store, err := openBackend(BackendKeyring, "", nil)
	require.NoError(t, err)
	assert.IsType(t, &Keyring{}, store)

	store, err = openBackend(BackendFile, "/x/secrets.age", nil)
	require.NoError(t, err)
	assert.IsType(t, &File{}, store)

	_, err = openBackend("plaintext", "", nil)
	require.ErrorIs(t, err, ErrUnknownBackend)
}
