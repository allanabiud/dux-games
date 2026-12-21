import QtQuick
import qs.Common

// The game's logo, shadowed so it stays readable on any artwork.
Image {
    property var game: null

    source: visible ? Paths.fileUrl(game?.art?.logo ?? "") : ""
    // In steps, so resizing the window does not decode it again at every pixel.
    sourceSize: Qt.size(Math.ceil(width * Screen.devicePixelRatio / 128) * 128, Math.ceil(height * Screen.devicePixelRatio / 128) * 128)
    fillMode: Image.PreserveAspectFit
    horizontalAlignment: Image.AlignLeft
    verticalAlignment: Image.AlignBottom
    asynchronous: true
    mipmap: true
    layer.enabled: status === Image.Ready
    layer.effect: LogoShadow {}
}
