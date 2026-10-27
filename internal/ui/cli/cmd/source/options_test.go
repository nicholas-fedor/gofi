// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
)

// errNoAnswer is what the test asker returns when it runs out of answers.
var errNoAnswer = errors.New("no answer")

// answers returns an asker that gives each answer in turn.
//
// Parameters:
//   - replies: the answers.
//
// Returns:
//   - secrets.Asker: the asker.
func answers(replies ...string) secrets.Asker {
	next := 0

	return func(string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) {
			if next >= len(replies) {
				return secrets.Secret{}, errNoAnswer
			}

			next++

			return secrets.New(replies[next-1]), nil
		}
	}
}

// fixture opens a session and options backed by an in-memory secrets store.
//
// Parameters:
//   - t: the test.
//   - replies: the answers to questions.
//
// Returns:
//   - *session.Session: the session.
//   - *secretstest.Memory: the secrets store.
//   - *options: the options.
func fixture(t *testing.T, replies ...string) (*session.Session, *secretstest.Memory, *options) {
	t.Helper()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	store := secretstest.NewMemory()
	opts := &options{
		Secrets: func(ctx context.Context) (secrets.Store, error) {
			err := store.Check(ctx)
			if err != nil {
				return nil, err
			}

			return store, nil
		},
		Ask:  answers(replies...),
		HTTP: httpx.NewClient(),
		Connector: accounts.NewConnector(map[string]accounts.Kind{
			accounts.KindSubsonic: subsonic.Kind{}, accounts.KindJellyfin: jellyfin.Kind{}, accounts.KindPlex: plex.Kind{},
			accounts.KindSoundCloud: soundcloud.Kind{Listen: soundcloud.ListenAddress, Base: ""},
		}),
	}

	return sess, store, opts
}

// TestOpenSecrets covers opening the file store the settings name, which asks for the
// passphrase, and failing closed when the file is missing.
func TestOpenSecrets(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)
	ctx := t.Context()

	_, err := sess.Settings.Set(ctx, "secrets.backend", []string{secrets.BackendFile})
	require.NoError(t, err)

	_, err = openSecrets(sess, answers("pw"))(ctx)
	require.ErrorIs(t, err, secrets.ErrNoFile)

	require.NoError(t, secrets.CreateFile(sess.Dirs.SecretsFile(), secrets.New("pw"), secrets.FileOptions{WorkFactor: 10}))

	store, err := openSecrets(sess, answers("pw"))(ctx)
	require.NoError(t, err)
	require.NoError(t, store.Check(ctx))

	_, err = openSecrets(sess, answers("nope"))(ctx)
	require.ErrorIs(t, err, secrets.ErrWrongPassphrase)
}
