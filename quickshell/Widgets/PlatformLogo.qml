import QtQuick
import qs.Common
import qs.DCommon.Common as DC
import qs.DCommon.Widgets
import qs.Services

StyledText {
    id: root

    property var game: null
    property real size: Theme.iconSizeSmall
    readonly property bool windows: Games.isWindows(game)

    text: windows ? "\uf17a" : "\uf17c"
    font.family: DC.Fonts.nerd
    font.pixelSize: size
    wrapMode: Text.NoWrap
    Accessible.role: Accessible.Graphic
    Accessible.name: windows ? I18n.tr("Windows game") : I18n.tr("Linux game")
}
