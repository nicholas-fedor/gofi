// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// What the source commands say about a source's place in search.
const (
	// inSearch marks a source a search of every source asks.
	inSearch = "in search"
	// notInSearch marks a source a search of every source leaves out.
	notInSearch = "not in search"
)

// errNotOnOff is returned by source search for a value other than on or off.
var errNotOnOff = errors.New("the value is on or off")

// setSearch puts a source in search of every source, or leaves it out.
//
// The name local, in any case, means the music folders, and any other name a source the user added.
// While gofi runs, the running gofi makes the change, and its search then queries the new members
// at once. Otherwise the command changes the database under the instance lock. The change does not
// connect to a server or open the secrets store.
//
// Parameters:
//   - ctx: bounds connecting, opening, and the change.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: local, or the source name.
//   - value: on or off, in any case.
//
// Returns:
//   - error: a refusal of a value other than on or off, [accounts.ErrNoAccount], or the connect,
//     open, or database failure.
func setSearch(ctx context.Context, out io.Writer, dataDir, name, value string) error {
	on, err := parseOnOff(value)
	if err != nil {
		return err
	}

	var shown string

	pick := func(ctx context.Context, picker manager.Picker) error {
		var setErr error

		shown, setErr = picker.SetInSearch(ctx, name, on)

		return setErr //nolint:wrapcheck // The running gofi's and the accounts errors say what failed.
	}

	err = session.Through(ctx, dataDir,
		func(client *ipc.Client) manager.Picker { return manager.Remote{Client: client} },
		func(_ context.Context, sess *session.Session) manager.Picker {
			return manager.NewStorePicker(sess.Store, sess.Settings)
		},
		pick,
	)
	if err != nil {
		return err //nolint:wrapcheck // The running gofi's and the accounts errors say what failed.
	}

	state := inSearch
	if !on {
		state = notInSearch
	}

	return output.Line(out, "%s: %s\n", shown, state)
}

// parseOnOff reads on or off.
//
// Parameters:
//   - value: on or off, in any case.
//
// Returns:
//   - bool: true for on.
//   - error: a refusal of any other value.
func parseOnOff(value string) (bool, error) {
	switch strings.ToLower(value) {
	case "on":
		return true, nil
	case "off":
		return false, nil
	default:
		return false, fmt.Errorf("%w: %q", errNotOnOff, value)
	}
}
