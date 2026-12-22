// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/e2e/fake/listenbrainztest"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// terminal is a fake terminal. It gives its answers in order, one per question, and records the
// questions. When a hook is set for a question, it runs the hook before the answer.
type terminal struct {
	// hooks run before the answer to a question, by question.
	hooks map[string]func()
	// answers holds the answers, in order.
	answers []string
	// asked holds the questions, in order.
	asked []string
}

// The credentials of the fake services, distinctive so the tests can look for them.
const (
	// lbToken is the ListenBrainz token.
	lbToken = "lb-token-SECRET-1234"
)

// fmAccount is the Last.fm API account and user.
var fmAccount = lastfmtest.Account{
	Key: "fm-key-SECRET-5678", Secret: "fm-secret-SECRET-9abc", User: "nick-fm", Session: "fm-session-SECRET-def0",
}

// errTerminalClosed is what the terminal answers once it runs out of answers.
var errTerminalClosed = errors.New("no answer")

// servicesAt returns ListenBrainz and Last.fm on the API roots given.
//
// Parameters:
//   - listenBrainzRoot: the ListenBrainz API root.
//   - lastfmRoot: the Last.fm API root.
//
// Returns:
//   - scrobble.Services: the services, ListenBrainz first.
func servicesAt(listenBrainzRoot, lastfmRoot string) scrobble.Services {
	return scrobble.Services{listenbrainz.NewService(listenBrainzRoot), lastfm.NewService(lastfmRoot)}
}

// asker returns the terminal's asker.
//
// Returns:
//   - secrets.Asker: the asker.
func (term *terminal) asker() secrets.Asker {
	return func(label string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) {
			term.asked = append(term.asked, label)

			if hook, ok := term.hooks[label]; ok {
				hook()
			}

			if len(term.answers) == 0 {
				return secrets.Secret{}, errTerminalClosed
			}

			answer := term.answers[0]
			term.answers = term.answers[1:]

			return secrets.New(answer), nil
		}
	}
}

// world is what a scrobble command works with. It has a session, a memory secrets store, the fakes,
// and options that connect to both fakes through a fake terminal.
type world struct {
	// sess is the session.
	sess *session.Session
	// creds is the secrets store.
	creds *secretstest.Memory
	// opts reaches the store, the terminal, and the fakes.
	opts *options
	// fm is the fake Last.fm.
	fm *lastfmtest.Fake
}

// fixture opens a session in a fresh data directory and returns its world, which asks term.
//
// Parameters:
//   - t: the test.
//   - term: the terminal.
//
// Returns:
//   - *world: the world.
func fixture(t *testing.T, term *terminal) *world {
	t.Helper()

	sess, err := session.Open(t.Context(), storetest.DataDir(t))
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	creds := secretstest.NewMemory()
	lb := listenbrainztest.New(t, lbToken, "nick")
	fm := lastfmtest.New(t, fmAccount)

	return &world{
		sess: sess, creds: creds, fm: fm,
		opts: &options{
			secrets:  func(context.Context) (secrets.Store, error) { return creds, nil },
			ask:      term.asker(),
			http:     httpx.NewClient(),
			services: servicesAt(lb.URL(), fm.URL()),
		},
	}
}

// failingWriter fails every write.
type failingWriter struct{}

// errWrite is what failingWriter returns.
var errWrite = errors.New("disk full")

// Write fails.
//
// Returns:
//   - int: 0.
//   - error: the failure of a full disk.
func (failingWriter) Write([]byte) (int, error) {
	return 0, errWrite
}
