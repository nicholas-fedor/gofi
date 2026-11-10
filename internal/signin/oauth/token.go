// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"math"
	"time"

	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Token is what a service gives for a sign-in or a renewal. The access token lives in memory
// alone. The secrets store keeps the refresh token.
type Token struct {
	// Expires is when the access token stops working.
	Expires time.Time
	// Access is the access token.
	Access secrets.Secret
	// Refresh is the refresh token, or empty when the answer gave none. A [Refresher] gives
	// the refresh token it sent in place of none.
	Refresh secrets.Secret
}

// Refresher trades a refresh token for new tokens, as a service's token endpoint does.
type Refresher interface {
	// Refresh trades refresh for a new access token.
	//
	// Parameters:
	//   - ctx: bounds the call.
	//   - refresh: the refresh token.
	//
	// Returns:
	//   - Token: the new tokens, with the refresh token that replaced refresh, or refresh itself
	//     when the service gave none.
	//   - error: the call failure, such as a refresh token the service no longer accepts.
	Refresh(ctx context.Context, refresh secrets.Secret) (Token, error)
}

// Reading a token endpoint's answer.
const (
	// defaultLifetime is how long an access token lasts when the token endpoint's answer does not
	// say. It is about the lifetime Google and SoundCloud give their access tokens.
	defaultLifetime = time.Hour
	// expiresIn is the answer's count of seconds the access token lasts.
	expiresIn = "expires_in"
)

// NewToken returns the tokens of a token endpoint's answer, as RFC 6749 section 5.1 lays it out.
// The access token lasts expiresIn seconds from now, read as [Seconds] reads them. An answer
// whose expires_in does not count a lifetime gets an hour.
//
// Parameters:
//   - access: the answer's access_token.
//   - refresh: the answer's refresh_token, or "" when it gave none.
//   - expiresIn: the answer's expires_in, or 0 when it gave none.
//
// Returns:
//   - Token: the tokens, with an empty refresh token when the answer gave none.
func NewToken(access, refresh string, expiresIn int) Token {
	life := Seconds(expiresIn, defaultLifetime)

	token := Token{Expires: time.Now().Add(life), Access: secrets.New(access), Refresh: secrets.Secret{}}
	if refresh != "" {
		token.Refresh = secrets.New(refresh)
	}

	return token
}

// TokenOf returns the tokens of a token endpoint's answer as golang.org/x/oauth2 reads it. The
// access token lasts the seconds of the answer's own expires_in, read as [NewToken] reads them,
// so a count too long for a [time.Duration] gets an hour. The lifetime x/oauth2 parses would cap
// such a count at about 68 years instead.
//
// Parameters:
//   - token: the answer, as [oauth2.Config] reads it.
//
// Returns:
//   - Token: the tokens, with an empty refresh token when the answer gave none.
func TokenOf(token *oauth2.Token) Token {
	count := 0

	// A JSON answer's numbers read as float64. One past the range of an int gives no count.
	seconds, ok := token.Extra(expiresIn).(float64)
	if ok && seconds > 0 && seconds < math.MaxInt {
		count = int(seconds)
	}

	return NewToken(token.AccessToken, token.RefreshToken, count)
}

// Seconds returns a count of seconds an OAuth answer gives as a time, such as the expires_in of a
// token or the interval of a device sign-in. An answer that leaves a count out reads as 0, which
// gives fallback. So does a negative count, and one too long for a [time.Duration], about 292
// years. No server's number thus wraps into a negative wait or a time already past.
//
// Parameters:
//   - count: the count of seconds.
//   - fallback: the time when count gives none.
//
// Returns:
//   - [time.Duration]: the time.
func Seconds(count int, fallback time.Duration) time.Duration {
	span, ok := audio.FrameTime(int64(count), 1)
	if !ok || span == 0 {
		return fallback
	}

	return span
}
