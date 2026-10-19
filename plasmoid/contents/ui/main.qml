// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import org.kde.kirigami as Kirigami
import org.kde.plasma.plasmoid

PlasmoidItem {
    id: root

    property PlayerModel player: PlayerModel {}

    Plasmoid.icon: "gofi"

    // Small desktop placements fall back to the compact view.
    switchWidth: Kirigami.Units.gridUnit * 14
    switchHeight: Kirigami.Units.gridUnit * 10

    toolTipMainText: player.hasTrack ? player.track.title : i18n("gofi")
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
