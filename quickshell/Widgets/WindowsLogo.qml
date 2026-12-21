import QtQuick
import qs.Common
import qs.DCommon.Common as DC
import qs.DCommon.Widgets

// Marks a Windows game.
StyledText {
    property real size: Theme.iconSizeSmall

    text: "\uf17a"
    font.family: DC.Fonts.nerd
    font.pixelSize: size
    wrapMode: Text.NoWrap
    Accessible.role: Accessible.Graphic
    Accessible.name: I18n.tr("Windows game")
}
