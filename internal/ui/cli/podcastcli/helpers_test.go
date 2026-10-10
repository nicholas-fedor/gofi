// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcastcli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// testOptions are the options of a test's podcast commands, with what they used.
type testOptions struct {
	// opts are the options.
	opts *Options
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

	used.opts = &Options{
		Secrets: func(ctx context.Context, _ *session.Session) (secrets.Store, error) {
			used.opened.Add(1)

			err := used.creds.Check(ctx)
			if err != nil {
				return nil, err
			}

			return used.creds, nil
		},
		Ask:  ask,
		Warn: used.warned,
	}

	return used
}

// addURL adds a public feed by its URL, as podcast add does.
//
// Parameters:
//   - t: the test.
//   - out: where the result is reported.
//   - data: the data directory.
//   - rawURL: the feed's address.
//
// Returns:
//   - error: the command's failure.
func addURL(t *testing.T, out io.Writer, data, rawURL string) error {
	t.Helper()

	return Add(t.Context(), out, data, Feed{URL: rawURL, Private: false}, newOptions(t).opts)
}

// newPrivateFeed starts a fake host of a private feed titled title, served only at its address
// with the token in its query string, /feed.xml?token=, or in its path, /p/<token>/feed.xml. The
// test closes it.
//
// Parameters:
//   - t: the test.
//   - title: the podcast's title.
//
// Returns:
//   - *httptest.Server: the host.
func newPrivateFeed(t *testing.T, title string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.URL.Path != "/feed.xml" || r.URL.Query().Get("token") != testToken) &&
			r.URL.Path != "/p/"+testToken+"/feed.xml" {
			http.NotFound(w, r)

			return
		}

		_, _ = fmt.Fprintf(w, `<rss version="2.0"><channel><title>%s</title><item><title>One</title>`+
			`<guid>g1</guid><enclosure url="https://cdn.example/1.mp3?sig=%s" type="audio/mpeg"/></item>`+
			`</channel></rss>`, title, testToken)
	}))
	t.Cleanup(server.Close)

	return server
}
