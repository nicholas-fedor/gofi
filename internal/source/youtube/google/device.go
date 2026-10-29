// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/nicholas-fedor/gofi/internal/oauth"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"
)

// Device is a device sign-in waiting for the user to enter its code at Google's device page.
type Device struct {
	// Expires is when the code stops working.
	Expires time.Time
	// code is the device code, which only the token endpoint sees.
	code secrets.Secret
	// UserCode is the code the user enters, as Google gives it, such as GQVQ-JKEC.
	UserCode string
	// URL is the page where the user enters it, such as https://www.google.com/device.
	URL string
	// interval is how long to wait between checks, as Google asks.
	interval time.Duration
	// step is how much longer to wait between checks each time Google asks to check less often.
	step time.Duration
}

// deviceAnswer is the answer that starts a device sign-in.
//
//nolint:tagliatelle // The fields match Google's device answer.
type deviceAnswer struct {
	// DeviceCode identifies the sign-in to the token endpoint.
	DeviceCode string `json:"device_code"`
	// UserCode is the code the user enters.
	UserCode string `json:"user_code"`
	// VerificationURL is where the user enters it. Google names it verification_url, not the
	// verification_uri of RFC 8628.
	VerificationURL string `json:"verification_url"`
	// ExpiresIn is how many seconds the codes stay valid.
	ExpiresIn int `json:"expires_in"`
	// Interval is how many seconds to wait between checks.
	Interval int `json:"interval"`
}

// Device sign-in timing and values.
const (
	// defaultInterval is how long to wait between checks when Google does not say, as RFC 8628
	// asks.
	defaultInterval = 5 * time.Second
	// slowDownStep is how much longer to wait each time Google asks to check less often, as RFC
	// 8628 asks.
	slowDownStep = 5 * time.Second
	// defaultLife is how long a code stays valid when Google does not say.
	defaultLife = 30 * time.Minute
	// grantDevice is the grant type of a device code.
	grantDevice = "urn:ietf:params:oauth:grant-type:device_code"
)

// StartDevice starts a device sign-in with the youtube.readonly scope alone.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - *Device: the sign-in, with the code to show the user.
//   - error: [youtubekind.ErrInvalidClient], [ErrBadResponse], or the call failure.
func (c *Client) StartDevice(ctx context.Context) (*Device, error) {
	form := url.Values{"client_id": {c.id.Reveal()}, "scope": {Scope}}

	var answer deviceAnswer

	err := c.postForm(ctx, c.device, form, &answer)
	if err != nil {
		return nil, fmt.Errorf("start the Google sign-in: %w", oauthFailure(err, youtubekind.ErrCodeExpired))
	}

	if answer.DeviceCode == "" || answer.UserCode == "" {
		return nil, fmt.Errorf("start the Google sign-in: %w: no code", ErrBadResponse)
	}

	interval := defaultInterval
	if answer.Interval > 0 {
		interval = time.Duration(answer.Interval) * time.Second
	}

	life := defaultLife
	if answer.ExpiresIn > 0 {
		life = time.Duration(answer.ExpiresIn) * time.Second
	}

	return &Device{
		Expires: time.Now().Add(life), code: secrets.New(answer.DeviceCode), UserCode: answer.UserCode,
		URL: firstOf(answer.VerificationURL, youtubekind.DevicePage), interval: interval, step: slowDownStep,
	}, nil
}

// Wait checks whether the user approved the sign-in until the user approves or refuses it, the
// code expires or ctx ends. It waits between checks as long as Google asks, and longer each time
// Google asks to check less often.
//
// Parameters:
//   - ctx: bounds the wait.
//   - device: the sign-in.
//   - poll: how long to wait between checks, or 0 for as long as Google asks.
//
// Returns:
//   - oauth.Token: the tokens, with the refresh token to keep.
//   - error: [youtubekind.ErrDenied], [youtubekind.ErrCodeExpired], [youtubekind.ErrInvalidClient],
//     the cause of ctx, or the call failure.
func (c *Client) Wait(ctx context.Context, device *Device, poll time.Duration) (oauth.Token, error) {
	interval := device.interval
	if poll > 0 {
		interval = poll
	}

	timer := time.NewTimer(interval)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return oauth.Token{}, fmt.Errorf("wait for the Google sign-in: %w", context.Cause(ctx))
		case <-timer.C:
		}

		if !time.Now().Before(device.Expires) {
			return oauth.Token{}, youtubekind.ErrCodeExpired
		}

		token, err := c.claim(ctx, device)

		switch {
		case err == nil:
			return token, nil
		case errors.Is(err, errPending):
			// The user has not approved the sign-in yet.
		case errors.Is(err, errSlowDown):
			interval += device.step
		default:
			return oauth.Token{}, fmt.Errorf("finish the Google sign-in: %w", err)
		}

		timer.Reset(interval)
	}
}

// claim asks the token endpoint once whether the user approved the sign-in.
//
// Parameters:
//   - ctx: bounds the call.
//   - device: the sign-in.
//
// Returns:
//   - oauth.Token: the tokens.
//   - error: a sign-in still waiting for approval, a request to check less often,
//     [youtubekind.ErrDenied], [youtubekind.ErrCodeExpired], [youtubekind.ErrInvalidClient], or
//     the call failure.
func (c *Client) claim(ctx context.Context, device *Device) (oauth.Token, error) {
	form := url.Values{
		"client_id": {c.id.Reveal()}, "client_secret": {c.secret.Reveal()}, "device_code": {device.code.Reveal()},
		"grant_type": {grantDevice},
	}

	token, err := c.exchange(ctx, form, youtubekind.ErrCodeExpired)
	if err != nil {
		return oauth.Token{}, err
	}

	if token.Refresh.Empty() {
		return oauth.Token{}, fmt.Errorf("finish the Google sign-in: %w: no refresh token", ErrBadResponse)
	}

	return token, nil
}
