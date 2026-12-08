// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin/oauth"
)

// deviceSignIn is a device sign-in waiting for the user to enter its code at Google's device page.
type deviceSignIn struct {
	// Expires is when the code stops working.
	Expires time.Time
	// code is the device code, which only the token endpoint sees.
	code secrets.Secret
	// UserCode is the code the user enters, as Google gives it, such as GQVQ-JKEC.
	UserCode string
	// URL is the page where the user enters it, such as https://www.google.com/device.
	URL string
	// interval is how long to wait between checks, as Google asks, in whole seconds.
	interval time.Duration
}

// Device sign-in timing.
const (
	// defaultInterval is how long to wait between checks when Google does not say, as RFC 8628
	// asks.
	defaultInterval = 5 * time.Second
	// defaultLife is how long a code is valid when Google does not say.
	defaultLife = 30 * time.Minute
)

// startDevice starts a device sign-in with the youtube.readonly scope alone.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - *deviceSignIn: the sign-in, with the code to show the user.
//   - error: a refusal of the OAuth client, a failure for an answer gofi cannot read, or the call
//     failure.
func (c *Client) startDevice(ctx context.Context) (*deviceSignIn, error) {
	answer, err := oauth.Call(ctx, c.http, service, func(ctx context.Context) (*oauth2.DeviceAuthResponse, error) {
		return c.config.DeviceAuth(ctx)
	}, func(err error) error { return oauthFailure(err, errCodeExpired) })
	if err != nil {
		return nil, fmt.Errorf("start the Google sign-in: %w", err)
	}

	if answer.DeviceCode == "" || answer.UserCode == "" {
		return nil, fmt.Errorf("start the Google sign-in: %w: no code", errBadResponse)
	}

	// An expires_in too long for a Duration wraps into a time already past, and one left out
	// gives none. Both get the default.
	expires := answer.Expiry
	if !expires.After(time.Now()) {
		expires = time.Now().Add(defaultLife)
	}

	// x/oauth2 counts the interval in whole seconds. One longer than about 68 years, the range of
	// an int32, gets the default, so no count wraps once counted as a Duration.
	interval := defaultInterval
	if answer.Interval > 0 && answer.Interval <= math.MaxInt32 {
		interval = time.Duration(answer.Interval) * time.Second
	}

	return &deviceSignIn{
		Expires: expires, code: secrets.New(answer.DeviceCode), UserCode: answer.UserCode,
		URL: firstOf(answer.VerificationURI, DevicePage), interval: interval,
	}, nil
}

// waitDevice checks whether the user approved the sign-in until the user approves or refuses it, the
// code expires or ctx ends. It waits between checks as long as Google asks, and 5 seconds longer
// each time Google asks to check less often, as RFC 8628 section 3.5 has it.
//
// Parameters:
//   - ctx: bounds the wait.
//   - device: the sign-in.
//
// Returns:
//   - oauth.Token: the tokens, with the refresh token to keep.
//   - error: a failure for a sign-in the user denied, a failure for an expired code, a refusal of
//     the OAuth client, a failure for an answer gofi cannot read, the cause of ctx, or the call
//     failure.
func (c *Client) waitDevice(ctx context.Context, device *deviceSignIn) (oauth.Token, error) {
	// x/oauth2 ends the wait at Expiry, and checks once every Interval seconds.
	auth := &oauth2.DeviceAuthResponse{
		DeviceCode: device.code.Reveal(), UserCode: device.UserCode, VerificationURI: device.URL,
		VerificationURIComplete: "", Expiry: device.Expires, Interval: int64(device.interval / time.Second),
	}

	token, err := oauth.Call(ctx, c.http, service, func(ctx context.Context) (*oauth2.Token, error) {
		return c.config.DeviceAccessToken(ctx, auth)
	}, func(err error) error {
		// A wait that lasts longer than the code is valid ends without an answer.
		if _, answered := errors.AsType[*oauth2.RetrieveError](err); !answered && !time.Now().Before(device.Expires) {
			return errCodeExpired
		}

		return oauthFailure(err, errCodeExpired)
	})
	if err != nil {
		if ctx.Err() != nil {
			return oauth.Token{}, fmt.Errorf("wait for the Google sign-in: %w", context.Cause(ctx))
		}

		return oauth.Token{}, fmt.Errorf("finish the Google sign-in: %w", err)
	}

	if token.RefreshToken == "" {
		return oauth.Token{}, fmt.Errorf("finish the Google sign-in: %w: no refresh token", errBadResponse)
	}

	return oauth.TokenOf(token), nil
}
