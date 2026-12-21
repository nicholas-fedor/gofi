// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Listener waits on the loopback redirect address for the browser that finishes a sign-in. It
// serves one request on the redirect path and answers any other path with 404, closing once that
// request is answered. It is safe to close from another goroutine.
type Listener struct {
	// ln is the bound socket.
	ln net.Listener
	// redirect is the redirect address, with the port the socket is bound to.
	redirect *url.URL
	// closeOnce closes ln once.
	closeOnce sync.Once
}

// callback is what the redirect brought: the code, or why there is none.
type callback struct {
	// err is why there is no code, or nil.
	err error
	// code is traded for the tokens.
	code secrets.Secret
}

// Waiting for the browser. The redirect address gofi signs in through. gofi always listens on the
// same address, because SoundCloud matches the redirect address a sign-in sends against the one
// registered with the app exactly, port included. SoundCloud's own sign-in script works the same
// way, with its fixed 127.0.0.1:8765 callback.
const (
	// ListenAddress is the loopback address gofi listens on for the browser.
	ListenAddress = "127.0.0.1:8765"
	// callbackPath is the path of the redirect address.
	callbackPath = "/callback"
	// RedirectURI is the redirect address to register with the SoundCloud app.
	RedirectURI = "http://" + ListenAddress + callbackPath
	// WaitTimeout bounds how long a sign-in waits for the browser.
	WaitTimeout = 10 * time.Minute
)

const (
	// headerTimeout bounds reading a request's headers.
	headerTimeout = 10 * time.Second
	// shutdownTimeout bounds finishing the answer once the code came.
	shutdownTimeout = 5 * time.Second
	// formLimit is the most bytes of a posted redirect read.
	formLimit = 16 << 10
	// signedInPage is what the browser shows once gofi has the code.
	signedInPage = "<!doctype html><title>gofi</title><p>gofi has the sign-in. You can close this tab.</p>\n"
	// failedPage is what the browser shows when gofi takes no code from the redirect. The reason
	// shows in gofi, and the page repeats none of what the redirect brought.
	failedPage = "<!doctype html><title>gofi</title><p>gofi could not sign in. See gofi for why.</p>\n"
)

// Listen binds a loopback address for the redirect, such as 127.0.0.1:8765, or 127.0.0.1:0 for any
// free port. It binds before the sign-in link is shown, so the browser always finds it.
//
// Parameters:
//   - ctx: bounds binding the address.
//   - address: the host and port, on 127.0.0.1 or ::1.
//
// Returns:
//   - *Listener: the listener. The caller closes it.
//   - error: an error for an address off 127.0.0.1 and ::1, or the failure to bind, such as a port
//     another program holds.
func Listen(ctx context.Context, address string) (*Listener, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("listen for the sign-in: %w", err)
	}

	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("%w: %s", errNotLoopback, address)
	}

	var config net.ListenConfig

	ln, err := config.Listen(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("listen for the sign-in on %s: %w", address, err)
	}

	redirect, err := RedirectFor(ln.Addr().String())
	if err != nil {
		_ = ln.Close()

		return nil, err
	}

	return &Listener{ln: ln, redirect: redirect, closeOnce: sync.Once{}}, nil
}

// RedirectFor returns the redirect address of a loopback listen address, which is plain http with
// the host, the port, and the path /callback.
//
// Parameters:
//   - address: the host and port, such as 127.0.0.1:8765.
//
// Returns:
//   - *[url.URL]: the redirect address, such as http://127.0.0.1:8765/callback.
//   - error: an error saying the sign-in listens on a loopback address alone, for an address that
//     does not make one.
func RedirectFor(address string) (*url.URL, error) {
	redirect, err := url.Parse(plainScheme + schemeSeparator + address + callbackPath)
	if err != nil || redirect.Host != address {
		return nil, fmt.Errorf("%w: %q", errNotLoopback, address)
	}

	return redirect, nil
}

// Close stops listening, and does nothing when called again.
//
// Returns:
//   - error: always nil.
func (l *Listener) Close() error {
	l.closeOnce.Do(func() { _ = l.ln.Close() })

	return nil
}

