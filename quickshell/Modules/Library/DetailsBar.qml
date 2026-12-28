pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// The chosen game, docked along the bottom of the library. Without one it says what is shown. The gamepad opens the
// game's page instead.
Rectangle {
    id: root

    property var game: null
    readonly property var held: game
    // What the library shows, while no game is chosen.
    property string summary: ""
    readonly property bool windows: Games.isWindows(held)
    readonly property bool ownGame: !!held && !held.launcher
    // Narrow windows leave out the playtime first, then the words on Play and the buttons the menu also has.
    readonly property bool roomy: width >= 760
    readonly property bool compact: width < 600

    signal editRequested(var game)
    signal savesRequested(var game)
    signal menuRequested(var game, Item from)

    onWindowsChanged: {
        if (windows)
            Runners.refresh();
    }

    implicitHeight: Theme.iconButtonSize + Theme.spacingL * 2
    color: Theme.surfaceContainer

    Rectangle {
        width: parent.width
        height: 1
        color: Theme.outlineVariant
    }

    StyledText {
        anchors.left: parent.left
        anchors.leftMargin: Theme.spacingL
        anchors.verticalCenter: parent.verticalCenter
        visible: !root.held
        text: root.summary
        color: Theme.surfaceVariantText
    }

    StyledText {
        anchors.right: parent.right
        anchors.rightMargin: Theme.spacingL
        anchors.verticalCenter: parent.verticalCenter
        visible: !root.held && root.roomy
        text: I18n.tr("Choose a game to play it from here")
        color: Theme.surfaceVariantText
    }

    readonly property string about: {
        if (!held)
            return "";
        const parts = [];
        if (!held.launcher || windows)
            parts.push(windows ? I18n.tr("Windows") : I18n.tr("Linux"));
        if (held.launcher)
            parts.push(I18n.tr("Through %1").arg(Games.launcherName(held)));
        else if (windows)
            parts.push(Runners.nameFor(held));
        return parts.join(" · ");
    }

    // The games under the bar take no clicks, hover or wheel turns meant for it; the wheel still scrolls them.
    MouseArea {
        anchors.fill: parent
        acceptedButtons: Qt.LeftButton | Qt.RightButton
        hoverEnabled: true
        onWheel: wheel => wheel.accepted = false
    }

    Column {
        anchors.left: parent.left
        anchors.leftMargin: Theme.spacingL
        anchors.right: stats.visible ? stats.left : actions.left
        anchors.rightMargin: Theme.spacingL
        anchors.verticalCenter: parent.verticalCenter
        visible: !!root.held
        spacing: Theme.spacingXXS

        StyledText {
            width: parent.width
            text: root.held?.name ?? ""
            font.pixelSize: Theme.fontSizeXLarge
            font.weight: Theme.fontWeightBold
            elide: Text.ElideRight
            wrapMode: Text.NoWrap
        }

        Row {
            width: parent.width
            spacing: Theme.spacingXS

            PlatformLogo {
                id: platform

                anchors.verticalCenter: parent.verticalCenter
                visible: !!root.held && (!root.held.launcher || root.windows)
                game: root.held
                color: Theme.surfaceVariantText
            }

            StyledText {
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - (platform.visible ? platform.width + parent.spacing : 0)
                text: root.about
                color: Theme.surfaceVariantText
                elide: Text.ElideRight
                wrapMode: Text.NoWrap
            }
        }
    }

    Row {
        id: stats

        anchors.right: divider.left
        anchors.rightMargin: Theme.spacingL
        anchors.verticalCenter: parent.verticalCenter
        spacing: Theme.spacingXL
        visible: root.roomy && !!root.held

        Repeater {
            model: root.held ? [[I18n.tr("Playtime"), Games.playtime(root.held)], [I18n.tr("Last played"), Games.lastPlayed(root.held)]] : []

            Column {
                required property var modelData

                spacing: Theme.spacingXXS

                StyledText {
                    text: parent.modelData[0]
                    font.pixelSize: Theme.fontSizeSmall
                    color: Theme.surfaceVariantText
                }

                StyledText {
                    text: parent.modelData[1]
                    font.pixelSize: Theme.fontSizeMedium
                }
            }
        }
    }

    Rectangle {
        id: divider

        anchors.right: actions.left
        anchors.rightMargin: Theme.spacingM
        anchors.verticalCenter: parent.verticalCenter
        visible: stats.visible
        width: 1
        height: Theme.iconButtonSize - Theme.spacingXS
        color: Theme.outlineVariant
    }

    // A click on these leaves the keyboard on the games.
    Row {
        id: actions

        anchors.right: parent.right
        anchors.rightMargin: Theme.spacingL
        anchors.verticalCenter: parent.verticalCenter
        visible: !!root.held
        spacing: Theme.spacingXS

        DActionButton {
            anchors.verticalCenter: play.verticalCenter
            focusPolicy: Qt.TabFocus
            iconName: "star"
            iconFilled: root.held?.favorite === true
            iconColor: iconFilled ? Theme.primary : Theme.surfaceText
            tooltipText: root.held?.favorite ? I18n.tr("Remove from favorites") : I18n.tr("Add to favorites")
            Accessible.name: tooltipText
            onClicked: Games.setFavorite(root.held, !root.held.favorite)
        }

        DActionButton {
            anchors.verticalCenter: play.verticalCenter
            focusPolicy: Qt.TabFocus
            visible: !root.compact
            iconName: "edit"
            iconColor: Theme.surfaceText
            tooltipText: I18n.tr("Edit (F2)")
            Accessible.name: I18n.tr("Edit")
            onClicked: root.editRequested(root.held)
        }

        DActionButton {
            anchors.verticalCenter: play.verticalCenter
            focusPolicy: Qt.TabFocus
            visible: root.ownGame && !root.compact
            iconName: "save"
            iconColor: Theme.surfaceText
            tooltipText: I18n.tr("Saves")
            Accessible.name: tooltipText
            onClicked: root.savesRequested(root.held)
        }

        DActionButton {
            id: more

            anchors.verticalCenter: play.verticalCenter
            focusPolicy: Qt.TabFocus
            iconName: "more_vert"
            iconColor: Theme.surfaceText
            tooltipText: I18n.tr("More")
            Accessible.name: tooltipText
            onClicked: root.menuRequested(root.held, more)
        }

        PlayButton {
            id: play

            focusPolicy: Qt.TabFocus
            compact: root.compact
            game: root.held
        }
    }
}
