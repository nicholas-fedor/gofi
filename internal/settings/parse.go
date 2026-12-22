// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// sampleRateAuto is the rate [Settings.SampleRate] returns for auto, which plays each track at its
// own rate.
const sampleRateAuto = 0

// gainRange is the range of the ReplayGain preamp and fallback gain, in dB.
const gainRange = 15

// desktopEntrySuffix ends a desktop entry's ID, which identifies a terminal installed on the system
// rather than a command.
const desktopEntrySuffix = ".desktop"

// errNotFolder is returned for a path that names something other than a folder.
var errNotFolder = errors.New("not a folder")

// decode converts canonical text to a typed int, bool, string, or []string.
//
// Parameters:
//   - text: the canonical text.
//
// Returns:
//   - any: the value, in the type of the setting's kind.
//   - error: [ErrInvalidValue] for text the kind cannot hold.
func (d *Def) decode(text string) (any, error) {
	switch d.Kind {
	case kindInt:
		n, err := strconv.Atoi(text)
		if err != nil {
			return nil, fmt.Errorf("%w: stored %s is not a number", ErrInvalidValue, d.Key)
		}

		return n, nil
	case kindBool:
		b, err := strconv.ParseBool(text)
		if err != nil {
			return nil, fmt.Errorf("%w: stored %s is not a boolean", ErrInvalidValue, d.Key)
		}

		return b, nil
	case kindString:
		return text, nil
	case kindFloat:
		return d.decodeFloat(text)
	case kindPaths:
		var paths []string

		err := json.Unmarshal([]byte(text), &paths)
		if err != nil {
			return nil, fmt.Errorf("%w: stored %s is not a path list", ErrInvalidValue, d.Key)
		}

		return paths, nil
	default:
		return nil, fmt.Errorf("%w: %s has an unknown kind", ErrInvalidValue, d.Key)
	}
}

// Parse validates the arguments of a value for the setting and returns the value's canonical text.
// Lists take one argument per element, and every other kind exactly one argument.
//
// Parameters:
//   - args: the arguments.
//
// Returns:
//   - string: the canonical text.
//   - error: [ErrInvalidValue] naming the setting and what it takes.
func (d *Def) Parse(args []string) (string, error) {
	if d.Kind == kindPaths {
		return parsePaths(args)
	}

	if len(args) != 1 {
		return "", fmt.Errorf("%w: %s takes one value", ErrInvalidValue, d.Key)
	}

	text, err := d.canonical(strings.TrimSpace(args[0]))
	if err != nil {
		return "", err
	}

	if len(d.Choices) > 0 && !slices.Contains(d.Choices, text) {
		return "", fmt.Errorf("%w: %s must be one of %s", ErrInvalidValue, d.Key,
			strings.Join(d.Choices, ", "))
	}

	return text, nil
}

// canonical normalizes one value of the setting's kind.
//
// Parameters:
//   - arg: the value as typed.
//
// Returns:
//   - string: the canonical text.
//   - error: [ErrInvalidValue] for text the kind does not take.
func (d *Def) canonical(arg string) (string, error) {
	switch d.Kind {
	case kindInt:
		return d.canonicalInt(arg)
	case kindBool:
		b, err := strconv.ParseBool(arg)
		if err != nil {
			return "", fmt.Errorf("%w: %s must be true or false", ErrInvalidValue, d.Key)
		}

		return strconv.FormatBool(b), nil
	case kindFloat:
		return d.canonicalFloat(arg)
	case kindString, kindPaths:
		return arg, nil
	default:
		return "", fmt.Errorf("%w: %s has an unknown kind", ErrInvalidValue, d.Key)
	}
}

// parsePaths expands and deduplicates paths, and encodes them as a JSON array.
//
// Parameters:
//   - args: the paths as typed, where ~ stands for the home directory.
//
// Returns:
//   - string: the JSON array.
//   - error: the failure to expand a path.
func parsePaths(args []string) (string, error) {
	paths := make([]string, 0, len(args))

	for _, arg := range args {
		path, err := ExpandPath(strings.TrimSpace(arg))
		if err != nil {
			return "", err
		}

		if !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}

	// A string slice always encodes, so Marshal cannot fail.
	encoded, _ := json.Marshal(paths)

	return string(encoded), nil
}

// ExpandPath resolves "~" and relative paths to a clean absolute path.
//
// Parameters:
//   - path: the path the user gave.
//
// Returns:
//   - string: the absolute path.
//   - error: [ErrInvalidValue] for an empty path, or the failure to find the home or working
//     directory.
func ExpandPath(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("%w: empty path", ErrInvalidValue)
	}

	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("expand %q: %w", path, err)
		}

		path = filepath.Join(home, path[1:])
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("expand %q: %w", path, err)
	}

	return abs, nil
}

// ExpandFolder resolves a path as [ExpandPath] does. It checks that there is a folder at the path.
//
// Parameters:
//   - path: the path the user gave, such as ~/Music.
//
// Returns:
//   - string: the absolute path.
//   - error: what [ExpandPath] returns, a missing path as [os.ErrNotExist] reports it,
//     a failure for a path to a file, or the failure to look the path up.
func ExpandFolder(path string) (string, error) {
	root, err := ExpandPath(path)
	if err != nil {
		return "", err
	}

	info, err := os.Stat(root)

	switch {
	case err != nil:
		return root, fmt.Errorf("look up the folder: %w", err)
	case !info.IsDir():
		return root, fmt.Errorf("%w: %s", errNotFolder, root)
	default:
		return root, nil
	}
}

// SampleRate returns the setting of the output's sample rate.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - int: the rate in Hz, or 0 for auto, which plays each track at its own rate.
//   - error: the read failure.
func (s *Settings) SampleRate(ctx context.Context) (int, error) {
	value, err := s.Get(ctx, SampleRateKey)
	if err != nil {
		return 0, err
	}

	return ParseSampleRate(value.Text)
}

// ParseSampleRate reads the text of the setting for the output's sample rate, for a caller that holds
// its value rather than the settings.
//
// Parameters:
//   - text: the setting's text, such as auto or 96000.
//
// Returns:
//   - int: the rate in Hz, or 0 for auto, which plays each track at its own rate.
//   - error: [ErrInvalidValue] for text that is neither.
func ParseSampleRate(text string) (int, error) {
	if text == textAuto {
		return sampleRateAuto, nil
	}

	rate, err := strconv.Atoi(text)
	if err != nil || rate <= 0 {
		return 0, fmt.Errorf("%w: %s is %q", ErrInvalidValue, SampleRateKey, text)
	}

	return rate, nil
}

// DropCommands leaves out of settings read from a file the ones that would run a command.
//
// A file from elsewhere must not set them. That is desktop.terminal holding a command rather than a
// terminal's desktop entry, since the tray icon and the widget run it as it is. The user sets such
// a command themselves, in Settings or with gofi config set.
//
// Parameters:
//   - values: the arguments of each setting, by its dotted key, which DropCommands changes.
//
// Returns:
//   - []string: the keys left out.
func DropCommands(values map[string][]string) []string {
	args, ok := values[TerminalKey]
	if !ok {
		return nil
	}

	value := strings.TrimSpace(strings.Join(args, " "))
	if value == "" || strings.HasSuffix(value, desktopEntrySuffix) && !strings.ContainsAny(value, " \t") {
		return nil
	}

	delete(values, TerminalKey)

	return []string{TerminalKey}
}
