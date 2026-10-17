// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcastcli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestImportReports covers importing a list with a feed that fails: the feeds that work are
// added, the failure is reported by the feed's name, and the command fails after the report. A
// list that is missing or names no feeds is refused.
func TestImportReports(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	var broken atomic.Bool

	broken.Store(true)

	list := filepath.Join(t.TempDir(), "list.opml")
	require.NoError(t, os.WriteFile(list, []byte(`<opml version="2.0"><body>`+
		`<outline text="Alpha" xmlUrl="`+newFeed(t, "Alpha", &atomic.Bool{})+`"/>`+
		`<outline text="Broken" xmlUrl="`+newFeed(t, "Broken", &broken)+`"/>`+
		`</body></opml>`), 0o600))

	var out bytes.Buffer

	err := Import(t.Context(), &out, data, list, newOptions(t).opts)
	require.ErrorIs(t, err, ErrSomeFailed)
	assert.Contains(t, out.String(), "Could not add Broken: ")
	assert.Contains(t, out.String(), "Added 1 podcasts, skipped 0 already added.\n")

	_, err = os.Stat(list + ".missing")
	require.Error(t, err)
	require.Error(t, Import(t.Context(), &out, data, list+".missing", newOptions(t).opts))

	empty := filepath.Join(t.TempDir(), "empty.opml")
	require.NoError(t, os.WriteFile(empty, []byte(`<opml version="2.0"><body/></opml>`), 0o600))
	require.ErrorIs(t, Import(t.Context(), &out, data, empty, newOptions(t).opts), podcasts.ErrNoFeeds)
}

// TestExportPrivate covers exporting with a private feed: by default the list, readable by the
// owner only, holds the public feed alone and the command counts the private one it left out, on
// the error stream for -, and with credentials asked for, the list holds the private feed's full
// URL from the secrets store, which a store that is down refuses to give.
func TestExportPrivate(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	host := newPrivateFeed(t, "Members Only")
	public := newFeed(t, "Public", &atomic.Bool{})
	private := host.URL + "/feed.xml?token=" + testToken
	used := newOptions(t, private)

	require.NoError(t, addURL(t, io.Discard, data, public))
	require.NoError(t, Add(t.Context(), io.Discard, data, Feed{URL: "-", Private: false}, used.opts))

	sess, err := session.OpenReadOnly(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	list := filepath.Join(t.TempDir(), "list.opml")

	var out, warned bytes.Buffer

	require.NoError(t, Export(t.Context(), &out, &warned, sess, list))
	assert.Equal(t, "Exported 1 podcasts to "+list+".\n"+
		"Left out 1 private feed. Export with --with-credentials to write them too.\n", out.String())
	assert.Empty(t, warned.String())

	written, err := os.ReadFile(list)
	require.NoError(t, err)
	assert.Contains(t, string(written), public)
	assert.NotContains(t, string(written), host.URL)

	info, err := os.Stat(list)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	out.Reset()
	require.NoError(t, Export(t.Context(), &out, &warned, sess, "-"))
	assert.NotContains(t, out.String(), host.URL)
	assert.Equal(t, "Left out 1 private feed. Export with --with-credentials to write them too.\n", warned.String())

	out.Reset()
	require.NoError(t, ExportWithCredentials(t.Context(), &out, sess, list, used.opts))
	assert.Equal(t, "Exported 2 podcasts to "+list+".\n", out.String())

	feeds, err := readList(list)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{public, private}, []string{feeds[0].URL, feeds[1].URL})

	used.creds.SetDown(true)
	require.ErrorIs(t, ExportWithCredentials(t.Context(), &out, sess, "-", used.opts), secrets.ErrUnavailable)
}

// TestExportStdout covers exporting to standard output with -, and to a path that cannot be
// written.
func TestExportStdout(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, addURL(t, &out, data, newFeed(t, "Alpha", &atomic.Bool{})))

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	out.Reset()
	require.NoError(t, Export(t.Context(), &out, io.Discard, sess, "-"))
	assert.Contains(t, out.String(), `<outline type="rss" text="Alpha" title="Alpha" xmlUrl="http://`)

	require.Error(t, Export(t.Context(), &out, io.Discard, sess, filepath.Join(t.TempDir(), "missing", "list.opml")))
}
