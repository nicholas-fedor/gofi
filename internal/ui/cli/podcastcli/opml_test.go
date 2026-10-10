// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcastcli

import (
	"bytes"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/podcasts"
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

	err := Import(t.Context(), &out, data, list)
	require.ErrorIs(t, err, ErrSomeFailed)
	assert.Contains(t, out.String(), "Could not add Broken: ")
	assert.Contains(t, out.String(), "Added 1 podcasts, skipped 0 already added.\n")

	_, err = os.Stat(list + ".missing")
	require.Error(t, err)
	require.Error(t, Import(t.Context(), &out, data, list+".missing"))

	empty := filepath.Join(t.TempDir(), "empty.opml")
	require.NoError(t, os.WriteFile(empty, []byte(`<opml version="2.0"><body/></opml>`), 0o600))
	require.ErrorIs(t, Import(t.Context(), &out, data, empty), podcasts.ErrNoFeeds)
}

// TestExportStdout covers exporting to standard output with -, and to a path that cannot be
// written.
func TestExportStdout(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, Add(t.Context(), &out, data, newFeed(t, "Alpha", &atomic.Bool{})))

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	out.Reset()
	require.NoError(t, Export(t.Context(), &out, sess, "-"))
	assert.Contains(t, out.String(), `<outline type="rss" text="Alpha" title="Alpha" xmlUrl="http://`)

	require.Error(t, Export(t.Context(), &out, sess, filepath.Join(t.TempDir(), "missing", "list.opml")))
}
