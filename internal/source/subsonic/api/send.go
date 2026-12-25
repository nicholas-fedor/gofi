// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// Encoding is where a request puts its parameters.
type Encoding int

// Encodings.
const (
	// InQuery sends the parameters in the URL's query, which every Subsonic server takes.
	InQuery Encoding = iota
	// InForm sends them as a form in a POST body, which a server with the OpenSubsonic formPost
	// extension takes. A long list of IDs fits there when it would not fit in a URL.
	InForm
)

// call runs one API method and decodes its response.
//
// Parameters:
//   - ctx: bounds the call.
//   - method: the method name, such as ping.
//   - params: the method's parameters, or nil.
//
// Returns:
//   - *response: the decoded response, with the HTTP response headers.
//   - error: an [*APIError], an error for a response that is not Subsonic JSON, or the redacted
//     transport failure.
func (c *Client) call(ctx context.Context, method string, params url.Values) (*response, error) {
	resp, err := c.get(ctx, method, params)
	if err != nil {
		return nil, err
	}

	defer func() { _ = resp.Body.Close() }()

	decoded, err := decodeResponse(resp.Body, method)
	if err != nil {
		return nil, err
	}

	decoded.header = resp.Header

	return decoded, nil
}

// get sends one signed request with JSON responses asked for.
//
// Parameters:
//   - ctx: bounds the request.
//   - method: the method name.
//   - params: the method's parameters, or nil.
//
// Returns:
//   - *[http.Response]: the response. The caller closes its body.
//   - error: the redacted transport failure, or the failure of a response whose status is an error.
func (c *Client) get(ctx context.Context, method string, params url.Values) (*http.Response, error) {
	resp, err := c.send(ctx, method, params)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, statusFailure(resp, method)
	}

	return resp, nil
}

// send sends one signed request with JSON responses asked for, whatever status it gets back. A
// failure's URL is redacted before it is returned, because the signature goes in the query.
//
// Parameters:
//   - ctx: bounds the request.
//   - method: the method name.
//   - params: the method's parameters, or nil.
//
// Returns:
//   - *[http.Response]: the response. The caller closes its body.
//   - error: the redacted transport failure.
func (c *Client) send(ctx context.Context, method string, params url.Values) (*http.Response, error) {
	return c.sendWith(ctx, method, params, nil)
}

// sendWith sends one signed request with extra headers, such as a Range header, whatever status it
// gets back. A failure's URL is redacted before it is returned, because the signature goes in the
// query.
//
// Parameters:
//   - ctx: bounds the request.
//   - method: the method name.
//   - params: the method's parameters, or nil.
//   - header: the extra headers, or nil.
//
// Returns:
//   - *[http.Response]: the response. The caller closes its body.
//   - error: the redacted transport failure.
func (c *Client) sendWith(
	ctx context.Context, method string, params url.Values, header http.Header,
) (*http.Response, error) {
	query, err := c.signed(params)
	if err != nil {
		return nil, err
	}

	target := c.base.JoinPath("rest", url.PathEscape(method))

	target.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, httpx.Redact(err))
	}

	maps.Copy(req.Header, header)

	return c.do(req, method)
}

// post sends one signed request with its parameters and the signature as a form in a POST body,
// with JSON responses asked for.
//
// Parameters:
//   - ctx: bounds the request.
//   - method: the method name.
//   - params: the method's parameters, or nil.
//
// Returns:
//   - *[http.Response]: the response. The caller closes its body.
//   - error: the redacted transport failure, or the failure of a response whose status is an error.
func (c *Client) post(ctx context.Context, method string, params url.Values) (*http.Response, error) {
	form, err := c.signed(params)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, c.base.JoinPath("rest", url.PathEscape(method)).String(),
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, httpx.Redact(err))
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.do(req, method)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, statusFailure(resp, method)
	}

	return resp, nil
}

// write runs one API method that changes something on the server, and decodes its response.
//
// Parameters:
//   - ctx: bounds the call.
//   - via: where the request puts its parameters.
//   - method: the method name, such as updatePlaylist.
//   - params: the method's parameters.
//
// Returns:
//   - *response: the decoded response, without the HTTP response headers.
//   - error: an [*APIError], an error for a response that is not Subsonic JSON, or the redacted
//     transport failure.
func (c *Client) write(ctx context.Context, via Encoding, method string, params url.Values) (*response, error) {
	if via != InForm {
		return c.call(ctx, method, params)
	}

	resp, err := c.post(ctx, method, params)
	if err != nil {
		return nil, err
	}

	defer func() { _ = resp.Body.Close() }()

	return decodeResponse(resp.Body, method)
}

