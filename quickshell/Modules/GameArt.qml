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

    // Each kind is always shown in one shape, so the cached copy can be cropped to it.
    CachingImage {
        id: art

        anchors.fill: parent
        imagePath: root.shownSize > 0 ? root.game?.art?.[root.kind] ?? "" : ""
        maxCacheSize: root.cacheSize
        cacheVariant: root.kind
        cacheOpaque: root.kind !== "icon"
        animate: false
        visible: status === Image.Ready
    }

    Image {
        id: icon

        anchors.centerIn: parent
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

    DIcon {
        anchors.centerIn: parent
        visible: !root.hasArt && !root.pending && icon.status !== Image.Ready && icon.status !== Image.Loading
        name: "stadia_controller"
        size: Math.round(root.iconSize * 0.8)
        color: Theme.surfaceVariantText
    }
}
