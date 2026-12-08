// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

// roundTrip sends a request, as an [http.RoundTripper] does.
type roundTrip func(req *http.Request) (*http.Response, error)

// RoundTrip sends the request.
func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// testConfig returns a client of a token endpoint and a device endpoint at example.com.
//
// Returns:
//   - *oauth2.Config: the client.
func testConfig() *oauth2.Config {
	return &oauth2.Config{
		ClientID: "id", ClientSecret: "secret",
		Endpoint: oauth2.Endpoint{
			AuthURL: "", DeviceAuthURL: "https://example.com/device?key=k", TokenURL: "https://example.com/token?key=k",
			AuthStyle: oauth2.AuthStyleInParams,
		},
		RedirectURL: "", Scopes: nil,
	}
}

// refresh renews a refresh token through config, as a call of [Call].
//
// Parameters:
//   - ctx: the call's context, which carries the HTTP client.
//
// Returns:
//   - *oauth2.Token: the answer.
//   - error: the call's failure.
func refresh(ctx context.Context) (*oauth2.Token, error) {
	spent := &oauth2.Token{AccessToken: "", TokenType: "", RefreshToken: "r", Expiry: time.Time{}, ExpiresIn: 0}

	return testConfig().TokenSource(ctx, spent).Token()
}

// answering returns an HTTP client that answers every request with status and body.
//
// Parameters:
//   - status: the HTTP status.
//   - body: the answer.
//
// Returns:
//   - *http.Client: the client.
func answering(status int, body io.Reader) *http.Client {
	return &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(body),
			Request: req,
		}, nil
	})}
}

// TestCall covers how a call reads its outcomes:
//   - an answer with an access token is the call's result.
//   - an error answer goes to the service's reading as a [*oauth2.RetrieveError].
//   - an answer x/oauth2 cannot read goes there in x/oauth2's own words.
//   - a body that fails to read keeps its cause, rather than x/oauth2's words.
//   - the failure of a request has the service's name and leaves out the query.
//   - a call whose context ends keeps the context's cause.
func TestCall(t *testing.T) {
	t.Parallel()

	refused := errors.New("refused")
	answer := func(err error) error {
		if _, ok := errors.AsType[*oauth2.RetrieveError](err); ok {
			return refused
		}

		return errors.New("unreadable")
	}

	token, err := Call(t.Context(), answering(http.StatusOK, strings.NewReader(`{"access_token":"a"}`)), "Svc",
		refresh, answer)
	require.NoError(t, err)
	assert.Equal(t, "a", token.AccessToken)

	_, err = Call(t.Context(), answering(http.StatusBadRequest, strings.NewReader(`{"error":"invalid_grant"}`)),
		"Svc", refresh, answer)
	require.ErrorIs(t, err, refused)

	_, err = Call(t.Context(), answering(http.StatusOK, strings.NewReader(`{}`)), "Svc", refresh, answer)
	require.EqualError(t, err, "unreadable")

	reset := errors.New("connection reset")

	_, err = Call(t.Context(), answering(http.StatusOK, iotest.ErrReader(reset)), "Svc", refresh, answer)
	require.ErrorIs(t, err, reset)
	assert.Equal(t, "read Svc's answer: connection reset", err.Error())

	unreachable := errors.New("unreachable")
	broken := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return nil, unreachable
	})}

	_, err = Call(t.Context(), broken, "Svc", refresh, answer)
	require.ErrorIs(t, err, unreachable)
	assert.Equal(t, `reach Svc: Post "https://example.com/token": unreachable`, err.Error())

	stop := errors.New("stopped")
	ending, cancel := context.WithCancelCause(t.Context())
	midBody := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		cancel(stop)

		return &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{},
			Body: io.NopCloser(iotest.ErrReader(errors.New("closed connection"))), Request: req,
		}, nil
	})}

	_, err = Call(ending, midBody, "Svc", refresh, answer)
	require.ErrorIs(t, err, stop)
	assert.Equal(t, "reach Svc: stopped", err.Error())
}

// TestCallEndsRequests covers the bound of each request:
//   - 30 seconds for one the server never answers.
//   - the call's end for one x/oauth2 sends without the call's context, as it sends a device
//     sign-in's start.
//
// A request whose own context ended while the call's lives still runs, as a device sign-in's
// check under way at the code's expiry does. The clock is the fake one of a synctest bubble.
func TestCallEndsRequests(t *testing.T) {
	t.Parallel()

	// hanging answers no request until the request's context ends.
	hanging := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()

		return nil, context.Cause(req.Context())
	})}

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()

		_, err := Call(t.Context(), hanging, "Svc", refresh, func(err error) error { return err })
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, 30*time.Second, time.Since(start))
	})

	synctest.Test(t, func(t *testing.T) {
		stop := errors.New("stopped")
		ctx, cancel := context.WithCancelCause(t.Context())

		time.AfterFunc(time.Second, func() { cancel(stop) })

		_, err := Call(ctx, hanging, "Svc", func(ctx context.Context) (*oauth2.DeviceAuthResponse, error) {
			return testConfig().DeviceAuth(ctx)
		}, func(err error) error { return err })
		require.ErrorIs(t, err, stop)
	})

	answered := answering(http.StatusOK, strings.NewReader(`{"access_token":"a"}`))

	token, err := Call(t.Context(), answered, "Svc", func(ctx context.Context) (*oauth2.Token, error) {
		ended, cancel := context.WithCancel(ctx)
		cancel()

		return refresh(ended)
	}, func(err error) error { return err })
	require.NoError(t, err)
	assert.Equal(t, "a", token.AccessToken)
}
