pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// Types into a text field with the gamepad. The field keeps the focus, so it shows what is typed.
Popup {
    id: root

    // Presses the keys, see KeySender.
    required property var sender
    property Item field: null
    property bool symbols: false
    // For one letter, or until it is turned off.
    property bool shift: false
    property bool capsLock: false
    property int row: 1
    property int column: 0

    readonly property var letters: ["1234567890", "qwertyuiop", "asdfghjkl-", "zxcvbnm,./"]
    readonly property var signs: ["1234567890", "!@#$%^&*()", "-_=+[]{}\\|", "~`;:'\"<>?/"]
    // Each spans a number of columns, out of ten.
    readonly property var commands: [
        {
            "name": "shift",
            "icon": capsLock ? "shift_lock" : "shift",
            "label": I18n.tr("Capitals"),
            "button": "previousGroup",
            "span": 1.5,
            "on": shift || capsLock
        },
        {
            "name": "symbols",
            "text": symbols ? "abc" : "#+=",
            "label": symbols ? I18n.tr("Letters") : I18n.tr("Symbols"),
            "button": "nextGroup",
            "span": 1.5
        },
        {
            "name": "space",
            "icon": "space_bar",
            "label": I18n.tr("Space"),
            "button": "menu",
            "span": 2
        },
        {
            "name": "left",
            "icon": "chevron_left",
            "label": I18n.tr("Cursor left"),
            "button": "previous",
            "span": 1
        },
        {
            "name": "right",
            "icon": "chevron_right",
            "label": I18n.tr("Cursor right"),
            "button": "next",
            "span": 1
        },
        {
            "name": "delete",
            "icon": "backspace",
            "label": I18n.tr("Delete"),
            "button": "play",
            "span": 1.5
        },
        {
            "name": "done",
            "icon": "check",
            "label": I18n.tr("Done"),
            "button": "settings",
            "span": 1.5,
            "main": true
        }
    ]
    readonly property var rows: [...(symbols ? signs : letters).map(line => line.split("").map(sign => ({
                        "sign": shift || capsLock ? sign.toUpperCase() : sign,
                        "span": 1
                    }))), commands]

    function show(target) {
        field = target;
        symbols = shift = capsLock = false;
        row = 1;
        column = 0;
        open();
    }

    function middle(line, index) {
        return line.slice(0, index).reduce((sum, key) => sum + key.span, 0) + line[index].span / 2;
    }

    function move(across, down) {
        if (across !== 0) {
            const count = rows[row].length;
            column = (column + across + count) % count;
            return;
        }
        const from = middle(rows[row], column);
        const next = (row + down + rows.length) % rows.length;
        const line = rows[next];
        const distances = line.map((key, index) => Math.abs(middle(line, index) - from));
        column = distances.indexOf(Math.min(...distances));
        row = next;
    }

    function press(key) {
        if (key.sign) {
            sender.type(key.sign);
            shift = false;
            return;
        }
        run(key.name);
    }

    function run(command) {
        switch (command) {
        case "shift":
            const wasShift = shift;
            shift = !shift && !capsLock;
            capsLock = wasShift;
            return;
        case "symbols":
            symbols = !symbols;
            return;
        case "space":
            sender.type(" ");
            return;
        case "left":
            sender.press(Qt.Key_Left);
            return;
        case "right":
            sender.press(Qt.Key_Right);
            return;
        case "delete":
            sender.press(Qt.Key_Backspace);
            return;
        case "done":
            {
                // A field can leave in another way than with Return, the search to its results.
                const key = field?.padDoneKey ?? Qt.Key_Return;
                close();
                sender.press(key);
            }
            return;
        }
    }

    function handle(action) {
        switch (action) {
        case "left":
            move(-1, 0);
            return;
        case "right":
            move(1, 0);
            return;
        case "up":
            move(0, -1);
            return;
        case "down":
            move(0, 1);
            return;
        case "accept":
            press(rows[row][column]);
            return;
        case "back":
            close();
            return;
        }
        const command = commands.find(key => key.button === action);
        if (command)
            run(command.name);
    }

    parent: Overlay.overlay
    y: (parent?.height ?? 0) - height
    z: 1
    width: parent?.width ?? 0
    padding: Theme.spacingM
    focus: false
    closePolicy: Popup.NoAutoClose

    onAboutToShow: Gamepad.keyboardHeight = Qt.binding(() => root.height)
    onAboutToHide: Gamepad.keyboardHeight = 0

    Connections {
        target: root.field
        enabled: root.opened

        function onActiveFocusChanged() {
            if (!root.field.activeFocus)
                root.close();
        }
    }

    enter: Transition {
        NumberAnimation {
            target: slide
            property: "y"
            from: root.height
            to: 0
            duration: Theme.animationsEnabled ? Theme.expressiveDurations.expressiveFastSpatial : 0
            easing.type: Easing.BezierSpline
            easing.bezierCurve: Theme.expressiveCurves.expressiveEffects
        }
    }

    exit: Transition {
        NumberAnimation {
            target: slide
            property: "y"
            to: root.height
            duration: Theme.animationsEnabled ? Theme.expressiveDurations.expressiveEffects : 0
        }
    }

    background: Rectangle {
        color: Theme.surfaceContainer
        topLeftRadius: Theme.cornerRadiusXL
        topRightRadius: Theme.cornerRadiusXL
        transform: slide

        Translate {
            id: slide
        }

        MouseArea {
            anchors.fill: parent
        }
    }

    contentItem: Item {
        id: board

        readonly property real gap: Theme.spacingXS
        readonly property real unit: (keys.width + gap) / 10

        implicitHeight: keys.height
        transform: slide
        LayoutMirroring.enabled: false
        LayoutMirroring.childrenInherit: true

        Column {
            id: keys

            anchors.horizontalCenter: parent.horizontalCenter
            width: Math.min(parent.width, 860)
            spacing: board.gap

            Repeater {
                model: root.rows.length

                Row {
                    id: line

                    required property int index
                    readonly property var entries: root.rows[index]

                    spacing: board.gap

                    Repeater {
                        model: line.entries.length

                        StyledButton {
                            id: key

                            required property int index
                            readonly property var entry: line.entries[index] ?? {}
                            readonly property bool current: root.row === line.index && root.column === index
                            readonly property color contentColor: entry.main ? Theme.onPrimary : entry.on ? Theme.onSecondaryContainer : Theme.surfaceText

                            width: board.unit * (entry.span ?? 1) - board.gap
                            height: Math.max(Theme.buttonHeightXXS, Math.min(Theme.buttonHeightS + Theme.spacingXS, (root.parent?.height ?? 0) * 0.07))
                            radius: Theme.cornerRadiusM
                            focusPolicy: Qt.NoFocus
                            color: entry.main ? Theme.primary : entry.on ? Theme.secondaryContainer : entry.name ? Theme.surfaceContainerHighest : Theme.surfaceContainerHigh
                            Accessible.name: entry.label ?? entry.sign ?? ""
                            onClicked: {
                                root.row = line.index;
                                root.column = index;
                                root.press(entry);
                            }

                            FocusRing {
                                visible: key.current
                            }

                            StateLayer {
                                control: key
                                stateColor: key.contentColor
                            }

                            Row {
                                anchors.centerIn: parent
                                spacing: Theme.spacingS

                                DIcon {
                                    anchors.verticalCenter: parent.verticalCenter
                                    visible: !!key.entry.icon
                                    name: key.entry.icon ?? ""
                                    size: Theme.iconSizeMedium
                                    color: key.contentColor
                                }

                                StyledText {
                                    anchors.verticalCenter: parent.verticalCenter
                                    visible: text !== ""
                                    text: key.entry.sign ?? key.entry.text ?? ""
                                    color: key.contentColor
                                    font.pixelSize: Theme.fontSizeLarge
                                    wrapMode: Text.NoWrap
                                }

                                PadButton {
                                    anchors.verticalCenter: parent.verticalCenter
                                    visible: !!key.entry.button && key.width > 76
                                    text: Gamepad.labels[key.entry.button] ?? ""
                                    textColor: key.contentColor
                                    color: Theme.withAlpha(key.contentColor, 0.14)
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
