// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls as QQC2
import org.kde.kirigami as Kirigami

// Tiny shows the cover as a square in the middle of the widget, with play or pause over it while the
// pointer is on it.
Item {
    id: tiny

    required property PlayerModel player

    Cover {
        id: cover
        anchors.centerIn: parent
        width: Math.max(0, Math.min(tiny.width, tiny.height) - 2 * Kirigami.Units.largeSpacing)
        height: width
        source: tiny.player.artUrl
    }

    HoverHandler {
        id: hover
    }

    QQC2.RoundButton {
        anchors.centerIn: parent
        visible: hover.hovered && tiny.player.hasTrack
        width: Math.min(Kirigami.Units.gridUnit * 2.5, parent.width * 0.5)
        height: width
        icon.name: tiny.player.playing ? "media-playback-pause" : "media-playback-start"
        icon.color: "white"
        display: QQC2.AbstractButton.IconOnly
        text: tiny.player.playing ? i18nc("@action:button", "Pause") : i18nc("@action:button", "Play")
        background: Rectangle {
            radius: width / 2
            color: Qt.rgba(0, 0, 0, 0.6)
        }
        onClicked: tiny.player.toggle()
    }
}
