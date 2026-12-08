// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package systemd

// The types below are the structs of systemd's D-Bus calls. godbus builds a struct's D-Bus
// signature from the order of its fields, so their order is the signature's and must not change.
// Each struct has betteralign's ignore marker, so betteralign never reorders its fields.

import "github.com/godbus/dbus/v5"

// unitChange is one change systemd reports making to the unit files: its kind, the file and
// the file it points at, with the signature "(sss)".
type unitChange struct { // betteralign:ignore
	// Kind is the change, such as symlink or unlink.
	Kind string
	// File is the file changed.
	File string
	// Target is the file a symlink points at.
	Target string
}

// unitProperty is one property of a transient unit, as StartTransientUnit takes it, with the
// signature "(sv)".
type unitProperty struct { // betteralign:ignore
	// Name is the property's name, such as ExecStart.
	Name string
	// Value is the property's value.
	Value dbus.Variant
}

// auxUnit is a unit started along with a transient unit, as StartTransientUnit takes it, with
// the signature "(sa(sv))".
type auxUnit struct { // betteralign:ignore
	// Name is the unit's name.
	Name string
	// Properties are the unit's properties.
	Properties []unitProperty
}

// execCommand is one command of a unit's ExecStart, with the signature "(sasb)".
type execCommand struct { // betteralign:ignore
	// Path is the program's absolute path.
	Path string
	// Argv is the command line, the program's name first.
	Argv []string
	// IgnoreFailure reports whether the unit ignores the command's failure.
	IgnoreFailure bool
}
