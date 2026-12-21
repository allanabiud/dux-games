import QtQuick
import qs.DCommon.Common as DC
import qs.DCommon.Widgets

// A menu row that never takes the focus itself. One that did would keep it the next time the menu opens, and Enter
// would run that row again instead of the marked one.
DMenuItem {
    id: root

    // A character of the Nerd Font, for logos that DIcon doesn't have. The blank icon keeps its place.
    property string logo: ""

    focusPolicy: Qt.NoFocus
    iconName: logo ? " " : ""

    StyledText {
        x: DC.Style.spacingM
        width: DC.Style.menuItemIconSize
        anchors.verticalCenter: parent.verticalCenter
        visible: root.logo !== ""
        text: root.logo
        font.family: DC.Fonts.nerd
        font.pixelSize: DC.Style.menuItemIconSize
        color: root.iconColor
        horizontalAlignment: Text.AlignHCenter
        wrapMode: Text.NoWrap
    }
}