// signed returns a request's parameters with the API version, the client name, the JSON format, and
// the signature added.
//
// Parameters:
//   - params: the method's parameters, or nil.
//
// Returns:
//   - [url.Values]: the parameters to send, in a new map.
//   - error: the failure to sign them.
func (c *Client) signed(params url.Values) (url.Values, error) {
	query := url.Values{}
	maps.Copy(query, params)

	query.Set("v", apiVersion)
	query.Set("c", build.Name)
	query.Set("f", "json")

	err := c.auth.apply(query)
	if err != nil {
		return nil, err
	}

	return query, nil
}

// do sends a request. A failure's URL is redacted before it is returned, because the signature can
// be in the query.
//
// Parameters:
//   - req: the request.
//   - method: the method name, for errors.
//
// Returns:
//   - *[http.Response]: the response. The caller closes its body.
//   - error: the redacted transport failure.
func (c *Client) do(req *http.Request, method string) (*http.Response, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, httpx.Redact(err))
	}

	return resp, nil
}

// decodeResponse reads a Subsonic JSON response.
//
// Parameters:
//   - body: the response body.
//   - method: the method name, for errors.
//
// Returns:
//   - *response: the response.
//   - error: an [*APIError] when the server reported one, an error for a body that is not Subsonic JSON, or
//     the failure to read the body. That is [io.ErrUnexpectedEOF] for a body that ends before its JSON does.
func decodeResponse(body io.Reader, method string) (*response, error) {
	var env envelope

	err := json.NewDecoder(httpx.LimitJSON(io.LimitReader(body, maxResponse), maxValues)).Decode(&env)

	_, malformed := errors.AsType[*json.SyntaxError](err)
	_, mistyped := errors.AsType[*json.UnmarshalTypeError](err)

	switch {
	case malformed, mistyped:
		return nil, fmt.Errorf("%s: %w", method, errBadResponse)
	case errors.Is(err, io.EOF):
		// A caller would take a bare end of file for the end of a stream.
		return nil, fmt.Errorf("%s: read the answer: %w", method, io.ErrUnexpectedEOF)
	case err != nil:
		return nil, fmt.Errorf("%s: read the answer: %w", method, err)
	case env.Response.Error != nil:
		return nil, fmt.Errorf("%s: %w", method, env.Response.Error)
	case env.Response.Status != statusOK:
		return nil, fmt.Errorf("%s: %w", method, errBadResponse)
	default:
		return &env.Response, nil
	}
}

// statusFailure reads the failure of a response whose status is an error, and closes its body.
//
// A server may send its Subsonic error along with the status, and then the error's code says what
// failed. Without one, HTTP 401 means the server or a proxy in front of it refused the credentials.
//
// Parameters:
//   - resp: the response.
//   - method: the method name, for errors.
//
// Returns:
//   - error: the [*APIError] the server sent, a refusal of the credentials for HTTP 401, or a
//     failure with the status for an answer that is not Subsonic's.
func statusFailure(resp *http.Response, method string) error {
	defer func() { _ = resp.Body.Close() }()

	_, err := decodeResponse(resp.Body, method)

	apiErr, sent := errors.AsType[*APIError](err)
	if sent {
		return fmt.Errorf("%s: %w", method, apiErr)
	}

	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("%s: %w: %w", method, errBadCredentials, cause.Status(resp.StatusCode))
	}

	return fmt.Errorf("%s: %w: %w", method, errBadResponse, cause.Status(resp.StatusCode))
}

// markLacked marks the failure of a call as [cause.NotFound] when the server does not have the method. The API
// has no error code for that. Some servers send HTTP 501. Some send the generic error 0, which can also mean
// that the method failed. Others send a page that is not Subsonic's.
//
// HTTP 404, HTTP 410, and error 70 are a [cause.NotFound] already.
//
// Parameters:
//   - err: the call failure.
//
// Returns:
//   - error: the failure, marked when the server lacks the method.
func markLacked(err error) error {
	refusal, refused := errors.AsType[*APIError](err)
	status, failed := errors.AsType[*cause.StatusError](err)

	switch {
	case refused && refusal.Code == codeGeneric,
		failed && status.Code == http.StatusNotImplemented,
		!failed && errors.Is(err, errBadResponse):
		return cause.Mark(err, cause.NotFound)
	default:
		return err
	}
}
