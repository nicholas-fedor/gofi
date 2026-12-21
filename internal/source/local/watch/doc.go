// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package watch keeps the index of the music folders current while gofi runs.
//
// It rescans the folders once at startup. It watches each folder for changes and rescans only the
// paths that changed. It checks the folders it cannot watch, such as network shares, on a timer,
// and follows the library settings as they change.
package watch
