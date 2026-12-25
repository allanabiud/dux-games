import QtQuick
import QtQuick.Effects
import qs.Common

// Fills the window with a game's artwork, fading into the window color where text goes.
Item {
    id: root

    property var game: null
    property real shift: 0
    readonly property string hero: game?.art?.hero ?? ""
    readonly property string picture: hero || game?.art?.grid || game?.art?.icon || game?.icon || ""
    readonly property string wanted: Paths.fileUrl(picture).toString()
    property Item front: null
    // The first picture is just there; only a change of picture is animated.
    property bool settled: false

    onFrontChanged: {
        if (front)
            Qt.callLater(() => settled = true);
    }

    function load() {
        if (front && front.source.toString() === wanted)
            return;
        const next = front === first ? second : first;
        next.blurred = !hero;
        next.source = wanted;
        if (!picture)
            front = null;
        else if (next.status === Image.Ready)
            front = next;
    }

    clip: true
    onPictureChanged: {
        // Large pictures: hurrying through the carousel only decodes the one it stops at.
        if (settled)
            pause.restart();
        else
            load();
    }
    Component.onCompleted: load()

    Timer {
        id: pause
        interval: 140
        onTriggered: root.load()
    }

    component Layer: Image {
        id: layer

        property bool blurred: false
        readonly property bool shown: root.front === layer

        width: root.width
        height: root.height
        y: -root.shift * 0.3
        fillMode: Image.PreserveAspectCrop
        asynchronous: true
        // A tiny copy is most of the blur.
        sourceSize.height: blurred ? 48 : Math.min(1240, Math.round(root.height * Screen.devicePixelRatio))
        opacity: shown ? 1 : 0
        visible: opacity > 0
        scale: shown || !Theme.animationsEnabled ? 1 : 1.06
        layer.enabled: blurred && visible
        layer.effect: MultiEffect {
            blurEnabled: true
            blur: 1
            blurMax: 64
            autoPaddingEnabled: false
        }
        onStatusChanged: {
            if (shown || source.toString() !== root.wanted)
                return;
            if (status === Image.Ready)
                root.front = layer;
            else if (status === Image.Error)
                root.front = null;
        }

        Behavior on opacity {
            enabled: Theme.animationsEnabled && root.settled
            NumberAnimation {
                duration: Theme.motionMs(450)
                easing.type: Easing.OutCubic
                onRunningChanged: {
                    // It may be loading the next picture already.
                    if (!running && !layer.shown && layer.source.toString() !== root.wanted)
                        layer.source = "";
                }
            }
        }

        Behavior on scale {
            enabled: Theme.animationsEnabled && root.settled
            NumberAnimation {
                duration: Theme.motionMs(900)
                easing.type: Easing.OutCubic
            }
        }
    }

    Layer {
        id: first
    }

    Layer {
        id: second
    }

    Rectangle {
        anchors.fill: parent
        gradient: Gradient {
            GradientStop {
                position: 0
                color: Theme.withAlpha(Theme.hostSurface, Theme.isLightMode ? 0.92 : 0.6)
            }
            GradientStop {
                position: 0.13
                color: Theme.withAlpha(Theme.hostSurface, Theme.isLightMode ? 0.75 : 0.3)
            }
            GradientStop {
                position: 0.28
                color: Theme.withAlpha(Theme.hostSurface, 0.05)
            }
            GradientStop {
                position: 0.48
                color: Theme.withAlpha(Theme.hostSurface, Theme.isLightMode ? 0.45 : 0.15)
            }
            GradientStop {
                position: 0.8
                color: Theme.withAlpha(Theme.hostSurface, 0.85)
            }
            GradientStop {
                position: 1
                color: Theme.withAlpha(Theme.hostSurface, 0.97)
            }
        }
    }

    Rectangle {
        anchors.fill: parent
        gradient: Gradient {
            orientation: Gradient.Horizontal
            GradientStop {
                position: 0
                color: Theme.withAlpha(Theme.hostSurface, 0.6)
            }
            GradientStop {
                position: 0.6
                color: Theme.withAlpha(Theme.hostSurface, 0)
            }
        }
    }
}
