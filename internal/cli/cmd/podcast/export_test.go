// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestExportPrivate covers exporting with a private feed.
//
// By default the list is readable by the owner only and has the public feed alone, and the command
// counts the private feed it left out, on the error stream for -. With credentials asked for, the
// list has the private feed's full URL from the secrets store, unless the store is down.
func TestExportPrivate(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	host := newPrivateFeed(t, "Members Only")
	public := newFeed(t, "Public", &atomic.Bool{})
	private := host.URL + "/feed.xml?token=" + testToken
	used := newOptions(t, private)

	require.NoError(t, addURL(t, io.Discard, data, public))
	require.NoError(t, addPodcast(t.Context(), io.Discard, data, feedArg{url: "-", private: false}, used.opts))

	sess, err := session.OpenReadOnly(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	list := filepath.Join(t.TempDir(), "list.opml")

	var out, warned bytes.Buffer

	require.NoError(t, exportPodcasts(t.Context(), &out, &warned, sess, list))
	assert.Equal(t, "Exported 1 podcasts to "+list+".\n"+
		"Left out 1 private feed. Export with --with-credentials to write them too.\n", out.String())
	assert.Empty(t, warned.String())

	written, err := os.ReadFile(list)
	require.NoError(t, err)
	assert.Contains(t, string(written), public)
	assert.NotContains(t, string(written), host.URL)

	info, err := os.Stat(list)
	require.NoError(t, err)
	dirstest.AssertMode(t, 0o600, info)

	out.Reset()
	require.NoError(t, exportPodcasts(t.Context(), &out, &warned, sess, "-"))
	assert.NotContains(t, out.String(), host.URL)
	assert.Equal(t, "Left out 1 private feed. Export with --with-credentials to write them too.\n", warned.String())

	out.Reset()
	require.NoError(t, exportWithCredentials(t.Context(), &out, sess, list, used.opts))
	assert.Equal(t, "Exported 2 podcasts to "+list+".\n", out.String())

	feeds, err := feed.ReadOPMLFile(list)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{public, private}, []string{feeds[0].URL, feeds[1].URL})

	used.creds.SetDown(true)
	require.ErrorIs(t, exportWithCredentials(t.Context(), &out, sess, "-", used.opts), secrets.ErrUnavailable)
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
	require.NoError(t, exportPodcasts(t.Context(), &out, io.Discard, sess, "-"))
	assert.Contains(t, out.String(), `<outline type="rss" text="Alpha" title="Alpha" xmlUrl="http://`)

	err = exportPodcasts(t.Context(), &out, io.Discard, sess, filepath.Join(t.TempDir(), "missing", "list.opml"))
	require.ErrorIs(t, err, os.ErrNotExist)
}
