// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// searchLocalKey is the setting that keeps the music folders in search.
const searchLocalKey = "search.local"

// ErrNotOnOff is returned by [Search] for a value other than on or off.
var ErrNotOnOff = errors.New("the value is on or off")

// Search puts a source in a search of every source, or leaves it out. The name local, in any
// case, means the music folders. Any other name is a source the user added. Nothing reaches a
// server or the secrets store.
//
// Parameters:
//   - ctx: bounds the database calls.
//   - out: where the result is reported.
//   - sess: the session, which holds the instance lock, so no running gofi reads the old value.
//   - name: local, or the source name.
//   - value: on or off, in any case.
//
// Returns:
//   - error: [ErrNotOnOff], [accounts.ErrNoAccount], or the database failure.
func Search(ctx context.Context, out io.Writer, sess *session.Session, name, value string) error {
	on, err := parseOnOff(value)
	if err != nil {
		return err
	}

	shown, err := setInSearch(ctx, sess, name, on)
	if err != nil {
		return err
	}

	state := inSearch
	if !on {
		state = notInSearch
	}

	return write(out, "%s: %s\n", shown, state)
}

// parseOnOff reads on or off.
//
// Parameters:
//   - value: on or off, in any case.
//
// Returns:
//   - bool: true for on.
//   - error: [ErrNotOnOff] for any other value.
func parseOnOff(value string) (bool, error) {
	switch strings.ToLower(value) {
	case "on":
		return true, nil
	case "off":
		return false, nil
	default:
		return false, fmt.Errorf("%w: %q", ErrNotOnOff, value)
	}
}

// setInSearch records whether a search of every source asks the music folders or a source.
//
// Parameters:
//   - ctx: bounds the database calls.
//   - sess: the session with the settings and the sources.
//   - name: local, or the source name.
//   - on: whether the music folders or the source are in search.
//
// Returns:
//   - string: what the result calls the music folders or the source.
//   - error: [accounts.ErrNoAccount], or the database failure.
func setInSearch(ctx context.Context, sess *session.Session, name string, on bool) (string, error) {
	if strings.EqualFold(name, accounts.LocalName) {
		_, err := sess.Settings.Set(ctx, searchLocalKey, []string{strconv.FormatBool(on)})
		if err != nil {
			return "", fmt.Errorf("set %s in search: %w", accounts.LocalName, err)
		}

		return accounts.LocalName, nil
	}

	acct, err := accounts.Find(ctx, sess.Store, name)
	if err != nil {
		return "", err //nolint:wrapcheck // accounts errors already say what failed.
	}

	err = accounts.SetInSearch(ctx, sess.Store, acct.ID, on)
	if err != nil {
		return "", err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return acct.Name, nil
}
