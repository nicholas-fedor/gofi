// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.components as PlasmaComponents3

// Nothing playing, or gofi not running: gofi's tile, what is the matter, and Open gofi or Start
// gofi. Side by side when the widget is wide, stacked and centred when it is not, and the tile
// alone when it is tiny. A click on the tile does what the button does.
Item {
    id: idle

    required property PlayerModel player
    property bool stacked: false
    property bool tiny: false

    readonly property real padding: Kirigami.Units.largeSpacing + Kirigami.Units.smallSpacing
    readonly property string action: player.running ? (player.canOpen ? i18nc("@action:button", "Open gofi") : "")
        : i18nc("@action:button", "Start gofi")

    function act() {
        if (idle.player.running) {
            idle.player.open();
        } else {
            idle.player.start();
        }
    }

    component State: PlasmaComponents3.Label {
        text: idle.player.idleText
        textFormat: Text.PlainText
        font.weight: Font.Bold
        elide: Text.ElideRight
        maximumLineCount: 1
    }

    component Action: PlasmaComponents3.Button {
        visible: idle.action !== ""
        text: idle.action
        onClicked: idle.act()
    }

    // Tiny: the tile alone.
    Cover {
        visible: idle.tiny
        anchors.centerIn: parent
        width: Math.min(idle.width, idle.height) - 2 * Kirigami.Units.largeSpacing
        height: width
        clickable: true
        onClicked: idle.act()
    }

    // Stacked: the tile, the state and the button, centred as one group.
    ColumnLayout {
        visible: idle.stacked && !idle.tiny
        anchors.centerIn: parent
        width: parent.width - 2 * idle.padding
        spacing: Kirigami.Units.largeSpacing

        Cover {
            Layout.alignment: Qt.AlignHCenter
            Layout.preferredWidth: Math.min(idle.width * 0.5, idle.height * 0.45)
            Layout.preferredHeight: Layout.preferredWidth
            clickable: true
            onClicked: idle.act()
        }
        State {
            Layout.fillWidth: true
            horizontalAlignment: Text.AlignHCenter
        }
        Action {
            Layout.alignment: Qt.AlignHCenter
        }
    }

    // Side by side: the tile at the full height, the state at the top and the button at the foot.
    RowLayout {
        visible: !idle.stacked && !idle.tiny
        anchors.fill: parent
        anchors.margins: idle.padding
        spacing: idle.padding

        Cover {
            Layout.preferredWidth: idle.height - 2 * idle.padding
            Layout.preferredHeight: Layout.preferredWidth
            clickable: true
            onClicked: idle.act()
        }
        ColumnLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            spacing: 0

            State {
                Layout.fillWidth: true
            }
            Item {
                Layout.fillHeight: true
            }
            Action {}
        }
    }
}
