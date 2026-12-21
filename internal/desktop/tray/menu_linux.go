// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tray

import (
	"slices"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

// menu is the com.canonical.dbusmenu methods, which the tray exports.
type menu struct {
	// t is the tray.
	t *tray
}

// The types below are the structs of the dbusmenu interface. godbus builds a struct's D-Bus
// signature from the order of its fields, so their order is the signature's and must not change.
// Each struct has betteralign's ignore marker, so betteralign never reorders its fields.

// menuLayout is a menu item and the items below it, with the signature "(ia{sv}av)".
type menuLayout struct { // betteralign:ignore
	// ID is the item's id.
	ID int32
	// Properties are the item's properties.
	Properties map[string]dbus.Variant
	// Children are the items below it, each a menuLayout in a variant.
	Children []dbus.Variant
}

// menuProperties is a menu item's properties, with the signature "(ia{sv})".
type menuProperties struct { // betteralign:ignore
	// ID is the item's id.
	ID int32
	// Properties are the item's properties.
	Properties map[string]dbus.Variant
}

// menuEvent is an event on a menu item, with the signature "(isvu)".
type menuEvent struct { // betteralign:ignore
	// ID is the item's id.
	ID int32
	// EventID is the event, such as clicked.
	EventID string
	// Data is the event's data.
	Data dbus.Variant
	// Timestamp is when it happened.
	Timestamp uint32
}

// The dbusmenu.
const (
	// menuPath is the menu's object.
	menuPath dbus.ObjectPath = "/MenuBar"
	// menuInterface is the menu's interface.
	menuInterface = "com.canonical.dbusmenu"
	// menuVersion is the version of the interface the menu speaks.
	menuVersion uint32 = 3
	// rootID is the id of the menu's root, whose children are the top items.
	rootID int32 = 0
	// clicked is the event of an item chosen.
	clicked = "clicked"
	// errUnknownItem is the error for an id the menu does not have.
	errUnknownItem = "com.canonical.dbusmenu.UnknownItem"
)

// AboutToShow tells that a submenu opens, which needs no update.
//
// Returns:
//   - bool: always false.
//   - *dbus.Error: always nil.
func (menu) AboutToShow(int32) (bool, *dbus.Error) {
	return false, nil
}

// AboutToShowGroup tells that submenus open, which need no update.
//
// Returns:
//   - updates: no updates.
//   - unknown: no unknown ids.
//   - failure: always nil.
//
//nolint:nonamedreturns // Same-type returns need names.
func (menu) AboutToShowGroup([]int32) (updates, unknown []int32, failure *dbus.Error) {
	return []int32{}, []int32{}, nil
}

// Event acts on an item chosen.
//
// Parameters:
//   - id: the item.
//   - eventID: the event, of which clicked acts.
//
// Returns:
//   - *dbus.Error: an unknown id, or nil.
func (m menu) Event(id int32, eventID string, _ dbus.Variant, _ uint32) *dbus.Error {
	found, ok := m.t.find(id)
	if !ok {
		return dbus.NewError(errUnknownItem, []any{id})
	}

	if eventID == clicked && found.enabled {
		m.t.run(found.act)
	}

	return nil
}

// EventGroup acts on several items chosen.
//
// Parameters:
//   - events: the events.
//
// Returns:
//   - []int32: the ids the menu does not have.
//   - *dbus.Error: always nil.
func (m menu) EventGroup(events []menuEvent) ([]int32, *dbus.Error) {
	unknown := []int32{}

	for _, event := range events {
		if m.Event(event.ID, event.EventID, event.Data, event.Timestamp) != nil {
			unknown = append(unknown, event.ID)
		}
	}

	return unknown, nil
}

// GetGroupProperties returns the properties of several items, or of every item for empty ids.
//
// Parameters:
//   - ids: the items.
//
// Returns:
//   - []menuProperties: the properties of the items the menu has.
//   - *dbus.Error: always nil.
func (m menu) GetGroupProperties(ids []int32, _ []string) ([]menuProperties, *dbus.Error) {
	_, items := m.t.layout()
	found := []menuProperties{}

	walk(items, func(it *menuItem) {
		if len(ids) == 0 || slices.Contains(ids, it.id) {
			found = append(found, menuProperties{ID: it.id, Properties: properties(it)})
		}
	})

	return found, nil
}

// GetLayout returns an item and the items below it, to depth levels, or every level for -1.
//
// Parameters:
//   - parent: the item. 0 is the menu's root and gives the whole menu.
//   - depth: how many levels below it.
//
// Returns:
//   - uint32: the menu's revision.
//   - menuLayout: the item.
//   - *dbus.Error: an unknown id, or nil.
func (m menu) GetLayout(parent, depth int32, _ []string) (uint32, menuLayout, *dbus.Error) {
	revision, items := m.t.layout()

	if parent == rootID {
		root := menuItem{
			label: "", children: items, id: rootID, act: actNone, toggle: toggleNone, enabled: true,
			checked: false, separator: false,
		}

		return revision, layoutOf(&root, depth), nil
	}

	found, ok := m.t.find(parent)
	if !ok {
		unknown := dbus.NewError(errUnknownItem, []any{parent})

		return revision, menuLayout{ID: parent, Properties: nil, Children: nil}, unknown
	}

	return revision, layoutOf(&found, depth), nil
}

// GetProperty returns one property of an item.
//
// Parameters:
//   - id: the item.
//   - name: the property.
//
// Returns:
//   - dbus.Variant: the property's value.
//   - *dbus.Error: an unknown id or property, or nil.
func (m menu) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	found, ok := m.t.find(id)
	if !ok {
		return dbus.Variant{}, dbus.NewError(errUnknownItem, []any{id})
	}

	value, ok := properties(&found)[name]
	if !ok {
		return dbus.Variant{}, dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{name})
	}

	return value, nil
}

