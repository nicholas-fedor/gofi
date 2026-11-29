// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package manager

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// fakePicker answers each name it holds with the name the running gofi calls the source. It
// fails every other name with its failure. It records each call.
type fakePicker struct {
	// shown maps each name to what the running gofi calls the source.
	shown map[string]string
	// fail maps each name to its failure.
	fail map[string]error
	// asked records each call's name and value.
	asked []string
	// mu guards asked.
	mu sync.Mutex
}

// errPickerDown is the failure of a picker that cannot write.
var errPickerDown = errors.New("down")

// SetInSearch answers the name, or fails it, and records the call.
//
// Parameters:
//   - _: unused.
//   - name: the source's name.
//   - on: whether the source is in search.
//
// Returns:
//   - string: what the running gofi calls the source.
//   - error: the name's failure.
func (p *fakePicker) SetInSearch(_ context.Context, name string, on bool) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.asked = append(p.asked, fmt.Sprintf("%s=%t", name, on))

	if err, ok := p.fail[name]; ok {
		return "", err
	}

	return p.shown[name], nil
}

// startSearchServer serves the source search method of picker on a socket until the test ends, and
// returns a client of it.
//
// Parameters:
//   - t: the test.
//   - picker: puts the sources in search.
//
// Returns:
//   - *ipc.Client: the client.
func startSearchServer(t *testing.T, picker Picker) *ipc.Client {
	t.Helper()

	path := filepath.Join(t.TempDir(), "s")
	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{Log: &log})
	ServeSearch(srv, picker)

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	client, err := ipc.Dial(t.Context(), path)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = client.Close()
		cancel()
		wg.Wait()
	})

	return client
}

// TestRPCSearch covers source.search crossing the socket:
//   - the name and the value reach the picker as the client sent them.
//   - the result names the source as the running gofi calls it.
//   - a name no source has is the caller's mistake, with the picker's own message.
//   - any other failure is the running gofi's.
func TestRPCSearch(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	picker := &fakePicker{
		shown: map[string]string{"Local": "local"},
		fail:  map[string]error{"plex": fmt.Errorf("%w: plex", accounts.ErrNoAccount), "den": errPickerDown},
		asked: nil, mu: sync.Mutex{},
	}
	remote := Remote{Client: startSearchServer(t, picker)}

	shown, err := remote.SetInSearch(ctx, "Local", false)
	require.NoError(t, err)
	assert.Equal(t, "local", shown)

	_, err = remote.SetInSearch(ctx, "plex", true)
	assert.Equal(t, &ipc.Error{Message: "no source with that name: plex", Code: ipc.CodeInvalidParams}, err)

	_, err = remote.SetInSearch(ctx, "den", true)
	var rpcErr *ipc.Error

	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, "set source in search: down", rpcErr.Message)
	assert.NotEqual(t, ipc.CodeInvalidParams, rpcErr.Code, "the failure is no refusal")

	assert.Equal(t, []string{"Local=false", "plex=true", "den=true"}, picker.asked)
}
