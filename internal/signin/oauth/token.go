// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"time"

	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Token is what a service gives for a sign-in or a renewal. The access token is kept in memory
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

// newToken returns the tokens of a token endpoint's answer, as RFC 6749 section 5.1 lays it out.
// The access token lasts expiresIn seconds from now. An answer whose expires_in counts no
// lifetime, such as a negative count, gets an hour.
//
// Parameters:
//   - access: the answer's access_token.
//   - refresh: the answer's refresh_token, or "" when it gave none.
//   - expiresIn: the answer's expires_in, or 0 when it gave none.
//
// Returns:
//   - Token: the tokens, with an empty refresh token when the answer gave none.
func newToken(access, refresh string, expiresIn int) Token {
	life := seconds(expiresIn, defaultLifetime)

	token := Token{Expires: time.Now().Add(life), Access: secrets.New(access), Refresh: secrets.Secret{}}
	if refresh != "" {
		token.Refresh = secrets.New(refresh)
	}

	return token
}

// Renew spends a refresh token at a service's token endpoint for a new access token and the
// refresh token that replaces it, through [Call].
//
// When the service's answer gives no refresh token, x/oauth2 gives the one it sent, and so does
// the token Renew returns.
//
// Parameters:
//   - ctx: bounds the call.
//   - client: sends the requests, such as a client from [httpx.Guard].
//   - config: the OAuth client and the service's token endpoint.
//   - service: the service's name in errors, such as Google.
//   - refresh: the refresh token.
//   - signedOut: the service's error for a refresh token it no longer accepts.
//   - answer: turns the service's error answers into its errors, as [Call] takes them, with
//     signedOut as the error for an invalid_grant.
//
// Returns:
//   - Token: the new tokens.
//   - error: signedOut for an empty refresh token, or what [Call] returns, each wrapped to say
//     it renewed the service's sign-in.
func Renew(
	ctx context.Context, client *http.Client, config *oauth2.Config, service string, refresh secrets.Secret,
	signedOut error, answer func(err, grant error) error,
) (Token, error) {
	if refresh.Empty() {
		return Token{}, fmt.Errorf("renew the %s sign-in: %w: no refresh token", service, signedOut)
	}

	spent := &oauth2.Token{
		AccessToken: "", TokenType: "", RefreshToken: refresh.Reveal(), Expiry: time.Time{}, ExpiresIn: 0,
	}

	token, err := Call(ctx, client, service, func(ctx context.Context) (*oauth2.Token, error) {
		return config.TokenSource(ctx, spent).Token()
	}, func(err error) error { return answer(err, signedOut) })
	if err != nil {
		return Token{}, fmt.Errorf("renew the %s sign-in: %w", service, err)
	}

	return TokenOf(token), nil
}

// TokenOf returns the tokens of a token endpoint's answer as golang.org/x/oauth2 reads it. The
// access token lasts the seconds of the answer's own expires_in, so a count too long for a
// [time.Duration] gets an hour. The lifetime x/oauth2 parses would cap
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

	return newToken(token.AccessToken, token.RefreshToken, count)
}

// seconds returns a count of seconds an OAuth answer gives as a time, such as the expires_in of a
// token or the interval of a device sign-in. An answer that leaves a count out reads as 0, which
// gives the fallback. A negative count gives the fallback too, as does one too long for a
// [time.Duration], about 292 years. A server's number then never wraps into a negative wait or a
// time already past.
//
// Parameters:
//   - count: the count of seconds.
//   - fallback: the time when count gives none.
//
// Returns:
//   - [time.Duration]: the time.
func seconds(count int, fallback time.Duration) time.Duration {
	span, ok := audio.FrameTime(int64(count), 1)
	if !ok || span == 0 {
		return fallback
	}

	return span
}
