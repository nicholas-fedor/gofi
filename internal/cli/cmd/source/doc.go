// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package source holds the source command. It adds, edits, lists, tests and removes music
// servers, YouTube and SoundCloud. It also puts them in search or leaves them out. Credentials
// never cross gofi's socket, so the commands that handle them hold the instance lock. They are
// refused while gofi runs, whose Sources view does the same.
package source
