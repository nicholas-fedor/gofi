// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"strconv"
	"strings"
)

// Attributes is a parsed attribute list (RFC 8216 section 4.2), by attribute name. Quoted
// string values are kept without their quotes.
type Attributes map[string]string

// ParseAttributes parses an attribute list, such as BANDWIDTH=96000,CODECS="mp4a.40.2". A comma
// inside a quoted string belongs to the value. A pair without an equals sign is skipped, and a
// name that repeats keeps its last value.
//
// Parameters:
//   - list: the text after the tag's colon.
//
// Returns:
//   - [Attributes]: the values by name.
func ParseAttributes(list string) Attributes {
	attrs := Attributes{}

	for rest := list; rest != ""; {
		name, after, found := strings.Cut(rest, "=")
		if !found {
			break
		}

		name = strings.TrimSpace(name)

		var value string

		value, rest = attributeValue(after)

		if name != "" {
			attrs[name] = value
		}
	}

	return attrs
}

// integer returns an attribute's value as a non-negative decimal integer.
//
// Parameters:
//   - name: the attribute name.
//
// Returns:
//   - int64: the value, or 0 when the attribute is missing or not such an integer.
func (a Attributes) integer(name string) int64 {
	value, err := strconv.ParseInt(a[name], 10, 64)
	if err != nil || value < 0 {
		return 0
	}

	return value
}

// attributeValue reads one value from the start of text, quoted or not, and returns what
// follows its comma.
//
// Parameters:
//   - text: the text after a name's equals sign.
//
// Returns:
//   - string: the value, without quotes.
//   - string: the rest of the list after the comma that ends the value, or "".
//
//nolint:nonamedreturns // Same-type returns need names.
func attributeValue(text string) (value, rest string) {
	if quoted, ok := strings.CutPrefix(text, `"`); ok {
		inside, after, found := strings.Cut(quoted, `"`)
		if !found {
			return inside, ""
		}

		_, rest, _ = strings.Cut(after, ",")

		return inside, rest
	}

	value, rest, _ = strings.Cut(text, ",")

	return strings.TrimSpace(value), rest
}
