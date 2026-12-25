pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// The app's menu, which slides over any page: where to go and what to do with the window.
FocusScope {
    id: root

    required property var hostWindow
    property bool opened: false
    // What had the focus before, which gets it back when nothing was chosen.
    property Item returnFocus: null
    // Opened or moved by keys or a gamepad, which the row's ring marks.
    property bool keyed: false
    readonly property var entries: [
        {
            "key": "library",
            "icon": "stadia_controller",
            "label": I18n.tr("Library"),
            "here": hostWindow.onLibrary
        },
        {
            "key": "settings",
            "icon": "settings",
            "label": I18n.tr("Settings"),
            "here": hostWindow.settingsOpen
        },
        {
            "key": "fullscreen",
            "icon": hostWindow.fullscreen ? "fullscreen_exit" : "fullscreen",
            "label": hostWindow.fullscreen ? I18n.tr("Leave fullscreen") : I18n.tr("Fullscreen")
        },
        {
            "key": "quit",
            "icon": "close",
            "label": I18n.tr("Close Dux Games")
        }
    ]

    // Where to go stands at the top, what to do with the app at the bottom.
    readonly property int places: 1
    property int current: 0

    function open() {
        returnFocus = Window.activeFocusItem;
        current = Math.max(0, entries.findIndex(entry => entry.here === true));
        keyed = Gamepad.inUse || returnFocus?.visualFocus === true;
        opened = true;
        keys.forceActiveFocus(keyed ? Qt.TabFocusReason : Qt.OtherFocusReason);
    }

    function close() {
        if (!opened)
            return;
        opened = false;
        if (returnFocus?.visible)
            returnFocus.forceActiveFocus(keyed ? Qt.TabFocusReason : Qt.OtherFocusReason);
        else
            hostWindow.focusContent();
        returnFocus = null;
    }

    // The gamepad reaches nothing else while the menu is open.
    function handle(action) {
        keyed = true;
        switch (action) {
        case "up":
        case "down":
            current = Math.max(0, Math.min(entries.length - 1, current + (action === "down" ? 1 : -1)));
            return;
        case "accept":
            run(entries[current].key);
            return;
        case "menu":
            run("library");
            return;
        case "settings":
            run("settings");
            return;
        case "play":
            run("fullscreen");
            return;
        case "back":
        case "more":
            close();
            return;
        }
    }

    function toggle() {
        if (opened)
            close();
        else
            open();
    }

    function run(key) {
        const stays = key === "fullscreen" || entries.some(entry => entry.key === key && entry.here === true);
        if (!stays)
            returnFocus = null;
        close();
        switch (key) {
        case "library":
            if (!hostWindow.onLibrary)
                hostWindow.showLibrary();
            break;
        case "settings":
            if (!hostWindow.settingsOpen)
                hostWindow.openSettings(0);
            break;
        case "fullscreen":
            hostWindow.gaveWay = false;
            hostWindow.fullscreen = !hostWindow.fullscreen;
            break;
        case "quit":
            hostWindow.closed();
            break;
        }
    }

    anchors.fill: parent
    z: 50
    visible: opened || panel.x > -panel.width
    // Every key stays here: the page underneath gets none until the menu closes.
    Keys.onPressed: event => {
        if (event.key === Qt.Key_Escape)
            close();
        event.accepted = true;
    }

    Rectangle {
        anchors.fill: parent
        color: Theme.scrimColor
        opacity: root.opened ? 0.4 : 0

        Behavior on opacity {
            enabled: Theme.animationsEnabled
            NumberAnimation {
                duration: Theme.expressiveDurations.expressiveFastEffects
            }
        }

        MouseArea {
            anchors.fill: parent
            hoverEnabled: true
            acceptedButtons: Qt.AllButtons
            onClicked: root.close()
            onWheel: wheel => wheel.accepted = true
        }
    }

    Rectangle {
        id: panel

        x: root.opened ? 0 : -width
        width: Theme.sidebarWidth + Theme.spacingL * 2
        height: parent.height
        color: Theme.hostSurface

        Behavior on x {
            enabled: Theme.animationsEnabled
            NumberAnimation {
                duration: Theme.expressiveDurations.expressiveFastEffects
                easing.type: Easing.OutCubic
            }
        }

        // Clicks and scrolling on the panel stay on it.
        MouseArea {
            anchors.fill: parent
            hoverEnabled: true
            acceptedButtons: Qt.AllButtons
            onWheel: wheel => wheel.accepted = true
        }

        StyledText {
            id: heading

            anchors.top: parent.top
            anchors.left: parent.left
            anchors.topMargin: Theme.spacingL
            anchors.leftMargin: Theme.spacingL * 2
            text: I18n.tr("Dux Games")
            color: Theme.primary
            font.weight: Theme.fontWeightMedium
        }

        Item {
            id: keys

            focus: true
            Accessible.role: Accessible.MenuBar
            Keys.onUpPressed: root.handle("up")
            Keys.onDownPressed: root.handle("down")
            Keys.onReturnPressed: root.handle("accept")
            Keys.onEnterPressed: root.handle("accept")
            Keys.onTabPressed: root.handle("down")
            Keys.onBacktabPressed: root.handle("up")
        }

        Column {
            anchors.top: heading.bottom
            anchors.topMargin: Theme.spacingM
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.margins: Theme.spacingL
            spacing: Theme.spacingXXS

            Repeater {
                model: root.places

                MenuEntry {
                    count: root.places
                }
            }
        }

        Column {
            anchors.bottom: parent.bottom
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.margins: Theme.spacingL
            anchors.bottomMargin: Theme.spacingL + Gamepad.bottomInset
            spacing: Theme.spacingXXS

            Repeater {
                model: root.entries.length - root.places - 1

                MenuEntry {
                    first: root.places
                    count: root.entries.length - root.places - 1
                }
            }

            // Closing the app stands apart from the rest.
            Item {
                width: 1
                height: Theme.spacingS
            }

            MenuEntry {
                index: 0
                first: root.entries.length - 1
            }
        }
    }

    component MenuEntry: DNavListItem {
        id: item

        required property int index
        property int first: 0
        property int count: 1
        readonly property int at: first + index
        readonly property var entry: root.entries[at] ?? {}

        width: parent?.width ?? 0
        firstInGroup: index === 0
        lastInGroup: index === count - 1
        isSelected: entry.here === true
        focusPolicy: Qt.NoFocus
        iconName: entry.icon ?? ""
        title: entry.label ?? ""
        accent: entry.key === "quit" ? "red" : ""
        onClicked: root.run(entry.key)

        CornerFocusRing {
            visible: root.current === item.at && keys.activeFocus && root.keyed
        }
    }
}
