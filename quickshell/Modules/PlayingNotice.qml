import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services

// All that is left of the window while a game has the screen.
Item {
    id: root

    property var game: null

    Column {
        anchors.centerIn: parent
        spacing: Theme.spacingL

        DIcon {
            anchors.horizontalCenter: parent.horizontalCenter
            name: "stadia_controller"
            size: 56
            color: Theme.primary
        }

        StyledText {
            anchors.horizontalCenter: parent.horizontalCenter
            text: I18n.tr("Playing %1").arg(root.game?.name ?? "")
            font.pixelSize: Theme.fontSizeXLarge
        }
    }
}
