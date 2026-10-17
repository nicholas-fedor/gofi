// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// testOptions are the options of a test's podcast commands, with what they used.
type testOptions struct {
	// opts are the options.
	opts *options
	// creds is the in-memory secrets store the commands open.
	creds *secretstest.Memory
	// warned holds the warnings.
	warned *bytes.Buffer
	// asked counts the questions.
	asked *atomic.Int64
	// opened counts the opens of the store.
	opened *atomic.Int64
}

// testToken is the private feeds' token, which only the secrets store may hold.
const testToken = "tok-3d8e61b0aa"

// errNoAnswer is what the asker fails with once its answers run out.
var errNoAnswer = errors.New("no more answers")

// newOptions returns options whose secrets store is in memory, never the real keyring, and whose
// questions take answers in order.
//
// Parameters:
//   - t: the test.
//   - answers: the answers, in order.
//
// Returns:
//   - testOptions: the options and what they used.
func newOptions(t *testing.T, answers ...string) testOptions {
	t.Helper()

	used := testOptions{
		opts: nil, creds: secretstest.NewMemory(), warned: &bytes.Buffer{}, asked: &atomic.Int64{},
		opened: &atomic.Int64{},
	}

	var mu sync.Mutex

	ask := func(string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) {
			mu.Lock()
			defer mu.Unlock()

			used.asked.Add(1)

			if len(answers) == 0 {
				return secrets.Secret{}, errNoAnswer
			}

			answer := answers[0]
			answers = answers[1:]

			return secrets.New(answer), nil
		}
	}

	used.opts = &options{
		openSecrets: func(ctx context.Context, _ *session.Session) (secrets.Store, error) {
			used.opened.Add(1)

			err := used.creds.Check(ctx)
			if err != nil {
				return nil, err
			}

			return used.creds, nil
		},
		ask:  ask,
		warn: used.warned,
	}

	return used
}

// TestCommandOptions covers the options a running command gives the podcast commands: its error
// stream takes the warnings, and the store and the question are ready to use.
func TestCommandOptions(t *testing.T) {
	t.Parallel()

	var errOut bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetErr(&errOut)

	opts := commandOptions(cmd)
	assert.Same(t, &errOut, opts.warn)
	assert.NotNil(t, opts.openSecrets)
	assert.NotNil(t, opts.ask)
}