// Redirect returns the redirect address of the listener with the port it is bound to.
//
// Returns:
//   - *[url.URL]: a copy of the address, such as http://127.0.0.1:8765/callback.
func (l *Listener) Redirect() *url.URL {
	copied := *l.redirect

	return &copied
}

// Wait serves the browser until one request arrives on the redirect path. It checks that the
// request brings back the sign-in's state and a code, answers it, then closes, waiting at most
// [WaitTimeout].
//
// Parameters:
//   - ctx: bounds the wait.
//   - state: the sign-in's state.
//
// Returns:
//   - secrets.Secret: the code.
//   - error: an error matching [signin.ErrOtherSignIn] for another sign-in's state or a missing
//     code, one matching [signin.ErrDenied] for a refused sign-in, an error naming SoundCloud's
//     error code for any other error, or the cause of ctx or the timeout.
func (l *Listener) Wait(ctx context.Context, state string) (secrets.Secret, error) {
	ctx, cancel := context.WithTimeout(ctx, WaitTimeout)
	defer cancel()

	got := make(chan callback, 1)

	server := new(http.Server)

	server.Handler, server.ReadHeaderTimeout = l.handler(state, got), headerTimeout
	// The server's own errors are discarded, since the TUI is using the terminal they would be
	// written to.
	server.ErrorLog = log.New(io.Discard, "", 0)

	var wg sync.WaitGroup

	served := make(chan error, 1)

	wg.Go(func() { served <- server.Serve(l.ln) })

	var result callback

	select {
	case result = <-got:
	case err := <-served:
		result = callback{err: fmt.Errorf("listen for the browser: %w", err), code: secrets.Secret{}}
	case <-ctx.Done():
		result = callback{err: fmt.Errorf("wait for the browser: %w", context.Cause(ctx)), code: secrets.Secret{}}
	}

	// The handler writes the browser's page before it sends the code. The shutdown allows 5
	// seconds for that answer to finish.
	stop, cancelStop := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancelStop()

	shutdownErr := server.Shutdown(stop)
	if shutdownErr != nil {
		_ = server.Close()
	}

	wg.Wait()

	_ = l.Close()

	return result.code, result.err
}

// handler answers the browser.
//
// It answers the redirect path once and sends the outcome on got. It answers any other path with
// 404, such as the favicon the browser requests.
//
// Only a request that brings the sign-in's state ends the sign-in, because another program on this
// computer or an old browser tab can also send a request to the address. A request that brings
// another state or none gets the failure page, and the wait goes on.
//
// Parameters:
//   - state: the sign-in's state.
//   - got: receives the outcome of the first request on the redirect path.
//
// Returns:
//   - [http.Handler]: the handler.
func (l *Listener) handler(state string, got chan<- callback) http.Handler {
	var once sync.Once

	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		if !samePath(req.URL.Path, l.redirect.Path) {
			http.NotFound(resp, req)

			return
		}

		if req.Method != http.MethodGet && req.Method != http.MethodPost {
			http.Error(resp, "method not allowed", http.StatusMethodNotAllowed)

			return
		}

		req.Body = http.MaxBytesReader(resp, req.Body, formLimit)

		result := callback{err: nil, code: secrets.Secret{}}

		parseErr := req.ParseForm()
		if parseErr != nil {
			result.err = fmt.Errorf("%w: the browser's request does not parse", errNoCode)
		} else {
			result.code, result.err = redirectCode(req.Form, state)
		}

		page, status := signedInPage, http.StatusOK
		if result.err != nil {
			page, status = failedPage, http.StatusBadRequest
		}

		resp.Header().Set("Content-Type", "text/html; charset=utf-8")
		resp.Header().Set("Cache-Control", "no-store")
		resp.WriteHeader(status)

		//nolint:errcheck // The page is a courtesy to the browser, and the outcome stands without it.
		_, _ = io.WriteString(resp, page)

		if parseErr == nil && !errors.Is(result.err, errState) {
			once.Do(func() { got <- result })
		}
	})
}
