import QtQuick
import Quickshell.Widgets
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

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
    readonly property bool marked: hovered || ringed || chosen
    property string kind: "grid"
    property real ratio: 1.5
    readonly property bool small: kind === "icon"
    readonly property bool running: Games.isRunning(game.id)
    // The cover rises a little under the pointer or the selection.
    readonly property real lift: marked ? Theme.coverLift : 1

    property alias coverItem: cover

    signal opened
    signal played
    signal menuRequested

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
        anchors.fill: cover
        anchors.margins: -Theme.currentRingRoom
        radius: cover.radius + Theme.currentRingRoom
        scale: cover.scale
        color: "transparent"
        border.width: Theme.currentRingWidth
        border.color: root.ringed ? Theme.focusRingColor : Theme.withAlpha(Theme.surfaceText, 0.5)
        visible: root.ringed || root.hovered
    }

    ClippingRectangle {
        id: cover

        anchors.top: parent.top
        anchors.topMargin: Theme.spacingS
        anchors.horizontalCenter: parent.horizontalCenter
        width: parent.width - Theme.spacingL
        height: Math.round(width * root.ratio)
        radius: Theme.cornerRadiusL
        color: Theme.cardSurface
        scale: root.lift

        Behavior on scale {
            enabled: Theme.animationsEnabled
            NumberAnimation {
                duration: Theme.expressiveDurations.expressiveFastEffects
                easing.type: Easing.OutCubic
            }
        }

        GameArt {
            id: art
            anchors.fill: parent
            game: root.game
            kind: root.kind
            opacity: root.game?.gone ? Theme.goneOpacity : 1
            iconSize: Math.round(Math.min(parent.width, parent.height) * (root.small ? 0.7 : 0.45))
        }

        // Stands in for a shadow under the logo, which would cost an effect for every tile.
        Rectangle {
            anchors.fill: parent
            visible: root.kind === "hero" && art.hasArt
            gradient: Gradient {
                GradientStop {
                    position: 0.35
                    color: Theme.withAlpha(Theme.scrimColor, 0)
                }
                GradientStop {
                    position: 1
                    color: Theme.withAlpha(Theme.scrimColor, 0.6)
                }
            }
        }

        // Logos come thousands of pixels wide; the cached copy keeps a full grid quick.
        CachingImage {
            anchors.left: parent.left
            anchors.bottom: parent.bottom
            anchors.margins: Theme.spacingL
            width: parent.width * 0.5
            height: parent.height * 0.45
            imagePath: root.kind === "hero" ? root.game.art?.logo ?? "" : ""
            maxCacheSize: 512
            cacheVariant: "logo"
            animate: false
            fillMode: Image.PreserveAspectFit
            visible: status === Image.Ready && art.hasArt
        }

        // The platform, and the day the game was last played while it is the one hovered or chosen; a cover has no
        // room for the time.
        Rectangle {
            readonly property bool told: !root.small && root.marked && !root.running

            anchors.top: parent.top
            anchors.left: parent.left
            anchors.margins: root.small ? Theme.spacingXS : Theme.spacingS
            width: Math.min(badge.implicitWidth + Theme.spacingS, parent.width - star.size - Theme.spacingL * 2)
            height: logo.size + Theme.spacingS
            radius: height / 2
            clip: true
            color: Theme.withAlpha(Theme.hostSurface, 0.75)
            visible: Games.isWindows(root.game) || told

            Row {
                id: badge

                anchors.verticalCenter: parent.verticalCenter
                x: Theme.spacingS / 2
                spacing: Theme.spacingXS

                PlatformLogo {
                    id: logo
                    anchors.verticalCenter: parent.verticalCenter
                    visible: Games.isWindows(root.game)
                    game: root.game
                    size: root.small ? 10 : 14
                }

                StyledText {
                    anchors.verticalCenter: parent.verticalCenter
                    visible: parent.parent.told
                    rightPadding: Theme.spacingXS
                    leftPadding: logo.visible ? 0 : Theme.spacingXS
                    text: root.game.lastPlayed ? I18n.tr("Last played %1").arg(Games.day(root.game.lastPlayed * 1000)) : I18n.tr("Not played yet")
                    font.pixelSize: Theme.fontSizeSmall
                    color: Theme.surfaceText
                }
            }
        }

        Rectangle {
            anchors.top: parent.top
            anchors.right: parent.right
            anchors.margins: root.small ? Theme.spacingXS : Theme.spacingS
            width: star.size + Theme.spacingS
            height: width
            radius: height / 2
            color: Theme.withAlpha(Theme.hostSurface, 0.75)
            visible: root.game.favorite === true

            DIcon {
                id: star
                anchors.centerIn: parent
                name: "star"
                filled: true
                size: root.small ? 10 : 14
                color: Theme.primary
                Accessible.name: I18n.tr("Favorite")
            }
        }

        DActionButton {
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            anchors.margins: root.small ? Theme.spacingXS : Theme.spacingS
            visible: root.marked || root.running
            buttonSize: root.small ? Theme.buttonHeightXS : Theme.iconButtonSize
            focusPolicy: Qt.NoFocus
            iconFilled: true
            iconName: root.running ? "stop" : "play_arrow"
            iconColor: root.running ? Theme.onTertiaryContainer : Theme.onPrimary
            backgroundColor: root.running ? Theme.tertiaryContainer : Theme.primary
            Accessible.name: root.running ? I18n.tr("Stop") : I18n.tr("Play")
            enabled: !Games.isStopping(root.game.id)
            onClicked: Games.toggle(root.game)
        }
    }

    StyledText {
        anchors.top: cover.bottom
        // Clear of the lifted cover and its ring.
        anchors.topMargin: Math.ceil(cover.height * (Theme.coverLift - 1) / 2 + Theme.currentRingRoom * Theme.coverLift) + Theme.spacingXS
        anchors.left: cover.left
        anchors.right: cover.right
        text: root.running ? I18n.tr("%1 · playing").arg(root.game.name) : root.game.name
        color: root.running ? Theme.tertiary : root.marked ? Theme.primary : Theme.surfaceText
        font.weight: Theme.fontWeightMedium
        horizontalAlignment: root.small ? Text.AlignHCenter : Text.AlignLeft
        elide: Text.ElideRight
        wrapMode: Text.NoWrap
    }
}
