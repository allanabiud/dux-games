import QtQuick
import qs.Common
import qs.DCommon.Widgets

Rectangle {
    id: root

    property alias text: label.text
    property alias textColor: label.color

    implicitWidth: Math.max(height, label.implicitWidth + Theme.spacingS * 2)
    implicitHeight: label.implicitHeight + Theme.spacingXS
    radius: height / 2
    color: Theme.withAlpha(Theme.surfaceText, 0.14)

    StyledText {
        id: label
        anchors.centerIn: parent
        font.pixelSize: Theme.fontSizeSmall
        font.weight: Theme.fontWeightMedium
    }
}
