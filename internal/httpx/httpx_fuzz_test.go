// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"
)

// Markers that the fuzz target for redirects puts in the credentials of an address, which no error
// may repeat.
const (
	// queryMarker is a query parameter's value.
	queryMarker = "QUERYMARKER"
	// passwordMarker is a password in the user information.
	passwordMarker = "PASSWORDMARKER"
	// fragmentMarker marks the address's fragment.
	fragmentMarker = "FRAGMENTMARKER"
)

// FuzzLimitJSON checks that for valid JSON the reader counts exactly the objects and arrays the
// decoder opens, read whole or a byte at a time. A limit equal to that count then passes the JSON,
// and a limit one lower refuses it.
func FuzzLimitJSON(f *testing.F) {
	for _, seed := range []string{
		`{}`, `[]`, `[{"a":[1,{"b":"}"}]}]`, `"\\\""`, `{"a":"["}`, `[[[[]]]]`, `null`,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		if !json.Valid(data) {
			return
		}

		opened := countOpened(t, data)

		for _, wrap := range []func(io.Reader) io.Reader{
			func(r io.Reader) io.Reader { return r }, iotest.OneByteReader,
		} {
			got, err := io.ReadAll(LimitJSON(wrap(bytes.NewReader(data)), opened))
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("a limit of %d refused %q: %v", opened, data, err)
			}

			if opened == 0 {
				continue
			}

			_, err = io.ReadAll(LimitJSON(wrap(bytes.NewReader(data)), opened-1))
			if !errors.Is(err, errTooManyValues) {
				t.Fatalf("a limit of %d passed %q, which opens %d", opened-1, data, opened)
			}
		}
	})
}

// countOpened returns how many objects and arrays valid JSON opens.
//
// Parameters:
//   - t: the test.
//   - data: the JSON.
//
// Returns:
//   - int: the count.
func countOpened(t *testing.T, data []byte) int {
	t.Helper()

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()

	opened := 0

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return opened
		}

		if err != nil {
			t.Fatalf("decode valid JSON %q: %v", data, err)
		}

		if delim, ok := tok.(json.Delim); ok && (delim == '{' || delim == '[') {
			opened++
		}
	}
}

// FuzzCheckRedirect builds redirect chains from arbitrary addresses and checks both redirect
// policies.
//
// Each fails only with its own sentinels or the loop error, and stops a chain of 10 requests. The
// guarded policy's error never includes the query, the password, or the fragment of an address,
// since each can be a credential.
//
// A redirect the guarded policy allows, the private policy allows too. The private policy refuses
// exactly a step from https to another scheme. A redirect back to the first address is allowed
// unless it leaves https.
//
// The seed corpus holds:
//   - redirects on one server and to another server.
//   - redirects from https to http and from http to https.
//   - redirects to a default and an explicit port.
//   - a redirect to an IPv6 host with a zone.
//   - a chain at the redirect limit.
func FuzzCheckRedirect(f *testing.F) {
	for _, seed := range []struct {
		first, last, target string
		hops                uint8
	}{
		{"https://music.example/rest/ping", "https://music.example/a", "https://music.example/b", 1},
		{"https://music.example/", "https://music.example/", "https://other.example/", 2},
		{"https://music.example/", "https://music.example/", "http://music.example/", 1},
		{"http://music.example/", "http://music.example/", "https://MUSIC.example:443/", 3},
		{"http://music.example:80/", "http://music.example/", "http://music.example:8080/", 1},
		{"http://[fe80::1%25eth0]:4533/", "http://[fe80::1%25eth0]:4533/", "http://[fe80::1]:4533/", 1},
		{"https://music.example/", "https://music.example/", "https://music.example/", maxRedirects},
	} {
		f.Add(seed.first, seed.last, seed.target, seed.hops)
	}

	f.Fuzz(func(t *testing.T, first, last, target string, hops uint8) {
		via, req, ok := redirectChain(t, first, last, target, int(hops)%(maxRedirects+2)+1)
		if !ok {
			return
		}

		checkGuarded(t, req, via, strings.Join([]string{first, last, target}, " "))
		checkPrivate(t, req, via)

		back := via[0].Clone(t.Context())

		leaves := via[len(via)-1].URL.Scheme == schemeHTTPS && back.URL.Scheme != schemeHTTPS
		if len(via) < maxRedirects && !leaves && checkRedirect(back, via) != nil {
			t.Fatalf("refused a redirect back to %q", via[0].URL)
		}
	})
}

