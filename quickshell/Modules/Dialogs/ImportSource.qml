import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services

// A place games are imported from, as a tab of the import dialog.
StyledButton {
    id: root

    // Without one it is the tab that adds a folder.
    property var source: null
    property bool current: false
    property string label: launcher || (source?.path ?? "").split("/").pop() || (source?.path ?? "")
    readonly property bool failed: !!source?.error
    readonly property string launcher: Games.launcherNames[source?.kind ?? ""] ?? ""
    readonly property string logo: failed ? "" : (logos[source?.kind ?? ""] ?? []).map(name => Paths.resolveIconPath(name)).find(path => path !== "") ?? ""
    readonly property var logos: ({
            "lutris": ["lutris", "net.lutris.Lutris"]
        })
    readonly property color contentColor: current ? Theme.onSecondaryContainer : Theme.surfaceText

    implicitHeight: 64
    radius: Theme.cornerRadiusL
    color: current ? Theme.secondaryContainer : "transparent"
    Accessible.role: Accessible.PageTab
    Accessible.name: label + ", " + detail.text

    FocusRing {
        visible: root.visualFocus
    }

    StateLayer {
        control: root
        stateColor: root.contentColor
    }

    Rectangle {
        id: badge

        anchors.left: parent.left
        anchors.leftMargin: Theme.spacingM
        anchors.verticalCenter: parent.verticalCenter
        width: Theme.buttonHeightS
        height: width
        radius: Theme.cornerRadiusM
        color: root.failed ? Theme.errorContainer : root.logo ? "transparent" : root.current ? Theme.withAlpha(root.contentColor, 0.12) : Theme.surfaceContainerHighest

        Image {
            anchors.fill: parent
            visible: root.logo !== ""
            source: root.logo
            sourceSize: Qt.size(96, 96)
            asynchronous: true
        }

        DIcon {
            anchors.centerIn: parent
            visible: root.logo === ""
            name: !root.source ? "create_new_folder" : root.failed ? "folder_off" : root.launcher ? "sports_esports" : "folder"
            filled: root.source !== null
            size: Theme.iconSizeMedium
            color: root.failed ? Theme.onErrorContainer : root.contentColor
        }
    }

    Column {
        anchors.left: badge.right
        anchors.leftMargin: Theme.spacingM
        anchors.right: parent.right
        anchors.rightMargin: Theme.spacingM
        anchors.verticalCenter: parent.verticalCenter

        StyledText {
            width: parent.width
            text: root.label
            color: root.contentColor
            font.weight: Theme.fontWeightMedium
            elide: Text.ElideRight
            wrapMode: Text.NoWrap
        }

        StyledText {
            id: detail

            width: parent.width
            text: {
                if (!root.source)
                    return I18n.tr("Look for games in it");
                if (root.failed)
                    return I18n.tr("Can't be read");
                return root.source.new > 0 ? I18n.tr("%1 new").arg(root.source.new) : I18n.tr("Nothing new");
            }
            color: root.failed ? Theme.error : root.source?.new > 0 && !root.current ? Theme.primary : root.contentColor
            opacity: root.source?.new > 0 || root.failed ? 1 : 0.7
            font.pixelSize: Theme.fontSizeSmall
            elide: Text.ElideRight
            wrapMode: Text.NoWrap
        }
    }
}
