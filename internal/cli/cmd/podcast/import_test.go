// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestImportReports covers importing a list with a feed that fails: the feeds that work are added,
// the failure is reported by the feed's name, and the command fails after the report. A list that
// is missing or names no feeds is refused.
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

	err := importPodcasts(t.Context(), &out, data, list, newOptions(t).opts)
	require.ErrorIs(t, err, errSomeFailed)
	assert.Contains(t, out.String(), "Could not add Broken: ")
	assert.Contains(t, out.String(), "Added 1 podcasts, skipped 0 already added.\n")

	require.ErrorIs(t, importPodcasts(t.Context(), &out, data, list+".missing", newOptions(t).opts), os.ErrNotExist)

	empty := filepath.Join(t.TempDir(), "empty.opml")
	require.NoError(t, os.WriteFile(empty, []byte(`<opml version="2.0"><body/></opml>`), 0o600))
	require.ErrorIs(t, importPodcasts(t.Context(), &out, data, empty, newOptions(t).opts), feed.ErrNoFeeds)
}

// TestImportPrivate covers importing a list with a private feed while gofi is closed. The
// private feed keeps its URL in the secrets store, and the public one is added as it is.
func TestImportPrivate(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	host := newPrivateFeed(t, "Members Only")
	address := host.URL + "/feed.xml?token=" + testToken

	list := filepath.Join(t.TempDir(), "list.opml")
	require.NoError(t, os.WriteFile(list, []byte(`<opml version="2.0"><body>`+
		`<outline text="Public" xmlUrl="`+newFeed(t, "Public", &atomic.Bool{})+`"/>`+
		`<outline text="Private" xmlUrl="`+strings.ReplaceAll(address, "&", "&amp;")+`"/>`+
		`</body></opml>`), 0o600))

	used := newOptions(t)

	var out bytes.Buffer

	require.NoError(t, importPodcasts(t.Context(), &out, data, list, used.opts))
	assert.Equal(t, "Added 2 podcasts, skipped 0 already added.\n", out.String())

	sess, err := session.OpenReadOnly(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	found, err := podcasts.Find(t.Context(), sess.Store, "Members Only")
	require.NoError(t, err)
	assert.True(t, found.Private)
	assert.NotContains(t, found.FeedURL, testToken)
	assert.Equal(t, address, used.creds.Items()[private.FeedItem(found.ID)].Reveal())
}
