// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tray

import (
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// tray is gofi serve's StatusNotifierItem and its menu, following the playback snapshots.
type tray struct {
	// ctx bounds the commands the tray starts.
	ctx context.Context //nolint:containedctx // Each D-Bus call the host makes runs under the tray's lifetime.
	// conn is the bus connection.
	conn *dbus.Conn
	// ctrl receives the commands.
	ctrl Controller
	// app opens the TUI and quits gofi serve.
	app App
	// log receives the failures.
	log *zerolog.Logger
	// props are the item's properties.
	props *prop.Properties
	// name is the item's bus name.
	name string
	// items is the menu, from the latest snapshot.
	items []menuItem
	// tip is the tooltip's text, from the latest snapshot.
	tip string
	// pixmaps are gofi's icon, for the tooltip.
	pixmaps []pixmap
	// volume is the latest snapshot's volume.
	volume float64
	// revision counts the menus.
	revision uint32
	// shown reports whether the item holds its bus name.
	shown bool
	// mu guards items, tip, volume and revision.
	mu sync.Mutex
}

// The host the item registers with, and the waits.
const (
	// watcherName is the bus name of the desktop's tray.
	watcherName = "org.kde.StatusNotifierWatcher"
	// watcherPath is the tray's object.
	watcherPath dbus.ObjectPath = "/StatusNotifierWatcher"
	// commandTimeout bounds a command the tray starts.
	commandTimeout = 5 * time.Second
	// signalBuffer holds the bus signals the loop has not taken yet. godbus drops a signal that
	// finds the channel full. The tray hears only of its watcher's owner, which changes rarely,
	// so a few slots are enough.
	signalBuffer = 4
	// zeroWidthSpace follows each < of a tooltip, so a host that reads markup finds no tag.
	zeroWidthSpace = "\u200b"
	// ifaceProperties is the standard properties interface, which the item and the menu export.
	ifaceProperties = "org.freedesktop.DBus.Properties"
	// ifaceIntrospectable is the standard introspection interface.
	ifaceIntrospectable = "org.freedesktop.DBus.Introspectable"
)

// Run shows gofi serve in the desktop's system tray, on the shared session bus connection, until
// states closes or ctx is canceled. It shows gofi's icon and a tooltip of what plays. Its menu
// holds the playback controls, shuffle and repeat, Open gofi and Quit gofi. The item registers
// again with a tray that starts after it. When it stops, it takes its objects, its name and its
// watch off the connection, which stays open for the other integrations.
//
// Parameters:
//   - ctx: cancellation for the tray.
//   - states: the snapshots, the current one first.
//
// Returns:
//   - error: the bus or export failure, or [bus.ErrLost] when the connection closed under it.
func (i *Icon) Run(ctx context.Context, states <-chan playback.State) error {
	conn, err := i.session.Conn(ctx)
	if err != nil {
		return fmt.Errorf("tray icon: %w", err)
	}

	return i.serve(ctx, conn, states)
}

// serve runs the tray on conn, as Run does.
//
// Parameters:
//   - ctx: cancellation for the tray.
//   - conn: the session bus.
//   - states: the snapshots, the current one first.
//
// Returns:
//   - error: the bus or export failure.
func (i *Icon) serve(ctx context.Context, conn *dbus.Conn, states <-chan playback.State) error {
	first, ok := <-states
	if !ok {
		return nil
	}

	defer bus.Unexport(conn, itemPath, itemInterface, ifaceProperties, ifaceIntrospectable)
	defer bus.Unexport(conn, menuPath, menuInterface, ifaceProperties, ifaceIntrospectable)

	icon, err := newTray(ctx, conn, i.ctrl, i.app, i.log, &first)
	if err != nil {
		return fmt.Errorf("tray icon: %w", err)
	}

	owners, err := watchOwners(ctx, conn)
	if err != nil {
		return fmt.Errorf("tray icon: %w", err)
	}

	defer unwatchOwners(ctx, conn, owners, i.log)
	defer icon.hide()

	icon.show(ctx)

	err = icon.loop(ctx, states, owners)
	if err != nil {
		return fmt.Errorf("tray icon: %w", err)
	}

	return nil
}

// newTray exports the item and its menu for a first snapshot.
//
// Parameters:
//   - ctx: the tray's lifetime.
//   - conn: the session bus.
//   - ctrl: the controller.
//   - app: opens the TUI and quits gofi serve.
//   - log: receives the failures.
//   - first: the first snapshot.
//
// Returns:
//   - *tray: the tray, not shown yet.
//   - error: the export failure.
func newTray(
	ctx context.Context, conn *dbus.Conn, ctrl Controller, app App, log *zerolog.Logger, first *playback.State,
) (*tray, error) {
	pixmaps, err := iconPixmaps()
	if err != nil {
		return nil, err
	}

	icon := &tray{
		ctx: ctx, conn: conn, ctrl: ctrl, app: app, log: log, props: nil,
		name:  "org.kde.StatusNotifierItem-" + strconv.Itoa(os.Getpid()) + "-1",
		items: menuOf(first), tip: tooltipOf(first), pixmaps: pixmaps, volume: first.Volume, revision: 1,
		shown: false, mu: sync.Mutex{},
	}

	err = icon.export()
	if err != nil {
		return nil, err
	}

	return icon, nil
}

// export puts the item, the menu and their properties and introspection on the bus.
//
// Returns:
//   - error: the export failure.
func (t *tray) export() error {
	props, err := prop.Export(t.conn, itemPath, prop.Map{
		itemInterface: itemProperties(t.toolTip(t.tip), t.pixmaps),
	})
	if err != nil {
		return fmt.Errorf("export the item's properties: %w", err)
	}

	t.props = props

	menuProps, err := prop.Export(t.conn, menuPath, prop.Map{menuInterface: menuObjectProperties()})
	if err != nil {
		return fmt.Errorf("export the menu's properties: %w", err)
	}

	objects := []struct {
		value any
		path  dbus.ObjectPath
		iface string
		props *prop.Properties
	}{
		{value: item{t: t}, path: itemPath, iface: itemInterface, props: props},
		{value: menu{t: t}, path: menuPath, iface: menuInterface, props: menuProps},
	}

	for _, object := range objects {
		err = t.conn.Export(object.value, object.path, object.iface)
		if err != nil {
			return fmt.Errorf("export %s: %w", object.iface, err)
		}

		node := &introspect.Node{
			XMLName: xml.Name{Space: "", Local: ""}, Name: string(object.path),
			Interfaces: []introspect.Interface{
				introspect.IntrospectData, prop.IntrospectData,
				{
					Name: object.iface, Methods: introspect.Methods(object.value), Signals: nil,
					Properties: object.props.Introspection(object.iface), Annotations: nil,
				},
			},
			Children: nil,
		}

		err = t.conn.Export(introspect.NewIntrospectable(node), object.path, ifaceIntrospectable)
		if err != nil {
			return fmt.Errorf("export the introspection of %s: %w", object.iface, err)
		}
	}

	return nil
}

// find returns a menu item by id.
//
// Parameters:
//   - id: the item's id.
//
// Returns:
//   - menuItem: the item.
//   - bool: whether the menu has it.
func (t *tray) find(id int32) (menuItem, bool) {
	var (
		found menuItem
		ok    bool
	)

	walk(t.menu(), func(it *menuItem) {
		if it.id == id {
			found, ok = *it, true
		}
	})

	return found, ok
}

// layout returns the menu and its revision.
//
// Returns:
//   - uint32: the revision.
//   - []menuItem: the menu.
func (t *tray) layout() (uint32, []menuItem) {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.revision, t.items
}

// loop follows the snapshots and the tray's owner until the subscription or the connection ends,
// or ctx is canceled.
//
// Parameters:
//   - ctx: cancellation for the loop.
//   - states: the snapshots.
//   - owners: the changes of the tray's owner.
//
// Returns:
//   - error: [bus.ErrLost] when the connection closed first.
func (t *tray) loop(ctx context.Context, states <-chan playback.State, owners <-chan *dbus.Signal) error {
	lost := t.conn.Context().Done()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-lost:
			return bus.ErrLost
		case st, ok := <-states:
			if !ok {
				return nil
			}

			t.update(&st)
		case signal := <-owners:
			t.rejoin(ctx, signal)
		}
	}
}

