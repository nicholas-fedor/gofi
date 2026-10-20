// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.components as PlasmaComponents3

// Previous, play or pause and next, with shuffle and repeat at either end when full. Full also
// makes the play button larger. Without skips, play or pause stands alone.
RowLayout {
    id: transport

    required property PlayerModel player
    property bool full: false
    property bool skips: true
    property color iconColor: Kirigami.Theme.textColor

    spacing: Kirigami.Units.smallSpacing

    PlasmaComponents3.ToolButton {
        Layout.rightMargin: Kirigami.Units.largeSpacing
        visible: transport.full
        icon.name: "media-playlist-shuffle"
        icon.color: transport.iconColor
        display: PlasmaComponents3.AbstractButton.IconOnly
        text: i18nc("@action:button", "Shuffle")
        checkable: true
        checked: transport.player.shuffle
        onClicked: {
            // The snapshot decides the checked state.
            const on = checked;
            checked = Qt.binding(() => transport.player.shuffle);
            transport.player.setShuffle(on);
        }
        PlasmaComponents3.ToolTip.text: text
        PlasmaComponents3.ToolTip.visible: hovered
    }
    PlasmaComponents3.ToolButton {
        visible: transport.skips
        icon.name: "media-skip-backward"
        icon.color: transport.iconColor
        display: PlasmaComponents3.AbstractButton.IconOnly
        text: i18nc("@action:button", "Previous")
        onClicked: transport.player.previous()
        PlasmaComponents3.ToolTip.text: text
        PlasmaComponents3.ToolTip.visible: hovered
    }
    PlasmaComponents3.ToolButton {
        icon.name: transport.player.playing ? "media-playback-pause" : "media-playback-start"
        icon.width: transport.full ? Kirigami.Units.iconSizes.medium : Kirigami.Units.iconSizes.smallMedium
        icon.height: icon.width
        icon.color: transport.iconColor
        display: PlasmaComponents3.AbstractButton.IconOnly
        text: transport.player.playing ? i18nc("@action:button", "Pause") : i18nc("@action:button", "Play")
        onClicked: transport.player.toggle()
        PlasmaComponents3.ToolTip.text: text
        PlasmaComponents3.ToolTip.visible: hovered
    }
    PlasmaComponents3.ToolButton {
        visible: transport.skips
        icon.name: "media-skip-forward"
        icon.color: transport.iconColor
        display: PlasmaComponents3.AbstractButton.IconOnly
        text: i18nc("@action:button", "Next")
        onClicked: transport.player.next()
        PlasmaComponents3.ToolTip.text: text
        PlasmaComponents3.ToolTip.visible: hovered
    }
    PlasmaComponents3.ToolButton {
        Layout.leftMargin: Kirigami.Units.largeSpacing
        visible: transport.full
        icon.name: transport.player.repeat === "one" ? "media-playlist-repeat-song" : "media-playlist-repeat"
        icon.color: transport.iconColor
        display: PlasmaComponents3.AbstractButton.IconOnly
        text: transport.player.repeat === "one" ? i18nc("@action:button", "Repeat one")
            : transport.player.repeat === "all" ? i18nc("@action:button", "Repeat all")
            : i18nc("@action:button", "Repeat off")
        checkable: true
        checked: transport.player.repeat !== "off"
        onClicked: {
            // The snapshot decides the checked state.
            checked = Qt.binding(() => transport.player.repeat !== "off");
            transport.player.cycleRepeat();
        }
        PlasmaComponents3.ToolTip.text: text
        PlasmaComponents3.ToolTip.visible: hovered
    }
}
