// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.components as PlasmaComponents3
import org.kde.plasma.core as PlasmaCore
import org.kde.plasma.plasmoid

// Panel view: the cover, the title over the artist, and previous, play or pause, and next. A
// vertical panel stacks the cover over the buttons, and on the desktop, where the widget is too
// short for the full view, the title and artist sit over the buttons beside the cover. With
// nothing playing it shows gofi's icon alone. A left click opens the popup, a middle click plays
// or pauses, and the wheel changes the volume. The buttons take no tooltips of their own, since
// the widget's tooltip shows the track on hover.
MouseArea {
    id: compact

    required property PlayerModel player
    required property PlasmoidItem plasmoidItem

    readonly property bool vertical: Plasmoid.formFactor === PlasmaCore.Types.Vertical
    readonly property bool onDesktop: Plasmoid.formFactor === PlasmaCore.Types.Planar
        || Plasmoid.formFactor === PlasmaCore.Types.MediaCenter
    readonly property bool stacked: onDesktop && player.hasTrack
    readonly property real side: vertical ? width : height
    readonly property real coverSide: Math.max(Kirigami.Units.iconSizes.small, side - Kirigami.Units.smallSpacing * 2)
    // A wheel notch is 120 units, and each notch steps the volume by 5%.
    readonly property real wheelNotch: 120
    readonly property real volumeStep: 0.05

    property real wheelDelta: 0

    acceptedButtons: Qt.LeftButton | Qt.MiddleButton
    hoverEnabled: true

    Accessible.name: player.hasTrack ? player.tooltipText : player.idleText
    Accessible.role: Accessible.Button

    Layout.minimumWidth: vertical ? -1 : layout.implicitWidth
    Layout.preferredWidth: vertical ? -1 : layout.implicitWidth
    Layout.minimumHeight: vertical ? layout.implicitHeight : -1
    Layout.preferredHeight: vertical ? layout.implicitHeight : -1

    onClicked: mouse => {
        if (mouse.button === Qt.MiddleButton) {
            player.toggle();
        } else {
            plasmoidItem.expanded = !plasmoidItem.expanded;
        }
    }

    onWheel: wheel => {
        wheelDelta += wheel.angleDelta.y !== 0 ? wheel.angleDelta.y : wheel.angleDelta.x;
        const notches = Math.trunc(wheelDelta / wheelNotch);
        if (notches !== 0) {
            wheelDelta -= notches * wheelNotch;
            player.stepVolume(notches * volumeStep);
        }
    }

    GridLayout {
        id: layout

        anchors.centerIn: parent
        visible: !compact.stacked
        flow: compact.vertical ? GridLayout.TopToBottom : GridLayout.LeftToRight
        rowSpacing: Kirigami.Units.smallSpacing
        columnSpacing: Kirigami.Units.smallSpacing

        Kirigami.Icon {
            Layout.preferredWidth: compact.coverSide
            Layout.preferredHeight: compact.coverSide
            visible: !compact.player.hasTrack
            source: "gofi"
        }

        Cover {
            Layout.preferredWidth: compact.coverSide
            Layout.preferredHeight: compact.coverSide
            visible: compact.player.hasTrack
            source: compact.player.hasTrack ? compact.player.track.artUrl : ""
        }

        ColumnLayout {
            Layout.maximumWidth: Kirigami.Units.gridUnit * 8
            Layout.leftMargin: Kirigami.Units.smallSpacing
            visible: compact.player.hasTrack && !compact.vertical
            spacing: 0

            PlasmaComponents3.Label {
                Layout.fillWidth: true
                text: compact.player.hasTrack ? compact.player.track.title : ""
                textFormat: Text.PlainText
                elide: Text.ElideRight
                maximumLineCount: 1
            }
            PlasmaComponents3.Label {
                Layout.fillWidth: true
                visible: text !== ""
                text: compact.player.hasTrack ? compact.player.track.artist : ""
                textFormat: Text.PlainText
                elide: Text.ElideRight
                maximumLineCount: 1
                font: Kirigami.Theme.smallFont
                color: Kirigami.Theme.disabledTextColor
            }
        }

        // Keyed by count, so a change of play or pause never rebuilds the buttons.
        Repeater {
            model: compact.player.hasTrack ? compact.controls.length : 0

            delegate: PlasmaComponents3.ToolButton {
                required property int index
                readonly property var control: compact.controls[index]
                Layout.preferredWidth: compact.vertical ? compact.side : implicitHeight
                icon.name: control.icon
                display: PlasmaComponents3.AbstractButton.IconOnly
                text: control.text
                onClicked: control.run()
            }
        }
    }

    // On the desktop: the cover beside the title and the artist, with the buttons centred under
    // them.
    RowLayout {
        id: stack

        anchors.fill: parent
        anchors.margins: Kirigami.Units.smallSpacing
        visible: compact.stacked
        spacing: Kirigami.Units.largeSpacing

        Cover {
            Layout.preferredWidth: stack.height
            Layout.preferredHeight: stack.height
            source: compact.player.hasTrack ? compact.player.track.artUrl : ""
        }

        ColumnLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            spacing: 0

            PlasmaComponents3.Label {
                Layout.fillWidth: true
                text: compact.player.hasTrack ? compact.player.track.title : ""
                textFormat: Text.PlainText
                font.weight: Font.Bold
                elide: Text.ElideRight
                maximumLineCount: 1
            }
            PlasmaComponents3.Label {
                Layout.fillWidth: true
                visible: text !== ""
                text: compact.player.hasTrack ? compact.player.track.artist : ""
                textFormat: Text.PlainText
                elide: Text.ElideRight
                maximumLineCount: 1
                font: Kirigami.Theme.smallFont
                color: Kirigami.Theme.disabledTextColor
            }
            Item {
                Layout.fillHeight: true
            }
            RowLayout {
                Layout.alignment: Qt.AlignHCenter
                spacing: 0

                // Keyed by count, as the panel's buttons are.
                Repeater {
                    model: compact.stacked ? compact.controls.length : 0

                    delegate: PlasmaComponents3.ToolButton {
                        required property int index
                        readonly property var control: compact.controls[index]
                        icon.name: control.icon
                        display: PlasmaComponents3.AbstractButton.IconOnly
                        text: control.text
                        onClicked: control.run()
                    }
                }
            }
        }
    }

    readonly property var controls: [
        { icon: "media-skip-backward", text: i18nc("@action:button", "Previous"), run: () => player.previous() },
        {
            icon: player.playing ? "media-playback-pause" : "media-playback-start",
            text: player.playing ? i18nc("@action:button", "Pause") : i18nc("@action:button", "Play"),
            run: () => player.toggle(),
        },
        { icon: "media-skip-forward", text: i18nc("@action:button", "Next"), run: () => player.next() },
    ]
}
