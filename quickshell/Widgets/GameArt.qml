import QtQuick
import qs.Common
import qs.DCommon.Widgets

// The game's artwork of one kind, or its own icon while it has none.
Item {
    id: root

    property var game: null
    property string kind: "grid"
    property real iconSize: 96
    // The longest side it is shown at. An item that is being animated sets it, to keep one picture throughout.
    property real shownSize: Math.max(width, height)
    // Cached copies come in a few sizes, so a resized window does not make new ones all the time.
    readonly property int cacheSize: [128, 256, 384, 512, 768, 1024].find(size => size >= shownSize * Screen.devicePixelRatio) ?? 1440
    readonly property bool hasArt: art.status === Image.Ready
    readonly property bool pending: art.status === Image.Loading
    readonly property string wanted: shownSize > 0 ? game?.art?.[kind] ?? "" : ""
    // A picture that does not show in time is asked for once more, and the log says how it stood.
    property string retried: ""
    property bool reloading: false

    Timer {
        interval: 6000
        running: root.wanted !== "" && !root.hasArt && root.visible && root.retried !== root.wanted
        onTriggered: {
            console.warn(`artwork of ${root.game?.name} (${root.kind}) not shown after ${interval / 1000}s: status ${art.status}, fromCache ${art._fromCache}, ${art.imagePath}`);
            root.retried = root.wanted;
            root.reloading = true;
            Qt.callLater(() => root.reloading = false);
        }
    }

    // Each kind is always shown in one shape, so the cached copy can be cropped to it.
    CachingImage {
        id: art

        anchors.fill: parent
        imagePath: root.reloading ? "" : root.wanted
        maxCacheSize: root.cacheSize
        cacheVariant: root.kind
        cacheOpaque: root.kind !== "icon"
        animate: false
        visible: status === Image.Ready
        // Fades in over the card's colour instead of appearing at once.
        opacity: visible ? 1 : 0

        Behavior on opacity {
            enabled: Theme.animationsEnabled
            NumberAnimation {
                duration: Theme.shortDuration
                easing.type: Easing.OutCubic
            }
        }
    }

    // A cover or banner without a picture shows the name, on a colour that stays the same for the game.
    readonly property bool standsIn: kind !== "icon" && !hasArt && !pending && game !== null
    readonly property color tint: {
        const name = game?.name ?? "";
        let sum = 0;
        for (let i = 0; i < name.length; i++)
            sum = (sum * 31 + name.charCodeAt(i)) % 9973;
        return [Theme.primary, Theme.secondary, Theme.tertiary][sum % 3];
    }

    Rectangle {
        anchors.fill: parent
        visible: root.standsIn
        gradient: Gradient {
            GradientStop {
                position: 0
                color: Theme.blend(Theme.cardSurface, root.tint, 0.3)
            }
            GradientStop {
                position: 1
                color: Theme.blend(Theme.cardSurface, root.tint, 0.08)
            }
        }
    }

    Column {
        anchors.centerIn: parent
        width: parent.width - Theme.spacingM * 2
        spacing: Theme.spacingS

        Image {
            id: icon

            anchors.horizontalCenter: parent.horizontalCenter
            width: root.iconSize
            height: root.iconSize
            source: root.hasArt || root.pending ? "" : Paths.fileUrl(root.game?.art?.icon || root.game?.icon || "")
            sourceSize: Qt.size(256, 256)
            fillMode: Image.PreserveAspectFit
            asynchronous: true
            smooth: true
            mipmap: true
            visible: !root.hasArt && status === Image.Ready
        }

        StyledText {
            width: parent.width
            visible: root.standsIn && icon.status !== Image.Loading
            text: root.game?.name ?? ""
            horizontalAlignment: Text.AlignHCenter
            font.pixelSize: Math.round(Math.max(Theme.fontSizeMedium, Math.min(Theme.fontSizeXXLarge, root.width * 0.12)))
            font.weight: Theme.fontWeightMedium
            maximumLineCount: icon.visible ? 2 : 4
            elide: Text.ElideRight
            wrapMode: Text.Wrap
        }
    }

    DIcon {
        anchors.centerIn: parent
        visible: root.kind === "icon" && !root.hasArt && !root.pending && icon.status !== Image.Ready && icon.status !== Image.Loading
        name: "stadia_controller"
        size: Math.round(root.iconSize * 0.8)
        color: Theme.surfaceVariantText
    }
}
