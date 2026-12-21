// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.components as PlasmaComponents3

// The layout while nothing plays or gofi does not run. It shows gofi's tile, what is the matter,
// and Open gofi or Start gofi. They sit side by side when the widget is wide, and stacked and centred when it is not. A
// tiny widget shows the tile alone, and its right-click menu holds Open gofi and Start gofi.
Item {
    id: idle

    required property PlayerModel player
    property bool stacked: false
    property bool tiny: false
    // A bar holds the state and the button in one row.
    readonly property bool oneRow: height < Kirigami.Units.gridUnit * 5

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

    // Tiny shows the tile alone.
    Cover {
        visible: idle.tiny
        anchors.centerIn: parent
        width: Math.min(idle.width, idle.height) - 2 * Kirigami.Units.largeSpacing
        height: width
    }

    // Stacked centres the tile, the state, and the button as one group.
    ColumnLayout {
        visible: idle.stacked && !idle.tiny
        anchors.centerIn: parent
        width: parent.width - 2 * idle.padding
        spacing: Kirigami.Units.largeSpacing

        Cover {
            Layout.alignment: Qt.AlignHCenter
            Layout.preferredWidth: Math.min(idle.width * 0.5, idle.height * 0.45)
            Layout.preferredHeight: Layout.preferredWidth
        }
        State {
            Layout.fillWidth: true
            horizontalAlignment: Text.AlignHCenter
        }
        Action {
            Layout.alignment: Qt.AlignHCenter
        }
    }

    // Side by side has the tile at the full height, with the state at the top and the button at the
    // foot, or both in one row in a bar.
    RowLayout {
        visible: !idle.stacked && !idle.tiny
        anchors.fill: parent
        anchors.margins: idle.oneRow ? Kirigami.Units.largeSpacing : idle.padding
        spacing: idle.padding

        Cover {
            Layout.preferredWidth: idle.height - 2 * (idle.oneRow ? Kirigami.Units.largeSpacing : idle.padding)
            Layout.preferredHeight: Layout.preferredWidth
        }
        GridLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            flow: idle.oneRow ? GridLayout.LeftToRight : GridLayout.TopToBottom
            columnSpacing: idle.padding
            rowSpacing: 0

            State {
                Layout.fillWidth: true
                Layout.alignment: idle.oneRow ? Qt.AlignVCenter : Qt.AlignTop
            }
            Item {
                visible: !idle.oneRow
                Layout.fillHeight: true
            }
            Action {
                Layout.alignment: idle.oneRow ? Qt.AlignVCenter : Qt.AlignLeft
            }
        }
    }
}
