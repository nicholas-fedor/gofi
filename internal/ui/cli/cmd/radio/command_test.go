// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser/browsertest"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// fakeFinder returns a finder that asks a fake radio-browser and remembers its searches in a
// file of the test's own.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - browser.Finder: the finder.
//   - *browsertest.Fake: the fake, which lists [browsertest.Stations].
func fakeFinder(t *testing.T) (browser.Finder, *browsertest.Fake) {
	t.Helper()

	fake := browsertest.New(t, browsertest.Stations())
	client := browser.New(browser.Options{
		HTTP: &http.Client{}, Resolver: nil, Shuffle: nil, UserAgent: "gofi/test", Servers: []string{fake.URL()},
	})

	return browser.Finder{Client: client, Memory: filepath.Join(t.TempDir(), "cache", "radio-search.json")}, fake
}

// openSession opens the session of a data directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//
// Returns:
//   - *session.Session: the session.
func openSession(t *testing.T, data string) *session.Session {
	t.Helper()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	return sess
}

// listed lists the stations of a data directory, with its session open only for the list.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//
// Returns:
//   - string: the list.
func listed(t *testing.T, data string) string {
	t.Helper()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	defer func() { assert.NoError(t, sess.Close()) }()

	var out bytes.Buffer

	require.NoError(t, listStations(t.Context(), &out, sess))

	return out.String()
}

// TestNewCommand covers the radio command's subcommands.
func TestNewCommand(t *testing.T) {
	t.Parallel()

	subs := NewCommand(&root.Flags{}).Commands()

	names := make([]string, 0, len(subs))
	for _, sub := range subs {
		names = append(names, sub.Name())
	}

	assert.ElementsMatch(t, []string{"add", "search", "browse", "import", "list", "play", "remove"}, names)
}
