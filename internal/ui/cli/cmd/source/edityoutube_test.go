// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
)

// TestEditYouTube covers turning a YouTube source's ways on and off, each on its own: cookies
// and a new browser, which never open the secrets store, then a Google account beside them,
// signed in again with the client it keeps, cookies off and on again while the Google account
// stays, then the Google account off and no account, which keep its client and refresh token,
// and --google, which turns the kept sign-in on again with no device step, none of which opens
// the store, then --forget-google, alone and with no account, which deletes them, after which
// --google signs in again. The source keeps its ID and key throughout.
func TestEditYouTube(t *testing.T) {
	t.Parallel()

	sess, store, _ := fixture(t)
	ctx := t.Context()
	unopened := youTubeOptions(t, answering(t, "2026.08.19", nil))

	var out bytes.Buffer

	require.NoError(t, addYouTube(ctx, &out, sess, "", noAccount(), unopened))

	added, err := accounts.Find(ctx, sess.Store, youTubeName)
	require.NoError(t, err)

	apply := func(change *edit, opts *options, want string) {
		t.Helper()

		out.Reset()
		require.NoError(t, editSource(ctx, &out, sess, youTubeName, change, opts))
		assert.Contains(t, out.String(), "Updated YouTube ("+want+").\n")
		assertNoSecrets(t, out.String())
	}

	apply(&edit{Cookies: "zen:Work"}, unopened, "cookies from Zen (Work)")
	apply(&edit{Cookies: "Brave"}, unopened, "cookies from Brave")

	fake := googletest.New(t, &googletest.Options{Channel: "nick", Pending: 1})
	google := &edit{Google: true, Poll: time.Millisecond}

	apply(google, googleOptions(t, fake, store, googletest.ClientID, googletest.ClientSecret),
		"cookies from Brave · Google account · nick")
	assert.Contains(t, out.String(), "GQVQ-JKEC")
	assert.Len(t, store.Items(), 3)

	apply(google, googleOptions(t, fake, store), "cookies from Brave · Google account · nick")

	apply(&edit{NoCookies: true}, unopened, "Google account · nick")
	apply(&edit{Cookies: "zen"}, unopened, "cookies from Zen · Google account · nick")
	assert.Len(t, store.Items(), 3, "the Google account keeps its client and refresh token")

	apply(&edit{NoGoogle: true}, unopened, "cookies from Zen")
	assert.Len(t, store.Items(), 3, "turning Google off keeps its client and refresh token")

	apply(google, unopened, "cookies from Zen · Google account · nick")
	assert.NotContains(t, out.String(), "GQVQ-JKEC", "the kept sign-in turns on again with no device step")

	apply(&edit{NoAccount: true}, unopened, "no account")
	assert.Len(t, store.Items(), 3, "no account keeps the Google sign-in too")

	apply(google, unopened, "Google account · nick")
	apply(&edit{ForgetGoogle: true}, googleOptions(t, fake, store), "no account")
	assert.Empty(t, store.Items(), "forgetting deletes the client and the refresh token")

	apply(google, googleOptions(t, fake, store, googletest.ClientID, googletest.ClientSecret),
		"Google account · nick")
	assert.Contains(t, out.String(), "GQVQ-JKEC", "a forgotten Google account signs in again")

	apply(&edit{NoAccount: true, ForgetGoogle: true}, googleOptions(t, fake, store), "no account")
	assert.Empty(t, store.Items(), "the client and the refresh token are deleted")

	found, err := accounts.Find(ctx, sess.Store, youTubeName)
	require.NoError(t, err)
	assert.Equal(t, added.ID, found.ID)
	assert.Equal(t, added.Key(), found.Key())
	assert.Empty(t, found.Fields)
}
