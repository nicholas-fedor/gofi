// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// PKCE is one sign-in's proof key (RFC 7636) and its state:
//   - the verifier, which only gofi holds until it trades the code.
//   - the S256 challenge the sign-in link carries.
//   - the random state the redirect must bring back, which keeps another site from finishing a
//     sign-in gofi did not start.
type PKCE struct {
	// Verifier is the code verifier: 52 characters of base32, 256 random bits.
	Verifier secrets.Secret
	// Challenge is the verifier's S256 challenge.
	Challenge string
	// State is the random value the redirect must carry back.
	State string
}

// ChallengeMethod is the only PKCE method gofi uses.
const ChallengeMethod = "S256"

// NewPKCE returns a fresh verifier, its challenge and a fresh state.
//
// Returns:
//   - PKCE: the proof key and the state.
func NewPKCE() PKCE {
	verifier := rand.Text() + rand.Text()

	return PKCE{Verifier: secrets.New(verifier), Challenge: Challenge(verifier), State: rand.Text()}
}

// Challenge returns the S256 challenge of a verifier: the unpadded base64url of its SHA-256.
//
// Parameters:
//   - verifier: the code verifier.
//
// Returns:
//   - string: the challenge.
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))

	return base64.RawURLEncoding.EncodeToString(sum[:])
}
