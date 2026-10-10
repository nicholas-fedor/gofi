// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package settingscli prints and changes settings for the config commands. While gofi runs, the
// commands read and change its settings over its socket, so it applies each change at once.
// Otherwise they read the database without the instance lock, and change it under the lock.
package settingscli
