// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// answerReads sends a call's requests and bounds each one. It keeps the first failure to read an
// answer, because x/oauth2 tells of that failure in its own words alone, without the cause.
type answerReads struct {
	// base sends the requests.
	base http.RoundTripper
	// call is the call's context.
	//
	// Each request's context comes from it. x/oauth2 sends some requests without it, such as a
	// device sign-in's start. It sends the checks of a device sign-in with a context that ends when
	// the code expires, and a check under way finishes instead, so Google tells of the code's end
	// itself.
	call context.Context //nolint:containedctx // Each request of the call ends with the call.
	// failure is the first failure to read an answer, or nil.
	failure error
}

// answerBody is an answer's body that keeps the first failure of its reads for the call, and ends
// its request once it is read or closed.
type answerBody struct {
	io.ReadCloser

	// reads keeps the failure.
	reads *answerReads
	// release ends the request's context.
	release context.CancelFunc
}

// Call makes one call of golang.org/x/oauth2 to a service's OAuth endpoints, such as a renewal or
// the wait of a device sign-in, with its requests going through client. Each one ends within 30
// seconds, or when ctx ends.
//
// Parameters:
//   - ctx: bounds the call.
//   - client: sends the requests, such as a client from [httpx.Guard].
//   - service: the service's name in errors, such as Google.
//   - call: the call. It sends its requests through the client its context carries.
//   - answer: turns the call's other failures into the service's errors. Those are the service's
//     error answers, each a [*oauth2.RetrieveError], and x/oauth2's own words for an answer it
//     cannot read, which may quote the answer.
//
// Returns:
//   - T: what the call returns.
//   - error: the cause of ctx for a call ctx ended, the failure to read an answer, the request
//     failure with its URL redacted, or what answer makes of the call's failure.
//
//nolint:ireturn // T is what the call returns, such as a token, not an interface.
func Call[T any](
	ctx context.Context, client *http.Client, service string, call func(ctx context.Context) (T, error),
	answer func(err error) error,
) (T, error) {
	reads := &answerReads{base: client.Transport, call: ctx, failure: nil}
	if reads.base == nil {
		reads.base = http.DefaultTransport
	}

	sender := *client

	sender.Transport = reads

	value, err := call(context.WithValue(ctx, oauth2.HTTPClient, &sender))

	var zero T

	switch {
	case err == nil:
		return value, nil
	case ctx.Err() != nil:
		return zero, fmt.Errorf("reach %s: %w", service, context.Cause(ctx))
	case reads.failure != nil:
		return zero, fmt.Errorf("read %s's answer: %w", service, httpx.Redact(reads.failure))
	default:
		if _, sent := errors.AsType[*url.Error](err); sent {
			return zero, fmt.Errorf("reach %s: %w", service, httpx.Redact(err))
		}

		return zero, answer(err)
	}
}

// RoundTrip sends the request, bounded by 30 seconds and by the call. Its answer comes back with a
// body that tells its failures. The request's own context gives way to the call's.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the answer.
//   - error: the request failure.
func (a *answerReads) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, release := context.WithTimeout(a.call, httpx.APITimeout)

	resp, err := a.base.RoundTrip(req.WithContext(ctx))
	if err != nil {
		release()

		return nil, err //nolint:wrapcheck // A RoundTripper hands back its base's failure as it is.
	}

	resp.Body = &answerBody{ReadCloser: resp.Body, reads: a, release: release}

	return resp, nil
}

// Close ends the request and closes the body.
//
// Returns:
//   - error: the body's failure to close.
func (b *answerBody) Close() error {
	b.release()

	return b.ReadCloser.Close() //nolint:wrapcheck // A body hands back its failure to close as it is.
}

// Read reads the body, and keeps the first failure that is not the body's end. The request ends at
// the body's end or at the failure.
//
// Parameters:
//   - buf: the buffer to fill.
//
// Returns:
//   - int: the count of bytes read.
//   - error: [io.EOF] at the body's end, or the read's failure, both unwrapped.
func (b *answerBody) Read(buf []byte) (int, error) {
	count, err := b.ReadCloser.Read(buf)
	if err != nil {
		if !errors.Is(err, io.EOF) && b.reads.failure == nil {
			b.reads.failure = err
		}

		b.release()
	}

	return count, err //nolint:wrapcheck // A body hands back its reads' io.EOF and failures as they are.
}
