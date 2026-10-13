// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistcli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// movePositions is how many positions playlist move takes after the name.
const movePositions = 2

// ErrBadArgs is returned for a command line without a name before the positions, or with a
// position that is not a whole number from 1.
var ErrBadArgs = errors.New("give the playlist's name, then the positions playlist show numbers the entries by")

// RemoveArgs reads the command line of playlist remove: the playlist's name, whose words are
// joined, then one or more positions. The positions are the whole numbers at the end, so a name
// that ends in a number, such as Top 40, is quoted.
//
// Parameters:
//   - args: the arguments.
//
// Returns:
//   - string: the playlist's name.
//   - []int: the positions, from 1.
//   - error: [ErrBadArgs].
func RemoveArgs(args []string) (string, []int, error) {
	split := len(args)
	for split > 0 && isNumber(args[split-1]) {
		split--
	}

	if split == 0 || split == len(args) {
		return "", nil, fmt.Errorf("%w: %s", ErrBadArgs, strings.Join(args, " "))
	}

	positions, err := numbers(args[split:])
	if err != nil {
		return "", nil, err
	}

	return strings.Join(args[:split], " "), positions, nil
}

// MoveArgs reads the command line of playlist move: the playlist's name, whose words are joined,
// then the entry's position and its new one.
//
// Parameters:
//   - args: the arguments.
//
// Returns:
//   - string: the playlist's name.
//   - int: the entry's position, from 1.
//   - int: its new position, from 1.
//   - error: [ErrBadArgs].
//
//nolint:nonamedreturns // Same-type returns need names.
func MoveArgs(args []string) (name string, from, to int, err error) {
	if len(args) <= movePositions {
		return "", 0, 0, fmt.Errorf("%w: %s", ErrBadArgs, strings.Join(args, " "))
	}

	split := len(args) - movePositions

	positions, err := numbers(args[split:])
	if err != nil {
		return "", 0, 0, err
	}

	return strings.Join(args[:split], " "), positions[0], positions[1], nil
}

// isNumber reports whether an argument is a whole number.
//
// Parameters:
//   - arg: the argument.
//
// Returns:
//   - bool: whether it is one.
func isNumber(arg string) bool {
	_, err := strconv.Atoi(arg)

	return err == nil
}

// numbers reads positions.
//
// Parameters:
//   - args: the positions as given.
//
// Returns:
//   - []int: the positions.
//   - error: [ErrBadArgs] for one that is not a whole number from 1.
func numbers(args []string) ([]int, error) {
	positions := make([]int, 0, len(args))

	for _, arg := range args {
		pos, err := strconv.Atoi(arg)
		if err != nil || pos < 1 {
			return nil, fmt.Errorf("%w: %q", ErrBadArgs, arg)
		}

		positions = append(positions, pos)
	}

	return positions, nil
}
