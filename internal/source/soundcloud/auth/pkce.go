// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"crypto/rand"

	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// PKCE is one sign-in's proof key (RFC 7636) and its state:
//   - the verifier, which only gofi holds until it trades the code. The sign-in link carries its
//     S256 challenge.
//   - the random state the redirect must bring back, which keeps another site from finishing a
//     sign-in gofi did not start.
type PKCE struct {
	// Verifier is the code verifier: 43 characters of base64url, 256 random bits.
	Verifier secrets.Secret
	// State is the random value the redirect must carry back.
	State string
}

// NewPKCE returns a fresh verifier and a fresh state.
//
// Returns:
//   - PKCE: the proof key and the state.
func NewPKCE() PKCE {
	return PKCE{Verifier: secrets.New(oauth2.GenerateVerifier()), State: rand.Text()}
}
