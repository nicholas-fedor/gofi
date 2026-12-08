// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	remotemocks "github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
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

// insertRow writes a podcast whose row holds a private feed's full address into a data
// directory's database.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//   - rawURL: the feed's full address.
func insertRow(t *testing.T, data, rawURL string) {
	t.Helper()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	require.NoError(t, sess.Store.Write(t.Context(), func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(t.Context(), `INSERT INTO podcasts (feed_url, title, added) VALUES (?, 'Legacy', 1)`,
			rawURL)

		return execErr
	}))
	require.NoError(t, sess.Close())
}

// TestPrivateWhileRunning covers private feeds while gofi runs. The commands refuse three before
// they send anything to the running gofi: podcast add - with a private URL, one marked private,
// and an import of a list with one. The running gofi keeps no podcast. A public feed is still
// added through it.
func TestPrivateWhileRunning(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	host := newPrivateFeed(t, "Members Only")
	running := ipctest.ServePodcasts(t, data, remotemocks.NewMockController(t),
		httpx.NewClient())

	used := newOptions(t, host.URL+"/feed.xml?token="+testToken, host.URL+"/p/"+testToken+"/feed.xml")

	err := addPodcast(t.Context(), &bytes.Buffer{}, data, feedArg{url: "-", private: false}, used.opts)
	require.ErrorIs(t, err, private.ErrPrivateFeed)
	assert.Equal(t, "already running: quit it first to add a private feed", err.Error())

	err = addPodcast(t.Context(), &bytes.Buffer{}, data, feedArg{url: "-", private: true}, used.opts)
	require.ErrorIs(t, err, private.ErrPrivateFeed)

	list := filepath.Join(t.TempDir(), "list.opml")
	require.NoError(t, os.WriteFile(list, []byte(`<opml version="2.0"><body>`+
		`<outline text="Public" xmlUrl="`+newFeed(t, "Public", &atomic.Bool{})+`"/>`+
		`<outline text="Private" xmlUrl="`+host.URL+"/feed.xml?token="+testToken+`"/>`+
		`</body></opml>`), 0o600))

	require.ErrorIs(t, importPodcasts(t.Context(), &bytes.Buffer{}, data, list, used.opts), private.ErrPrivateFeed)

	all, err := podcasts.List(t.Context(), running.Store)
	require.NoError(t, err)
	assert.Empty(t, all, "the running gofi heard of none of them")
	assert.Zero(t, used.opened.Load())

	require.NoError(t, addURL(t, &bytes.Buffer{}, data, newFeed(t, "Public", &atomic.Bool{})))

	all, err = podcasts.List(t.Context(), running.Store)
	require.NoError(t, err)
	assert.Len(t, all, 1)
}

// TestSessionMovesPrivateRows covers a command of its own on a database whose row still holds a
// private feed's address. The command moves it into the secrets store. With no store, it says how
// many stay, without the address, and goes on.
func TestSessionMovesPrivateRows(t *testing.T) {
	t.Parallel()

	for name, down := range map[string]bool{"store": false, "no store": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			data := t.TempDir()
			full := "https://feeds.example/show.xml?auth=" + testToken
			insertRow(t, data, full)

			used := newOptions(t)
			used.creds.SetDown(down)

			var out bytes.Buffer

			require.ErrorIs(t, refreshPodcasts(t.Context(), &out, data, "nothing at all", used.opts),
				podcasts.ErrNoPodcast)

			sess, err := session.OpenReadOnly(t.Context(), data)
			require.NoError(t, err)

			t.Cleanup(func() { _ = sess.Close() })

			all, err := podcasts.List(t.Context(), sess.Store)
			require.NoError(t, err)
			require.Len(t, all, 1)

			if down {
				assert.False(t, all[0].Private)
				assert.Contains(t, used.warned.String(), "1 private podcast feeds stay in the database")
				assert.NotContains(t, used.warned.String(), testToken)

				return
			}

			assert.True(t, all[0].Private)
			assert.NotContains(t, all[0].FeedURL, testToken)
			assert.Equal(t, full, used.creds.Items()[private.FeedItem(all[0].ID)].Reveal())
			assert.Empty(t, used.warned.String())
		})
	}
}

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
