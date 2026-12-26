pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import qs.Common
import qs.Services

Singleton {
    id: root

    property var pads: []
    // The package with udev rules that lets games open controllers.
    property string rulesPackage: ""
    readonly property bool connected: pads.length > 0
    // The window asks for presses only while it is in use. A running game has the pad to itself.
    property bool wanted: false
    readonly property bool listening: wanted && connected && SettingsData.gamepad
    property string layout: "xbox"
    // Whether the pad was used last, rather than the mouse.
    property bool inUse: false
    // The keyboard was used since the mouse last moved. Either way the focus ring shows, and the pointer and its hover
    // give way to it.
    property bool keysUsed: false
    readonly property bool pointerless: inUse || keysUsed
    // True while a key the gamepad sends is handled. Only those move between parts of the window; the keyboard's
    // arrows stay in the list they are in, and Tab moves between them.
    property bool sending: false
    // What the on-screen keyboard covers at the bottom of the window.
    property real keyboardHeight: 0
    // What the bar of button hints covers at the bottom of the window.
    property real hintsHeight: 0
    // Room pages leave at the bottom. The keyboard and the hints are never shown together.
    readonly property real bottomInset: keyboardHeight + hintsHeight
    // The keyboard has buttons of its own, so what the page does with them is not shown then.
    readonly property bool hinting: inUse && keyboardHeight === 0
    readonly property var labels: ({
            "xbox": {
                "accept": "A",
                "back": "B",
                "play": "X",
                "menu": "Y",
                "previous": "LB",
                "next": "RB",
                "previousGroup": "LT",
                "nextGroup": "RT",
                "settings": "Start",
                "more": "Back",
                "search": "RS"
            },
            "playstation": {
                "accept": "✕",
                "back": "○",
                "play": "□",
                "menu": "△",
                "previous": "L1",
                "next": "R1",
                "previousGroup": "L2",
                "nextGroup": "R2",
                "settings": "Options",
                "more": "Create",
                "search": "R3"
            },
            "nintendo": {
                "accept": "A",
                "back": "B",
                "play": "Y",
                "menu": "X",
                "previous": "L",
                "next": "R",
                "previousGroup": "ZL",
                "nextGroup": "ZR",
                "settings": "+",
                "more": "−",
                "search": "RS"
            }
        })[layout]

    property bool known: false
    property bool asking: false
    property string asked: ""
    readonly property string wish: JSON.stringify({
        "on": listening
    })

    signal pressed(string action, bool repeated)

    // Presses wait until the socket's handler has returned. Turning one into keys runs the event loop, and a reply
    // that comes in meanwhile would wait in the socket until something else is sent.
    property var queued: []

    function deliver() {
        const presses = queued;
        queued = [];
        for (const press of presses)
            pressed(press.action, press.repeat === true);
    }

    // One request at a time, so that the last wish is the one that stays.
    function sync() {
        if (asking || asked === wish || !Backend.connected)
            return;
        asking = true;
        asked = wish;
        Backend.call("gamepad.listen", JSON.parse(wish), () => {
            root.asking = false;
            root.sync();
        });
    }

    onWishChanged: Qt.callLater(sync)
    onListeningChanged: {
        if (!listening)
            inUse = false;
    }

    Connections {
        target: Backend
        function onConnectedChanged() {
            root.asked = "";
            root.known = false;
            Qt.callLater(root.sync);
        }
    }

    Component.onCompleted: {
        Backend.subscribe("gamepads", state => {
            const before = root.pads;
            root.pads = state.pads || [];
            root.rulesPackage = state.rules || "";
            if (root.connected)
                root.layout = root.pads[root.pads.length - 1].layout;
            if (root.known && SettingsData.gamepad && root.pads.length > before.length)
                ToastService.info(I18n.tr("Gamepad connected"));
            root.known = true;
        });
        Backend.subscribe("gamepad", press => {
            if (!root.listening)
                return;
            root.layout = press.layout;
            root.inUse = true;
            root.queued.push(press);
            Qt.callLater(root.deliver);
        });
    }
}
