import QtQuick
import qs.Common
import qs.DCommon.Widgets

// A heading of the list view. One with a sort key sorts the library by it.
Item {
    id: root

    property string text: ""
    property string sortKey: ""
    readonly property bool sorting: sortKey !== "" && SettingsData.sortBy === sortKey

    implicitWidth: label.implicitWidth
    implicitHeight: label.implicitHeight
    Accessible.role: sortKey ? Accessible.Button : Accessible.StaticText
    Accessible.name: text
    Accessible.onPressAction: sort()

    function sort() {
        if (sortKey)
            SettingsData.sortBy = sortKey;
    }

    HoverHandler {
        enabled: root.sortKey !== ""
        cursorShape: Qt.PointingHandCursor
    }

    TapHandler {
        enabled: root.sortKey !== ""
        onTapped: root.sort()
    }

    StyledText {
        id: label

        anchors.verticalCenter: parent.verticalCenter
        text: root.text
        color: root.sorting ? Theme.primary : Theme.surfaceVariantText
        font.pixelSize: Theme.fontSizeSmall
        font.weight: Theme.fontWeightMedium
    }
}
