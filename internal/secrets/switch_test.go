// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// answers returns an asker that gives the answers in order, one per question, recording the label
// of each question.
//
// Parameters:
//   - t: the test.
//   - replies: the answers, in order.
//
// Returns:
//   - Asker: the asker.
//   - *[]string: the labels asked, in order.
func answers(t *testing.T, replies ...string) (Asker, *[]string) {
	t.Helper()

	var asked []string

	return func(label string) Prompter {
		return func(context.Context) (Secret, error) {
			asked = append(asked, label)
			require.NotEmpty(t, replies, "asked %q with no answer left", label)

			reply := replies[0]
			replies = replies[1:]

			return New(reply), nil
		}
	}, &asked
}

// TestCreateFileAsking covers:
//   - creating the secrets file with a passphrase asked twice.
//   - the store it gives back holding items without asking again.
//   - a repeat that differs.
//   - a file that is there already.
//   - a prompt that fails.
func TestCreateFileAsking(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "secrets.age")

	ask, _ := answers(t, "one", "two")
	_, err := CreateFileAsking(ctx, path, ask, fastFile)
	require.ErrorIs(t, err, ErrPassphraseMismatch)

	ask, asked := answers(t, "pw", "pw")
	store, err := CreateFileAsking(ctx, path, ask, fastFile)
	require.NoError(t, err)
	assert.Equal(t, []string{newPassphraseLabel, repeatPassphraseLabel}, *asked)

	require.NoError(t, store.Set(ctx, map[string]Secret{"item": New("value")}))
	assert.Len(t, *asked, 2, "the new store asks nothing more")

	info, err := os.Stat(path)
	require.NoError(t, err)
	dirstest.AssertMode(t, 0o600, info)

	ask, _ = answers(t, "pw", "pw")
	_, err = CreateFileAsking(ctx, path, ask, fastFile)
	require.ErrorIs(t, err, ErrFileExists)

	errClosed := errors.New("terminal closed")
	calls := 0
	failing := func(string) Prompter {
		return func(context.Context) (Secret, error) {
			calls++
			if calls%2 == 0 {
				return Secret{}, errClosed
			}

			return New("pw"), nil
		}
	}

	fresh := filepath.Join(t.TempDir(), "secrets.age")

	_, err = CreateFileAsking(ctx, fresh, failing, fastFile)
	require.ErrorIs(t, err, errClosed, "the repeat fails")

	calls = 1
	_, err = switchToFile(ctx, chosen(BackendKeyring), fresh, failing, fastFile)
	require.ErrorIs(t, err, errClosed, "the first prompt fails")
}

// TestSwitchToFile covers choosing the secrets file.
//
// With none there, it is created with a new passphrase, and with one there, its passphrase unlocks
// it. Either way the file becomes the chosen backend. A wrong passphrase, or a choice that cannot
// be recorded, leaves the choice as it was.
func TestSwitchToFile(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	created := chosen(BackendKeyring)

	ask, asked := answers(t, "pw", "pw")
	store, err := switchToFile(ctx, created, filepath.Join(t.TempDir(), "secrets.age"), ask, fastFile)
	require.NoError(t, err)
	assert.Equal(t, []string{newPassphraseLabel, repeatPassphraseLabel}, *asked)
	require.NoError(t, store.Check(ctx))
	assert.Equal(t, BackendFile, created.backend)

	unlocked := chosen(BackendKeyring)
	path := filepath.Join(t.TempDir(), "secrets.age")
	require.NoError(t, createFile(path, New("pw"), fastFile))

	ask, _ = answers(t, "wrong")
	_, err = switchToFile(ctx, unlocked, path, ask, fastFile)
	require.ErrorIs(t, err, errWrongPassphrase)
	assert.Equal(t, BackendKeyring, unlocked.backend)

	ask, asked = answers(t, "pw")
	_, err = switchToFile(ctx, unlocked, path, ask, fastFile)
	require.NoError(t, err)
	assert.Equal(t, []string{passphraseLabel}, *asked)
	assert.Equal(t, BackendFile, unlocked.backend)

	ask, _ = answers(t, "pw")
	_, err = switchToFile(ctx, &memChoice{err: errFake, backend: BackendKeyring, mu: sync.Mutex{}}, path, ask, fastFile)
	require.ErrorIs(t, err, errFake)
}

// TestKeepInFile covers:
//   - keeping credentials in a new secrets file, which the flows then use in place of a keyring
//     that cannot be reached.
//   - a passphrase whose repeat differs.
//   - the choice of the file recorded.
func TestKeepInFile(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	choice := chosen(BackendKeyring)
	unreachable := func(context.Context) (Store, error) { return nil, ErrUnavailable }
	creds := NewHolder(nil, unreachable, KeepInFile(choice, filepath.Join(t.TempDir(), "secrets.age")))

	mismatch, _ := answers(t, "one", "two")
	same, _ := answers(t, "board-password", "board-password")

	require.ErrorIs(t, creds.CheckSecrets(ctx), ErrUnavailable)
	require.ErrorIs(t, creds.KeepSecretsFile(ctx, mismatch), ErrPassphraseMismatch)
	require.NoError(t, creds.KeepSecretsFile(ctx, same))
	require.NoError(t, creds.CheckSecrets(ctx), "the flows use the file from now on")
	assert.Equal(t, BackendFile, choice.backend)
}

// TestPassphraseFailure covers each reason a passphrase is refused found through its wrapping, and
// nil for no failure and for any other failure.
func TestPassphraseFailure(t *testing.T) {
	t.Parallel()

	// tests lists each failure and the reason it gives.
	tests := []struct {
		// err is the failure.
		err error
		// want is the reason, or nil.
		want error
		// name names the case.
		name string
	}{
		{name: "mismatch", err: fmt.Errorf("create: %w", ErrPassphraseMismatch), want: ErrPassphraseMismatch},
		{name: "wrong", err: fmt.Errorf("unlock: %w", errWrongPassphrase), want: errWrongPassphrase},
		{name: "empty", err: ErrEmptyPassphrase, want: ErrEmptyPassphrase},
		{name: "other", err: ErrNotFound, want: nil},
		{name: "none", err: nil, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, PassphraseFailure(tt.err))
		})
	}
}

// TestTerminalAskerPiped covers piped input answering one question per line, with the label written
// before each. It also covers the end of input failing the next question.
func TestTerminalAskerPiped(t *testing.T) {
	t.Parallel()

	reader, writer, err := os.Pipe()
	require.NoError(t, err)

	t.Cleanup(func() { _ = reader.Close() })

	_, err = writer.WriteString("first\r\nsecond")
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	var out bytes.Buffer

	ask := TerminalAsker(reader, &out)

	first, err := ask("One: ")(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "first", first.Reveal())

	second, err := ask("Two: ")(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "second", second.Reveal(), "a last line without a newline still counts")

	_, err = ask("Three: ")(t.Context())
	require.ErrorIs(t, err, errNoAnswer)

	assert.Equal(t, "One: Two: Three: ", out.String())
}

// TestTerminalAskerWriteFailure covers a question that cannot be written.
func TestTerminalAskerWriteFailure(t *testing.T) {
	t.Parallel()

	reader, writer, err := os.Pipe()
	require.NoError(t, err)

	t.Cleanup(func() { _, _ = reader.Close(), writer.Close() })

	closed, err := os.CreateTemp(t.TempDir(), "out")
	require.NoError(t, err)
	require.NoError(t, closed.Close())

	_, err = TerminalAsker(reader, closed)("Q: ")(t.Context())
	require.Error(t, err)
}
