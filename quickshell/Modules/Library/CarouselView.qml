pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Widgets
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// One game at a time in front of its own artwork, with its neighbours along the bottom.
FocusScope {
    id: root

    focus: true

    property real topInset: 0
    property var games: []
    property int startIndex: 0
    readonly property var picked: games[Math.max(0, Math.min(list.currentIndex, games.length - 1))] ?? null
    readonly property var game: picked ? Games.find(picked.id) ?? picked : null
    readonly property real coverHeight: Math.round(Math.max(120, Math.min((height - topInset) * 0.42, SettingsData.coverWidth * 2)))

    signal searchRequested
    signal keyPressed
    signal opened(string id)
    signal selected(int index)
    signal menuRequested(var game, Item card)

    function openMenu() {
        const card = list.currentItem;
        if (card)
            menuRequested(game, card);
    }

    function select(index) {
        list.currentIndex = index;
    }

    function step(by) {
        list.currentIndex = Math.max(0, Math.min(list.count - 1, list.currentIndex + by));
    }

    Backdrop {
        anchors.fill: parent
        game: root.game
    }

    WheelHandler {
        property real turned: 0

        acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
        orientation: Qt.Vertical
        onWheel: event => {
            const delta = Math.abs(event.angleDelta.x) > Math.abs(event.angleDelta.y) ? event.angleDelta.x : event.angleDelta.y;
            turned = Math.sign(turned) === -Math.sign(delta) ? delta : turned + delta;
            const steps = Math.trunc(turned / 120);
            if (steps === 0)
                return;
            turned -= steps * 120;
            root.step(-steps);
        }
    }

    Column {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: list.top
        anchors.leftMargin: Theme.spacingXL * 2
        anchors.rightMargin: Theme.spacingXL * 2
        anchors.bottomMargin: Theme.spacingL
        spacing: Theme.spacingM

        GameTitle {
            width: Math.min(parent.width, 640)
            logoHeight: Math.max(48, Math.min(160, (root.height - root.topInset - root.coverHeight) * 0.38))
            game: root.game
        }

        Row {
            spacing: Theme.spacingL

            PlayButton {
                id: play
                game: root.game
                KeyNavigation.down: list
                Keys.onUpPressed: event => {
                    event.accepted = Gamepad.sending;
                    if (event.accepted)
                        root.searchRequested();
                }
            }

            PlatformLogo {
                anchors.verticalCenter: parent.verticalCenter
                game: root.game
                visible: windows
            }

            DIcon {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.game?.favorite === true
                name: "star"
                filled: true
                size: Theme.iconSizeSmall
                color: Theme.primary
                Accessible.name: I18n.tr("Favorite")
            }

            StyledText {
                anchors.verticalCenter: parent.verticalCenter
                text: play.running ? I18n.tr("Playing") : root.game ? Games.summary(root.game) : ""
                color: play.running ? Theme.tertiary : Theme.surfaceText
            }
        }
    }

    ListView {
        id: list

        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Theme.spacingL + Gamepad.hintsHeight
        height: root.coverHeight + Theme.spacingL
        orientation: ListView.Horizontal
        spacing: Theme.spacingM
        focus: true
        keyNavigationEnabled: true
        KeyNavigation.up: play
        boundsBehavior: Flickable.StopAtBounds
        highlightRangeMode: ListView.StrictlyEnforceRange
        preferredHighlightBegin: Theme.spacingXL * 2
        preferredHighlightEnd: preferredHighlightBegin + root.coverHeight / 1.5
        highlightMoveDuration: Theme.animationsEnabled ? 300 : 0
        highlightMoveVelocity: -1
        cacheBuffer: 1200
        model: ScriptModel {
            values: root.games
            objectProp: "id"
        }

        Component.onCompleted: {
            currentIndex = Math.max(0, Math.min(root.startIndex, count - 1));
            positionViewAtIndex(currentIndex, ListView.SnapPosition);
            currentIndexChanged.connect(() => root.selected(currentIndex));
        }

        Keys.onPressed: event => {
            root.keyPressed();
            event.accepted = false;
        }

        Keys.onReturnPressed: {
            if (root.game)
                root.opened(root.game.id);
        }

        delegate: Item {
            id: slot

            required property var modelData
            required property int index
            readonly property bool current: ListView.isCurrentItem

            width: Math.round(root.coverHeight / 1.5)
            height: list.height
            Accessible.role: Accessible.Button
            Accessible.name: modelData.name

            Item {
                id: card

                anchors.bottom: parent.bottom
                anchors.bottomMargin: Theme.spacingS
                width: parent.width
                height: root.coverHeight
                transformOrigin: Item.Bottom
                scale: slot.current ? 1 : 0.86

                Behavior on scale {
                    enabled: Theme.animationsEnabled
                    NumberAnimation {
                        duration: Theme.mediumDuration
                        easing.type: Easing.OutCubic
                    }
                }

                ClippingRectangle {
                    id: cover
                    anchors.fill: parent
                    radius: Theme.cornerRadiusL
                    color: Theme.cardSurface

                    GameArt {
                        anchors.fill: parent
                        game: Games.find(slot.modelData.id) ?? slot.modelData
                        kind: "grid"
                        iconSize: Math.round(parent.width * 0.45)
                        opacity: game?.gone ? Theme.goneOpacity : 1
                    }

                    Rectangle {
                        anchors.fill: parent
                        color: Theme.hostSurface
                        opacity: slot.current ? 0 : hover.hovered && !Gamepad.pointerless ? 0.1 : 0.4

                        Behavior on opacity {
                            enabled: Theme.animationsEnabled
                            NumberAnimation {
                                duration: Theme.expressiveDurations.expressiveFastEffects
                            }
                        }
                    }
                }

                Rectangle {
                    anchors.fill: parent
                    anchors.margins: -Theme.currentRingRoom
                    radius: cover.radius + Theme.currentRingRoom
                    color: "transparent"
                    border.width: Theme.currentRingWidth
                    border.color: Theme.focusRingColor
                    visible: slot.current && list.activeFocus && Gamepad.pointerless
                }
            }

            HoverHandler {
                id: hover
                cursorShape: Qt.PointingHandCursor
            }

            TapHandler {
                acceptedButtons: Qt.RightButton
                onTapped: {
                    list.forceActiveFocus();
                    list.currentIndex = slot.index;
                    root.menuRequested(slot.modelData, slot);
                }
            }

            TapHandler {
                onTapped: {
                    list.forceActiveFocus();
                    if (slot.current)
                        root.opened(slot.modelData.id);
                    else
                        list.currentIndex = slot.index;
                }
            }
        }
    }
}