// menu returns the menu.
//
// Returns:
//   - []menuItem: the menu.
func (t *tray) menu() []menuItem {
	_, items := t.layout()

	return items
}

// toolTip returns the tooltip of a text. A host such as Plasma reads a tooltip that holds a tag
// as markup, so a title such as <a href="…"> would become a link. The text keeps its lines but
// no control characters. A zero-width space after each < keeps it from starting a tag, while
// the < still shows.
//
// Parameters:
//   - text: the tooltip's text.
//
// Returns:
//   - toolTip: the tooltip.
func (t *tray) toolTip(text string) toolTip {
	safe := strings.ReplaceAll(media.Printable(text, "\n"), "<", "<"+zeroWidthSpace)

	return toolTip{IconName: iconName, IconPixmap: t.pixmaps, Title: appCopy, Description: safe}
}

// update takes a snapshot. The menu and the tooltip change when what they show changes. The
// host hears of each change.
//
// Parameters:
//   - st: the snapshot.
func (t *tray) update(st *playback.State) {
	items, tip := menuOf(st), tooltipOf(st)

	t.mu.Lock()

	t.volume = st.Volume

	menuChanged := !slices.EqualFunc(items, t.items, sameItem)
	tipChanged := tip != t.tip

	if menuChanged {
		t.items = items
		t.revision++
	}

	t.tip = tip

	revision := t.revision
	t.mu.Unlock()

	if menuChanged {
		bus.Emit(t.conn, menuPath, menuInterface+".LayoutUpdated", t.log, revision, rootID)
	}

	if tipChanged {
		t.props.SetMust(itemInterface, "ToolTip", t.toolTip(tip))
		bus.Emit(t.conn, itemPath, itemInterface+".NewToolTip", t.log)
	}
}
