// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Key is this gofi's device key, which plex.tv ties the account to.
type Key struct {
	// id names the key to plex.tv.
	id string
	// private signs device JWTs.
	private ed25519.PrivateKey
}

// jwk is a public key in JSON Web Key form.
type jwk struct {
	// Kty is the key type, OKP for Ed25519.
	Kty string `json:"kty"`
	// Crv is the curve.
	Crv string `json:"crv"`
	// X is the public key, base64url without padding.
	X string `json:"x"`
	// Kid is the key ID.
	Kid string `json:"kid"`
	// Alg is the signing algorithm.
	Alg string `json:"alg"`
	// Use is what the key is for.
	Use string `json:"use"`
}

// JWT constants.
const (
	// audience is the party device JWTs are for.
	audience = "plex.tv"
	// jwtLifetime is how long a device JWT is valid.
	jwtLifetime = 5 * time.Minute
	// keyIDChars is the length of a key ID.
	keyIDChars = 32
	// curve names the key's curve in its JWK.
	curve = "Ed25519"
)

// ErrBadKey is returned for a stored key that is not an Ed25519 seed.
var ErrBadKey = errors.New("the stored Plex device key is not valid (remove and add the source again)")

// NewKey makes a new device key.
//
// Returns:
//   - Key: the key.
//   - error: the random source failure.
func NewKey() (Key, error) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return Key{}, fmt.Errorf("make device key: %w", err)
	}

	return keyOf(private), nil
}

// KeyFromSecret rebuilds a key from what [Key.Secret] stored.
//
// Parameters:
//   - seed: the stored seed.
//
// Returns:
//   - Key: the key.
//   - error: [ErrBadKey].
func KeyFromSecret(seed secrets.Secret) (Key, error) {
	raw, err := base64.RawURLEncoding.DecodeString(seed.Reveal())
	if err != nil || len(raw) != ed25519.SeedSize {
		return Key{}, ErrBadKey
	}

	return keyOf(ed25519.NewKeyFromSeed(raw)), nil
}

// ID returns the key ID plex.tv knows the key by.
//
// Returns:
//   - string: the key ID.
func (k *Key) ID() string {
	return k.id
}

// Secret returns the key's seed for the secrets store.
//
// Returns:
//   - secrets.Secret: the seed, base64url.
func (k *Key) Secret() secrets.Secret {
	return secrets.New(base64.RawURLEncoding.EncodeToString(k.private.Seed()))
}

// publicJWK returns the public half as a JWK.
//
// Returns:
//   - jwk: the public key.
func (k *Key) publicJWK() jwk {
	return jwk{
		Kty: "OKP", Crv: curve, X: base64.RawURLEncoding.EncodeToString(publicOf(k.private)), Kid: k.id,
		Alg: "EdDSA", Use: "sig",
	}
}

// sign returns a device JWT that proves this gofi to plex.tv.
//
// Parameters:
//   - clientID: the client identifier, which issues the JWT.
//   - extra: more claims, such as a nonce, or nil.
//   - now: the time the JWT is issued.
//
// Returns:
//   - string: the signed JWT.
func (k *Key) sign(clientID string, extra map[string]string, now time.Time) string {
	header := map[string]string{"kid": k.id, "alg": "EdDSA", "typ": "JWT"}

	claims := map[string]any{
		"aud": audience, "iss": clientID, "iat": now.Unix(), "exp": now.Add(jwtLifetime).Unix(),
	}
	for name, value := range extra {
		claims[name] = value
	}

	// Maps of strings and numbers always encode.
	rawHeader, _ := json.Marshal(header)
	rawClaims, _ := json.Marshal(claims) //nolint:errchkjson // A map of strings and numbers always encodes.

	signing := base64.RawURLEncoding.EncodeToString(rawHeader) + "." +
		base64.RawURLEncoding.EncodeToString(rawClaims)
	signature := ed25519.Sign(k.private, []byte(signing))

	return signing + "." + base64.RawURLEncoding.EncodeToString(signature)
}

// keyOf wraps a private key with its ID: the first 32 hex digits of the public key's SHA-256.
//
// Parameters:
//   - private: the private key.
//
// Returns:
//   - Key: the key.
func keyOf(private ed25519.PrivateKey) Key {
	sum := sha256.Sum256(publicOf(private))

	return Key{private: private, id: hex.EncodeToString(sum[:])[:keyIDChars]}
}

// publicOf returns the public half of an Ed25519 private key, which holds it after the seed.
//
// Parameters:
//   - private: the private key.
//
// Returns:
//   - [ed25519.PublicKey]: the public key.
func publicOf(private ed25519.PrivateKey) ed25519.PublicKey {
	return ed25519.PublicKey(private[ed25519.SeedSize:])
}
