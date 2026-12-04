// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import org.kde.kquickcontrolsaddons as KQuickControlsAddons
import org.kde.plasma.core as PlasmaCore
import org.kde.plasma.plasmoid

// gofi's widget. It sets no switch size, so the desktop shows the full view at every size. The full
// view picks its own layout. Panels show the compact view, with the full view as its popup.
PlasmoidItem {
    id: root

    property PlayerModel player: PlayerModel {}

    // Holds what Copy title puts on the clipboard.
    KQuickControlsAddons.Clipboard {
        id: clipboard
    }

    Plasmoid.icon: "gofi"
    Plasmoid.backgroundHints: PlasmaCore.Types.StandardBackground | PlasmaCore.Types.ConfigurableBackground
    Plasmoid.contextualActions: [
        PlasmaCore.Action {
            text: i18nc("@action", "Copy title")
            icon.name: "edit-copy"
            visible: root.player.hasTrack
            onTriggered: clipboard.content = root.player.track.title
        },
        PlasmaCore.Action {
            text: i18nc("@action", "Open gofi")
            icon.name: "gofi"
            visible: root.player.canOpen
            onTriggered: root.player.open()
        },
        PlasmaCore.Action {
            text: i18nc("@action", "Start gofi")
            icon.name: "media-playback-start"
            visible: !root.player.running
            onTriggered: root.player.start()
        },
        PlasmaCore.Action {
            text: i18nc("@action", "Quit gofi")
            icon.name: "application-exit"
            visible: root.player.canQuit
            onTriggered: root.player.quit()
        }
    ]

    toolTipMainText: player.hasTrack ? player.track.title : "gofi"
    toolTipSubText: player.hasTrack ? player.track.artist : player.idleText
    toolTipTextFormat: Text.PlainText

    compactRepresentation: CompactRepresentation {
        player: root.player
        plasmoidItem: root
    }

    fullRepresentation: FullRepresentation {
        player: root.player
    }
}
