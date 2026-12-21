// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package filters is what the filter row of Browse and its menu choose.
//
// Browse asks the directory for stations of a tag, country, language, and codec, in an order. Each
// filter and the sort has a picker whose menu lists its choices.
//
// The tag, country, and language lists load from the directory the first time their menu opens, and
// a list that failed loads again the next time. A choice that changes the filters starts a new
// query in Browse.
package filters