// menuObjectProperties returns the menu's own properties, which never change.
//
// Returns:
//   - map[string]*prop.Prop: the properties by name.
func menuObjectProperties() map[string]*prop.Prop {
	fixed := func(value any) *prop.Prop {
		return &prop.Prop{Value: value, Writable: false, Emit: prop.EmitFalse, Callback: nil}
	}

	return map[string]*prop.Prop{
		"Version":       fixed(menuVersion),
		"TextDirection": fixed("ltr"),
		"Status":        fixed("normal"),
		"IconThemePath": fixed([]string{}),
	}
}

// layoutOf returns an item and the items below it, to depth levels, or every level for -1.
//
// Parameters:
//   - it: the item.
//   - depth: how many levels below it.
//
// Returns:
//   - menuLayout: the item.
func layoutOf(it *menuItem, depth int32) menuLayout {
	children := []dbus.Variant{}

	if depth != 0 {
		for i := range it.children {
			children = append(children, dbus.MakeVariant(layoutOf(&it.children[i], depth-1)))
		}
	}

	return menuLayout{ID: it.id, Properties: properties(it), Children: children}
}

// properties returns an item's dbusmenu properties.
//
// Parameters:
//   - it: the item.
//
// Returns:
//   - map[string]dbus.Variant: the properties.
func properties(it *menuItem) map[string]dbus.Variant {
	if it.separator {
		return map[string]dbus.Variant{"type": dbus.MakeVariant("separator")}
	}

	props := map[string]dbus.Variant{
		"label":   dbus.MakeVariant(it.label),
		"enabled": dbus.MakeVariant(it.enabled),
	}

	if len(it.children) > 0 {
		props["children-display"] = dbus.MakeVariant("submenu")
	}

	switch it.toggle {
	case toggleCheck, toggleRadio:
		kind := "checkmark"
		if it.toggle == toggleRadio {
			kind = "radio"
		}

		state := int32(0)
		if it.checked {
			state = 1
		}

		props["toggle-type"], props["toggle-state"] = dbus.MakeVariant(kind), dbus.MakeVariant(state)
	case toggleNone:
	default:
	}

	return props
}

// walk calls a function for every item from the top down, submenus included.
//
// Parameters:
//   - items: the items.
//   - fn: what to do with each.
func walk(items []menuItem, fn func(it *menuItem)) {
	for i := range items {
		fn(&items[i])
		walk(items[i].children, fn)
	}
}
