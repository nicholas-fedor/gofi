// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestChallenge covers the S256 challenge with RFC 7636's own example.
func TestChallenge(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
		Challenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"))
}

// TestNewPKCE covers a fresh proof key: a verifier of 52 unreserved characters within RFC
// 7636's 43 to 128, its challenge, and a state, each new every time.
func TestNewPKCE(t *testing.T) {
	t.Parallel()

	unreserved := regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

	first, second := NewPKCE(), NewPKCE()

	assert.Regexp(t, unreserved, first.Verifier.Reveal())
	assert.Len(t, first.Verifier.Reveal(), 52)
	assert.Equal(t, Challenge(first.Verifier.Reveal()), first.Challenge)
	assert.NotEmpty(t, first.State)
	assert.NotEqual(t, first.Verifier.Reveal(), second.Verifier.Reveal())
	assert.NotEqual(t, first.State, second.State)
	assert.NotContains(t, first.Verifier.String(), first.Verifier.Reveal(), "the verifier prints redacted")
}
