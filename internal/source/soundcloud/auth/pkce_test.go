// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"net/http"
	"net/url"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestChallenge covers the S256 challenge the sign-in link carries, with RFC 7636's own example.
func TestChallenge(t *testing.T) {
	t.Parallel()

	pkce := PKCE{Verifier: secrets.New("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"), State: "state"}

	link, err := url.Parse(cannedClient(http.DefaultClient).AuthorizeURL(pkce))
	require.NoError(t, err)
	assert.Equal(t, "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", link.Query().Get("code_challenge"))
	assert.Equal(t, "S256", link.Query().Get("code_challenge_method"))
}

// TestNewPKCE covers a fresh proof key: a verifier of 43 unreserved characters within RFC
// 7636's 43 to 128, and a state, each new every time.
func TestNewPKCE(t *testing.T) {
	t.Parallel()

	unreserved := regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

	first, second := NewPKCE(), NewPKCE()

	assert.Regexp(t, unreserved, first.Verifier.Reveal())
	assert.Len(t, first.Verifier.Reveal(), 43)
	assert.NotEmpty(t, first.State)
	assert.NotEqual(t, first.Verifier.Reveal(), second.Verifier.Reveal())
	assert.NotEqual(t, first.State, second.State)
	assert.NotContains(t, first.Verifier.String(), first.Verifier.Reveal(), "the verifier prints redacted")
}
