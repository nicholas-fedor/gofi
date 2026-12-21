// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	sourceflags "github.com/nicholas-fedor/gofi/internal/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/playback/resume/resumetest"
)

// TestSourceLifecycle covers adding a server with a password, which leaves only a token in the
// secrets store. Then it lists, tests, and removes the server. The removal drops its songs from the
// saved queue and keeps the rest.
func TestSourceLifecycle(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	sess, store, opts := fixture(t, password)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addSubsonic(ctx, &out, sess, "home", server.URL, sourceflags.AddFlags{User: "nick", APIKey: false}, opts))
	assert.Equal(t, "Added home (Navidrome 0.53.3).\n", out.String())

	for item, value := range store.Items() {
		assert.NotEqual(t, password, value.Reveal(), "the password is not stored, %s", item)
	}

	out.Reset()
	require.NoError(t, listSources(ctx, &out, sess))
	assert.Equal(t, "home  subsonic  "+server.URL+"  nick\n", out.String())

	out.Reset()
	require.NoError(t, testAccount(ctx, &out, sess, "home", opts))
	assert.Equal(t, "home works (navidrome).\n", out.String())

	acct, err := accounts.Find(ctx, sess.Store, "home")
	require.NoError(t, err)

	local := queue.Item{Source: "local", Ref: "/music/a.flac", Title: "a"}
	queued := queue.Saved{
		Items:   []queue.Item{{Source: acct.Key(), Ref: "s1", Title: "b"}, local},
		Order:   []int{0, 1},
		Current: 1,
		Volume:  1,
	}
	resumetest.Save(t, sess.Store, &queued)

	out.Reset()
	require.NoError(t, removeSource(ctx, &out, sess, "home", opts))
	assert.Equal(t, "Removed home.\n", out.String())
	assert.Empty(t, store.Items())

	loaded, err := resume.LoadFrom(sess.Store)(ctx)
	require.NoError(t, err)
	assert.Equal(t, []queue.Item{local}, loaded.Items, "only the removed server's songs leave the queue")
	assert.Equal(t, 0, loaded.Current)

	out.Reset()
	require.NoError(t, listSources(ctx, &out, sess))
	assert.Contains(t, out.String(), "No sources yet")
}
