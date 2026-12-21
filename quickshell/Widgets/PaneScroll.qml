import QtQuick
import qs.Common
import qs.DCommon.Widgets

// Scrolls what a SidePanes shows, and follows the focus.
DFlickable {
    id: root

    default property alias content: column.data
    // The page that is shown. Another one starts at its top.
    property string shown: ""
    readonly property Item focusItem: Window.activeFocusItem
    readonly property real ringRoom: Theme.focusRingOffset + Theme.focusRingWidth

    onShownChanged: contentY = 0
    // A row that was just added has its place only after the layout.
    onFocusItemChanged: Qt.callLater(reveal)
    onContentHeightChanged: Qt.callLater(reveal)

    function reveal() {
        for (let at = focusItem; at; at = at.parent) {
            if (at !== column)
                continue;
            const y = focusItem.mapToItem(contentItem, 0, 0).y;
            revealRange(y - Theme.spacingL, y + focusItem.height + Theme.spacingL);
            return;
        }
    }

    anchors.fill: parent
    anchors.margins: -ringRoom
    clip: true
    contentWidth: width
    contentHeight: column.height + ringRoom * 2

    Column {
        id: column

        x: root.ringRoom
        y: root.ringRoom
        width: root.width - root.ringRoom * 2
    }
}
