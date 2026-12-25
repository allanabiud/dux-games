import QtQuick
import qs.Common
import qs.DCommon.Widgets

// The logo, or the name in large type for a game without one.
Item {
    id: root

    property var game: null
    property real logoHeight: 140
    readonly property bool hasLogo: logo.status === Image.Ready

    implicitHeight: hasLogo ? logo.height : name.implicitHeight
    Accessible.role: Accessible.Heading
    Accessible.name: game?.name ?? ""

    GameLogo {
        id: logo
        width: Math.min(root.width, root.logoHeight * 3)
        height: root.logoHeight
        game: root.game
    }

    StyledText {
        id: name
        width: root.width
        visible: !root.hasLogo && logo.status !== Image.Loading
        text: root.game?.name ?? ""
        // The app's own font, so it matches the rest of the page.
        font.pixelSize: Theme.fontSizeDisplay
        font.weight: Theme.fontWeightBold
        wrapMode: Text.Wrap
        maximumLineCount: 2
        elide: Text.ElideRight
    }
}
