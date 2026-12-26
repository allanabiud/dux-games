pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

FocusScope {
    id: root

    focus: true

    required property var game
    property real topInset: 0
    // 0 to 1 while the page opens: the text follows the artwork in.
    property real arrival: 1
    readonly property real textArrival: Math.max(0, Math.min(1, (arrival - 0.45) / 0.55))
    readonly property bool running: Games.isRunning(game?.id ?? "")
    readonly property bool windows: Games.isWindows(game)
    readonly property real sideInset: width > 720 ? Theme.spacingXL * 2 : Theme.spacingL
    readonly property var details: game ? [
        {
            "label": I18n.tr("Playtime"),
            "value": Games.playtime(game)
        },
        {
            "label": I18n.tr("Last played"),
            "value": Games.lastPlayed(game)
        },
        ...(game.launcher && !windows ? [] : [
            {
                "label": I18n.tr("Platform"),
                "value": windows ? I18n.tr("Windows") : I18n.tr("Linux"),
                "logo": true
            }
        ]),
        ...(windows && !game.launcher ? [
            {
                "label": I18n.tr("Runs with"),
                "value": Runners.nameFor(game)
            }
        ] : []),
        ...(game.collections?.length > 0 ? [
            {
                "label": I18n.tr("Collections"),
                "value": game.collections.join(", ")
            }
        ] : []),
        {
            "label": I18n.tr("Starts"),
            "value": game.launcher ? I18n.tr("Through %1").arg(Games.launcherName(game)) : Paths.shortenHome(game.exec) + (game.args ? " " + game.args : "")
        }
    ] : []

    onWindowsChanged: {
        if (windows)
            Runners.refresh();
    }

    signal backRequested
    signal editRequested
    signal artworkRequested
    signal removeRequested
    signal settingsRequested
    signal collectionRequested
    signal savesRequested
    signal logsRequested

    OnDemand {
        id: logsMenu

        sourceComponent: DMenu {
            parent: logs

            MenuAction {
                iconName: "folder_open"
                text: I18n.tr("Open logs")
                onClicked: {
                    logsMenu.item.close();
                    Qt.openUrlExternally(Paths.fileUrl(root.game.logs));
                }
            }

            MenuAction {
                iconName: "subject"
                text: root.running ? I18n.tr("Live logs") : I18n.tr("Last run's log")
                onClicked: {
                    logsMenu.item.close();
                    root.logsRequested();
                }
            }
        }
    }

    OnDemand {
        id: collections

        sourceComponent: CollectionsMenu {
            parent: collect
            game: root.game
            onNewRequested: root.collectionRequested()
        }
    }

    component RoundButton: DActionButton {
        buttonSize: Theme.buttonHeightM
        iconSize: Theme.iconSize
        iconColor: Theme.surfaceText
        backgroundColor: Theme.withAlpha(Theme.hostSurface, 0.6)
        tooltipSide: "top"
        Accessible.name: tooltipText
    }

    Backdrop {
        anchors.fill: parent
        game: root.game
        shift: page.contentY
    }

    DFlickable {
        id: page

        anchors.fill: parent
        contentHeight: Math.max(height, body.height + root.topInset + back.height + Theme.spacingXL * 3 + Gamepad.hintsHeight)
        clip: true

        Column {
            id: body

            x: root.sideInset
            y: page.contentHeight - height - Theme.spacingXL * 1.5 - Gamepad.hintsHeight + (1 - root.textArrival) * Theme.spacingXL * 2
            opacity: root.textArrival
            width: parent.width - root.sideInset * 2
            spacing: Theme.spacingXL

            GameTitle {
                width: Math.min(parent.width, 760)
                logoHeight: Math.max(72, Math.min(220, root.height * 0.26))
                game: root.game
            }

            Flow {
                width: parent.width
                spacing: Theme.spacingS

                PlayButton {
                    id: play
                    focus: true
                    KeyNavigation.right: edit
                    KeyNavigation.up: back
                    game: root.game
                }

                RoundButton {
                    id: edit
                    KeyNavigation.right: art
                    KeyNavigation.up: back
                    iconName: "edit"
                    tooltipText: I18n.tr("Edit")
                    onClicked: root.editRequested()
                }

                RoundButton {
                    id: art
                    KeyNavigation.right: favorite
                    KeyNavigation.up: back
                    iconName: "image"
                    tooltipText: I18n.tr("Artwork")
                    onClicked: Artwork.hasKey ? root.artworkRequested() : root.settingsRequested()
                }

                RoundButton {
                    id: favorite
                    KeyNavigation.right: collect
                    KeyNavigation.up: back
                    iconName: "star"
                    iconFilled: root.game?.favorite === true
                    iconColor: iconFilled ? Theme.primary : Theme.surfaceText
                    tooltipText: root.game?.favorite ? I18n.tr("Remove from favorites") : I18n.tr("Add to favorites")
                    onClicked: Games.setFavorite(root.game, !root.game.favorite)
                }

                RoundButton {
                    id: collect
                    KeyNavigation.right: saves.visible ? saves : logs
                    KeyNavigation.up: back
                    iconName: "collections_bookmark"
                    tooltipText: I18n.tr("Collections")
                    onClicked: collections.get().openAt(0, height)
                }

                RoundButton {
                    id: saves
                    visible: !root.game?.launcher
                    KeyNavigation.right: logs
                    KeyNavigation.up: back
                    iconName: "save"
                    tooltipText: I18n.tr("Saves")
                    onClicked: root.savesRequested()
                }

                RoundButton {
                    id: logs
                    KeyNavigation.right: hide
                    KeyNavigation.up: back
                    visible: !!root.game?.logs
                    iconName: "description"
                    tooltipText: I18n.tr("Logs")
                    onClicked: logsMenu.get().openAt(0, height)
                }

                RoundButton {
                    id: hide
                    KeyNavigation.right: remove
                    KeyNavigation.up: back
                    iconName: root.game?.hidden ? "visibility" : "visibility_off"
                    tooltipText: root.game?.hidden ? I18n.tr("Unhide") : I18n.tr("Hide")
                    onClicked: Games.setHidden(root.game, !root.game.hidden)
                }

                RoundButton {
                    id: remove
                    KeyNavigation.up: back
                    enabled: !root.running
                    iconName: "delete"
                    iconColor: enabled ? Theme.error : Theme.surfaceVariantText
                    tooltipText: I18n.tr("Remove")
                    onClicked: root.removeRequested()
                }
            }

            Flow {
                width: parent.width
                spacing: Theme.spacingXL * 2

                Repeater {
                    model: root.details

                    Column {
                        id: info

                        required property var modelData

                        spacing: Theme.spacingXXS

                        StyledText {
                            text: info.modelData.label
                            font.pixelSize: Theme.fontSizeSmall
                            color: Theme.surfaceTextMedium
                        }

                        Row {
                            spacing: Theme.spacingS

                            PlatformLogo {
                                anchors.verticalCenter: parent.verticalCenter
                                visible: info.modelData.logo === true
                                game: root.game
                            }

                            StyledText {
                                width: Math.min(implicitWidth, body.width)
                                text: info.modelData.value
                                font.pixelSize: Theme.fontSizeLarge
                                elide: Text.ElideMiddle
                                wrapMode: Text.NoWrap
                            }
                        }
                    }
                }
            }
        }
    }

    DActionButton {
        id: back

        opacity: root.textArrival

        KeyNavigation.down: play

        x: Theme.spacingL
        y: Math.max(root.topInset, Theme.spacingL)
        buttonSize: Theme.iconButtonSize
        iconName: "arrow_back"
        iconColor: Theme.surfaceText
        backgroundColor: Theme.withAlpha(Theme.hostSurface, 0.6)
        tooltipText: I18n.tr("Back")
        onClicked: root.backRequested()
    }
}
