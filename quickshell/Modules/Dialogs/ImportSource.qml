import QtQuick
import qs.Common
import qs.DCommon.Widgets

// A place games are imported from, and what was found there.
Item {
    id: root

    required property var source
    readonly property var icons: ({
            "folder": "folder"
        })

    implicitHeight: Math.max(icon.height, texts.height)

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
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter

        StyledText {
            width: parent.width
            text: Paths.shortenHome(root.source.path)
            elide: Text.ElideMiddle
            wrapMode: Text.NoWrap
        }

        StyledText {
            width: parent.width
            text: {
                if (root.source.error)
                    return I18n.tr("Can't be read");
                if (root.source.new + root.source.known === 0)
                    return I18n.tr("No Linux games found");
                if (root.source.known === 0)
                    return I18n.tr("%1 new").arg(root.source.new);
                return I18n.tr("%1 new, %2 already in your library").arg(root.source.new).arg(root.source.known);
            }
            font.pixelSize: Theme.fontSizeSmall
            color: root.source.error ? Theme.error : Theme.surfaceVariantText
            wrapMode: Text.Wrap
        }
    }
}
