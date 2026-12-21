// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package fields is the form step of the account dialog. It has the fields of every sign-in method
// of a kind, what is in them as a sign-in takes them, and how the form draws them, under a header
// when the kind has one.
//
// The dialog gives the rule for which fields it needs, and the step refuses an empty one.
package fields
