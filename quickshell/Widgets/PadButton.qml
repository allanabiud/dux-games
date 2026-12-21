import QtQuick
import qs.Common
import qs.DCommon.Widgets

// A button of the gamepad. PlayStation's shapes are drawn, as fonts have them thin and in different sizes.
Rectangle {
    id: root

    property alias text: label.text
    property alias textColor: label.color
    // The icon of each shape, and what brings them to the same size.
    readonly property var shape: ({
            "✕": ["close", 1.2],
            "○": ["circle", 1],
            "□": ["square", 1.05],
            "△": ["change_history", 1.1]
        })[text] ?? null

    implicitWidth: shape ? height : Math.max(height, label.implicitWidth + Theme.spacingS * 2)
    implicitHeight: label.implicitHeight + Theme.spacingXS
    radius: height / 2
    color: Theme.withAlpha(Theme.surfaceText, 0.14)

    StyledText {
        id: label
        anchors.centerIn: parent
        visible: root.shape === null
        font.pixelSize: Theme.fontSizeSmall
        font.weight: Theme.fontWeightMedium
    }

    DIcon {
        anchors.centerIn: parent
        // The middle of a triangle is lower than that of its box.
        anchors.verticalCenterOffset: root.text === "△" ? -1 : 0
        visible: root.shape !== null
        name: root.shape?.[0] ?? ""
        size: Math.round(root.height * 0.62 * (root.shape?.[1] ?? 1))
        weight: 600
        color: label.color
    }
}
