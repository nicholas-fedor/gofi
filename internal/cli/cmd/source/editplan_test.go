// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
)

// TestEditYouTube covers turning a YouTube source's ways on and off, each on its own, in order:
//   - cookies and a new browser, which never open the secrets store.
//   - a Google account beside them, signed in again with the client it keeps.
//   - cookies off and on again while the Google account stays.
//   - --google and --google --sign-in on a source that uses its Google account. The first does
//     nothing, and the second signs in again with the kept client.
//   - turning the Google account off, and a source with no account, both of which keep the client
//     and refresh token. Then --google turns the kept sign-in on again with no device step, without
//     opening the store.
//   - --forget-google, alone and with no account, deletes them, after which --google signs in
//     again.
//
// The source keeps its ID and key throughout.
func TestEditYouTube(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		sess, store, _ := fixture(t)
		ctx := t.Context()
		unopened := youTubeOptions(t, answering("2026.08.19", nil))

		var out bytes.Buffer

		require.NoError(t, addYouTube(ctx, &out, sess, "", noAccount(), unopened))

		added, err := accounts.Find(ctx, sess.Store, "YouTube")
		require.NoError(t, err)

		apply := func(change *edit, opts *options, want string) {
			t.Helper()

			out.Reset()
			require.NoError(t, editSource(ctx, &out, sess, "YouTube", change, opts))
			assert.Contains(t, out.String(), "Updated YouTube ("+want+").\n")
			assertNoSecrets(t, out.String())
		}

		apply(&edit{Cookies: "zen:Work"}, unopened, "cookies from Zen (Work)")
		apply(&edit{Cookies: "Brave"}, unopened, "cookies from Brave")

		fake := googletest.New(t, &googletest.Options{Channel: "nick", Pending: 1})
		google := &edit{Google: true}

		apply(google, googleOptions(t, fake, store, googletest.ClientID, googletest.ClientSecret),
			"cookies from Brave · Google account · nick")
		assert.Contains(t, out.String(), "GQVQ-JKEC")
		assert.Len(t, store.Items(), 3)

		apply(google, googleOptions(t, fake, store), "cookies from Brave · Google account · nick")
		assert.NotContains(t, out.String(), "GQVQ-JKEC", "--google on a source that uses its Google account does nothing")

		apply(&edit{SignIn: true}, googleOptions(t, fake, store), "cookies from Brave · Google account · nick")
		assert.Contains(t, out.String(), "GQVQ-JKEC", "--sign-in signs in again with the kept client")
		assert.Len(t, store.Items(), 3)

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

		found, err := accounts.Find(ctx, sess.Store, "YouTube")
		require.NoError(t, err)
		assert.Equal(t, added.ID, found.ID)
		assert.Equal(t, added.Key(), found.Key())
		assert.Empty(t, found.Fields)
	})
}
