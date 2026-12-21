import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services

// A place games are imported from, and what was found there.
Item {
    id: root

    required property var source
    property bool busy: false

    signal playtimeRequested

    readonly property var icons: ({
            "folder": "folder",
            "lutris": "sports_esports"
        })

    implicitHeight: Math.max(icon.height, texts.height, take.visible ? take.height : 0)

    DIcon {
        id: icon

        anchors.verticalCenter: parent.verticalCenter
        name: root.source.error ? "error" : root.icons[root.source.kind]
        size: Theme.iconSizeMedium
        color: root.source.error ? Theme.error : Theme.surfaceVariantText
    }

    Column {
        id: texts

        anchors.left: icon.right
        anchors.leftMargin: Theme.spacingM
        anchors.right: take.visible ? take.left : parent.right
        anchors.rightMargin: take.visible ? Theme.spacingM : 0
        anchors.verticalCenter: parent.verticalCenter

        StyledText {
            width: parent.width
            text: Games.launcherNames[root.source.kind] ?? Paths.shortenHome(root.source.path)
            elide: Text.ElideMiddle
            wrapMode: Text.NoWrap
        }

        StyledText {
            width: parent.width
            text: {
                if (root.source.error)
                    return I18n.tr("Can't be read");
                if (root.source.new + root.source.known === 0)
                    return I18n.tr("No games found");
                if (root.source.known === 0)
                    return I18n.tr("%1 new").arg(root.source.new);
                return I18n.tr("%1 new, %2 already in your library").arg(root.source.new).arg(root.source.known);
            }
            font.pixelSize: Theme.fontSizeSmall
            color: root.source.error ? Theme.error : Theme.surfaceVariantText
            wrapMode: Text.Wrap
        }
    }

    DButton {
        id: take

        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        visible: root.source.playtime > 0
        enabled: !root.busy
        variant: "tonal"
        text: I18n.tr("Add %1 of playtime").arg(Games.duration(root.source.playtime))
        onClicked: root.playtimeRequested()
    }
}