// redirectChain builds a chain of requests from addresses, with markers in the credentials of the
// last request and the target.
//
// Parameters:
//   - t: the fuzz run.
//   - first: the address of the first request.
//   - last: the address of every later request.
//   - target: the address the redirect leads to.
//   - length: how many requests the chain holds.
//
// Returns:
//   - []*[http.Request]: the requests made so far, oldest first.
//   - *[http.Request]: the request the redirect leads to.
//   - bool: false when an address does not parse as a request.
func redirectChain(t *testing.T, first, last, target string, length int) ([]*http.Request, *http.Request, bool) {
	t.Helper()

	requests := make([]*http.Request, 0, 3)

	for i, raw := range []string{first, last, target} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, raw, nil)
		if err != nil {
			return nil, nil, false
		}

		if i > 0 {
			query := req.URL.Query()
			query.Set("token", queryMarker)
			req.URL.RawQuery = query.Encode()
			req.URL.User = url.UserPassword("user", passwordMarker)
			req.URL.Fragment = fragmentMarker
		}

		requests = append(requests, req)
	}

	via := make([]*http.Request, length)
	via[0] = requests[0]

	for i := 1; i < length; i++ {
		via[i] = requests[1]
	}

	return via, requests[2], true
}

// checkGuarded fails the run when the guarded redirect policy breaks its contract.
//
// Parameters:
//   - t: the fuzz run.
//   - req: the request the redirect leads to.
//   - via: the requests made so far.
//   - raw: the fuzzed addresses, which may hold the markers themselves.
func checkGuarded(t *testing.T, req *http.Request, via []*http.Request, raw string) {
	t.Helper()

	err := checkRedirect(req, via)

	switch {
	case err == nil:
		if len(via) >= maxRedirects {
			t.Fatalf("followed %d redirects", len(via))
		}

		if checkPrivateRedirect(req, via) != nil {
			t.Fatalf("the private policy refused a redirect to %q the guard allows", req.URL)
		}
	case errors.Is(err, errRedirectLoop):
		if len(via) < maxRedirects {
			t.Fatalf("stopped after %d redirects", len(via))
		}
	case errors.Is(err, errUnsafeRedirect):
		for _, marker := range []string{queryMarker, passwordMarker, fragmentMarker} {
			if strings.Contains(err.Error(), marker) && !strings.Contains(raw, marker) {
				t.Fatalf("named a credential in %q", err)
			}
		}
	default:
		t.Fatalf("refused the redirect with %v", err)
	}
}

// checkPrivate fails the run when the private redirect policy breaks its contract.
//
// Parameters:
//   - t: the fuzz run.
//   - req: the request the redirect leads to.
//   - via: the requests made so far.
func checkPrivate(t *testing.T, req *http.Request, via []*http.Request) {
	t.Helper()

	err := checkPrivateRedirect(req, via)
	downgrade := via[len(via)-1].URL.Scheme == schemeHTTPS && req.URL.Scheme != schemeHTTPS

	switch {
	case len(via) >= maxRedirects:
		if !errors.Is(err, errRedirectLoop) {
			t.Fatalf("followed %d redirects: %v", len(via), err)
		}
	case downgrade:
		if !errors.Is(err, errDowngradeRedirect) {
			t.Fatalf("followed a redirect from https to %q: %v", req.URL, err)
		}
	case err != nil:
		t.Fatalf("refused a redirect to %q: %v", req.URL, err)
	default:
	}
}
