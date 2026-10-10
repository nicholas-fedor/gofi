// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"fmt"
	"math"
	"strconv"
)

// Float returns the value of a decimal number setting.
//
// Parameters:
//   - ctx: bounds the read.
//   - key: the setting.
//
// Returns:
//   - float64: the value.
//   - error: [ErrUnknownKey], [ErrWrongKind] for a setting of another kind, or the read failure.
func (s *Settings) Float(ctx context.Context, key string) (float64, error) {
	return typed[float64](ctx, s, key, KindFloat)
}

// canonicalFloat normalizes a decimal number and checks it against the bounds, such as "+3.50"
// to "3.5".
//
// Parameters:
//   - arg: the number the user gave.
//
// Returns:
//   - string: the shortest text that reads back as the same number.
//   - error: [ErrInvalidValue] for text that is not a finite number, or one out of bounds.
func (d *Def) canonicalFloat(arg string) (string, error) {
	number, err := strconv.ParseFloat(arg, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return "", fmt.Errorf("%w: %s must be a number", ErrInvalidValue, d.Key)
	}

	if d.Bounds != nil && (number < d.Bounds.Min || number > d.Bounds.Max) {
		return "", fmt.Errorf("%w: %s must be from %s to %s", ErrInvalidValue, d.Key,
			formatFloat(d.Bounds.Min), formatFloat(d.Bounds.Max))
	}

	return formatFloat(number), nil
}

// canonicalInt normalizes a whole number and checks it against the bounds, such as "007" to "7".
//
// Parameters:
//   - arg: the number the user gave.
//
// Returns:
//   - string: the number's decimal text.
//   - error: [ErrInvalidValue] for text that is not a whole number, or one out of bounds.
func (d *Def) canonicalInt(arg string) (string, error) {
	number, err := strconv.Atoi(arg)
	if err != nil {
		return "", fmt.Errorf("%w: %s must be a whole number", ErrInvalidValue, d.Key)
	}

	if d.Bounds != nil && (float64(number) < d.Bounds.Min || float64(number) > d.Bounds.Max) {
		return "", fmt.Errorf("%w: %s must be from %s to %s", ErrInvalidValue, d.Key,
			formatFloat(d.Bounds.Min), formatFloat(d.Bounds.Max))
	}

	return strconv.Itoa(number), nil
}

// decodeFloat converts the stored text of a decimal number setting to its value.
//
// Parameters:
//   - text: the stored text.
//
// Returns:
//   - any: the value, a float64.
//   - error: [ErrInvalidValue] for text that is not a number.
func (d *Def) decodeFloat(text string) (any, error) {
	number, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil, fmt.Errorf("%w: stored %s is not a number", ErrInvalidValue, d.Key)
	}

	return number, nil
}

// formatFloat returns the canonical text of a number: the shortest decimal that reads back as
// the same number, with no sign on zero.
//
// Parameters:
//   - number: the number.
//
// Returns:
//   - string: the text, such as 3.5 or -0.25.
func formatFloat(number float64) string {
	if number == 0 {
		return "0"
	}

	return strconv.FormatFloat(number, 'f', -1, 64)
}
