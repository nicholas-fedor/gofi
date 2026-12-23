// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
)

// errStoreDown is a failure of the secrets file other than its passphrase's.
var errStoreDown = errors.New("store down")

// typedInput returns a pipe that holds lines, one answer each, as typed at a prompt.
//
// Parameters:
//   - t: the test.
//   - lines: the answers.
//
// Returns:
//   - *os.File: the pipe's read end, closed when the test ends.
func typedInput(t *testing.T, lines ...string) *os.File {
	t.Helper()

	read, write, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = read.Close() })

	_, err = write.WriteString(strings.Join(lines, "\n") + "\n")
	require.NoError(t, err)
	require.NoError(t, write.Close())

	return read
}

// TestAskPassphrase covers gofi asking again after each failure of the passphrase until the file opens.
//
// It prints the reason for each failure. It gives up after 3 tries and ends at once on any other
// failure. The answers reach only the keeper and never the terminal.
func TestAskPassphrase(t *testing.T) {
	t.Parallel()

	wrong := secretstest.WrongPassphrase(t)

	// tests lists the keeper's failures, attempt by attempt, and how the asking ends.
	tests := []struct {
		// want is the failure returned.
		want error
		// name names the case.
		name string
		// fails are the keeper's failures, one per attempt, or nil once the file opens.
		fails []error
		// shown are the failures named on the terminal.
		shown int
	}{
		{name: "first try", fails: []error{nil}, want: nil, shown: 0},
		{name: "repeat differs", fails: []error{secrets.ErrPassphraseMismatch, nil}, want: nil, shown: 1},
		{
			name: "out of tries", want: wrong, shown: 3,
			fails: []error{wrong, secrets.ErrEmptyPassphrase, wrong},
		},
		{name: "store down", fails: []error{errStoreDown}, want: errStoreDown, shown: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				out      bytes.Buffer
				attempts int
				answers  []string
			)

			keep := func(ctx context.Context, ask secrets.Asker) error {
				answer, err := ask("Secrets passphrase: ")(ctx)
				require.NoError(t, err)

				answers = append(answers, answer.Reveal())
				err = tt.fails[attempts]
				attempts++

				if err != nil {
					return fmt.Errorf("use secrets file: %w", err)
				}

				return nil
			}

			err := askPassphrase(t.Context(), keep, typedInput(t, "one", "two", "three"), &out)
			if tt.want == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tt.want)
			}

			assert.Equal(t, []string{"one", "two", "three"}[:attempts], answers)
			assert.Equal(t, tt.shown, strings.Count(out.String(), "gofi: "))
			assert.NotContains(t, out.String(), "one", "the answer never shows")
		})
	}
}

// TestAskPassphraseEnds covers a context that ends between two attempts, such as on ctrl+c. gofi asks
// nothing more.
func TestAskPassphraseEnds(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	keep := func(ctx context.Context, ask secrets.Asker) error {
		_, err := ask("Q: ")(ctx)

		cancel()

		if err != nil {
			return err
		}

		return secrets.ErrEmptyPassphrase
	}

	var out bytes.Buffer

	require.ErrorIs(t, askPassphrase(ctx, keep, typedInput(t, "one", "two"), &out), context.Canceled)
	assert.Equal(t, 1, strings.Count(out.String(), "Q: "))
}
