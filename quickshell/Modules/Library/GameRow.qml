import QtQuick
import Quickshell.Widgets
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// A game in the list view: its icon, name, where it comes from, playtime and when it was last played.
Item {
    id: root

    required property var game
    // Where the keyboard or the gamepad is; its ring shows only while they are in use.
    property bool current: false
    readonly property bool ringed: current && Gamepad.pointerless
    // The game the details show, marked without a ring.
    property bool chosen: false
    // A pointer left over the window would mark a second game while the keyboard or the gamepad moves.
    readonly property bool hovered: hover.hovered && !Gamepad.pointerless
    // How wide each column after the name is, and whether there is room for them.
    property real columnWidth: 140
    property bool wide: true
    readonly property bool running: Games.isRunning(game.id)

    property alias coverItem: cover

    signal opened
    signal played
    signal menuRequested

    function origin() {
        const launcher = Games.launcherName(game);
        if (launcher)
            return launcher;
        return Games.isWindows(game) ? I18n.tr("Windows") : I18n.tr("Linux");
    }

    Accessible.role: Accessible.Button
    Accessible.name: game.name
    Accessible.onPressAction: opened()

    HoverHandler {
        id: hover
        cursorShape: Qt.PointingHandCursor
    }

    TapHandler {
        onTapped: root.opened()
        onDoubleTapped: root.played()
    }

    TapHandler {
        acceptedButtons: Qt.RightButton
        onTapped: root.menuRequested()
    }

    Rectangle {
        anchors.fill: parent
        anchors.margins: Theme.spacingXXS
        radius: Theme.cornerRadiusL
        color: root.chosen ? Theme.selectedContainer : root.hovered || root.ringed ? Theme.withAlpha(Theme.surfaceText, Theme.stateLayerHover) : "transparent"
        border.width: root.ringed ? Theme.currentRingWidth : 0
        border.color: Theme.focusRingColor
    }

    ClippingRectangle {
        id: cover

        anchors.left: parent.left
        anchors.leftMargin: Theme.spacingM
        anchors.verticalCenter: parent.verticalCenter
        width: Theme.iconSizeLarge + Theme.spacingS
        height: width
        radius: Theme.cornerRadiusM
        color: Theme.cardSurface

        GameArt {
            anchors.fill: parent
            game: root.game
            kind: "icon"
            opacity: root.game?.gone ? Theme.goneOpacity : 1
            iconSize: Math.round(parent.width * 0.7)
        }
    }

    StyledText {
        anchors.left: cover.right
        anchors.leftMargin: Theme.spacingM
        anchors.right: details.left
        anchors.rightMargin: Theme.spacingM
        anchors.verticalCenter: parent.verticalCenter
        text: root.running ? I18n.tr("%1 · playing").arg(root.game.name) : root.game.name
        color: root.running ? Theme.tertiary : Theme.surfaceText
        font.weight: Theme.fontWeightMedium
        elide: Text.ElideRight
        wrapMode: Text.NoWrap
    }

    Row {
        id: details

        anchors.right: play.left
        anchors.rightMargin: Theme.spacingS
        anchors.verticalCenter: parent.verticalCenter

        DIcon {
            anchors.verticalCenter: parent.verticalCenter
            width: Theme.iconSizeSmall + Theme.spacingM
            name: "star"
            filled: true
            size: Theme.iconSizeSmall
            color: Theme.primary
            opacity: root.game.favorite === true ? 1 : 0
            Accessible.name: I18n.tr("Favorite")
        }

        // Where it comes from, with the logo of its platform when that is known.
        Row {
            anchors.verticalCenter: parent.verticalCenter
            width: root.columnWidth
            spacing: Theme.spacingXS
            visible: root.wide

            PlatformLogo {
                id: platform

                anchors.verticalCenter: parent.verticalCenter
                visible: !root.game.launcher || windows
                game: root.game
                color: Theme.surfaceVariantText
            }

            StyledText {
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - (platform.visible ? platform.width + parent.spacing : 0)
                text: root.origin()
                color: Theme.surfaceVariantText
                elide: Text.ElideRight
                wrapMode: Text.NoWrap
            }
        }

        Repeater {
            model: root.wide ? [Games.playtime(root.game), Games.lastPlayed(root.game)] : [Games.playtime(root.game)]

            StyledText {
                required property string modelData

                anchors.verticalCenter: parent?.verticalCenter
                width: root.columnWidth
                text: modelData
                color: Theme.surfaceVariantText
                elide: Text.ElideRight
                wrapMode: Text.NoWrap
            }
        }
    }

    DActionButton {
        id: play

        anchors.right: parent.right
        anchors.rightMargin: Theme.spacingM
        anchors.verticalCenter: parent.verticalCenter
        opacity: root.hovered || root.ringed || root.chosen || root.running ? 1 : 0
        buttonSize: Theme.iconButtonSize
        focusPolicy: Qt.NoFocus
        iconFilled: true
        iconName: root.running ? "stop" : "play_arrow"
        iconColor: root.running ? Theme.onTertiaryContainer : Theme.onPrimary
        backgroundColor: root.running ? Theme.tertiaryContainer : Theme.primary
        Accessible.name: root.running ? I18n.tr("Stop") : I18n.tr("Play")
        enabled: !Games.isStopping(root.game.id) && opacity > 0
        onClicked: Games.toggle(root.game)
    }
}
