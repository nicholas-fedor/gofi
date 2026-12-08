// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// movePositions is how many positions playlist move takes after the name.
const movePositions = 2

// errBadArgs is returned for a command line without a name before the positions, or with a
// position that is not a whole number from 1.
var errBadArgs = errors.New("give the playlist's name, then the positions playlist show numbers the entries by")

// removeArgs reads the command line of playlist remove. The line is the playlist's name, then one
// or more positions. The name's words are joined. The positions are the whole numbers at the end.
// A name that ends in a number, such as Top 40, is read whole only when it is quoted.
//
// Parameters:
//   - args: the arguments.
//
// Returns:
//   - string: the playlist's name.
//   - []int: the positions, from 1.
//   - error: a failure for a line without a name before the positions, or with a position that
//     is not a whole number from 1.
func removeArgs(args []string) (string, []int, error) {
	split := len(args)
	for split > 0 && isNumber(args[split-1]) {
		split--
	}

	if split == 0 || split == len(args) {
		return "", nil, fmt.Errorf("%w: %s", errBadArgs, strings.Join(args, " "))
	}

	positions, err := numbers(args[split:])
	if err != nil {
		return "", nil, err
	}

	return strings.Join(args[:split], " "), positions, nil
}

// moveArgs reads the command line of playlist move. The line is the playlist's name, then the
// entry's position and its new one. The name's words are joined.
//
// Parameters:
//   - args: the arguments.
//
// Returns:
//   - string: the playlist's name.
//   - int: the entry's position, from 1.
//   - int: its new position, from 1.
//   - error: a failure for a line without a name before the two positions, or with a position
//     that is not a whole number from 1.
//
//nolint:nonamedreturns // Same-type returns need names.
func moveArgs(args []string) (name string, from, to int, err error) {
	if len(args) <= movePositions {
		return "", 0, 0, fmt.Errorf("%w: %s", errBadArgs, strings.Join(args, " "))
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
//   - error: a failure for one that is not a whole number from 1.
func numbers(args []string) ([]int, error) {
	positions := make([]int, 0, len(args))

	for _, arg := range args {
		pos, err := strconv.Atoi(arg)
		if err != nil || pos < 1 {
			return nil, fmt.Errorf("%w: %q", errBadArgs, arg)
		}

		positions = append(positions, pos)
	}

	return positions, nil
}
