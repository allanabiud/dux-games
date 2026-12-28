import QtQuick
import QtQuick.Controls as Controls
import qs.Common
import qs.DCommon.Widgets
import qs.Modules.Library
import qs.Services
import qs.Widgets
import "../../DCommon/Common/FocusNavigation.js" as FocusNavigation

// Moves through the window with a gamepad. Lists, menus and buttons get the keys they already know; forms and
// settings, which the keyboard crosses with Tab, are crossed by where things are on screen.
Item {
    id: root

    required property var hostWindow
    required property Item surface
    required property LibraryPage library
    required property Loader settings
    required property var dialogs
    readonly property Item focusItem: Window.activeFocusItem
    readonly property Item sender: senderLoader.item
    readonly property bool ready: sender !== null
    // The kind of place the focus is in, for the button hints.
    readonly property string where: {
        focusItem;
        return place().name;
    }
    // Menus and dialogs take the focus a moment after the press that opens them, so settling waits for it.
    property bool settling: false

    onFocusItemChanged: {
        if (settling)
            Qt.callLater(settle);
    }

    function find(item, matches) {
        for (let at = item; at; at = at.parent) {
            if (matches(at))
                return at;
        }
        return null;
    }

    // Left on something no longer shown, such as a button of a closed dialog, which would take the presses.
    readonly property bool lost: focusItem !== null && !focusItem.visible

    // Puts the focus back where it can be seen: on the open dialog, or on the page.
    function refocus() {
        const dialog = dialogs.find(dialog => dialog.visible);
        if (dialog)
            step(dialog.contentItem, "down");
        else
            hostWindow.focusContent();
    }

    function within(item, ancestor) {
        return ancestor !== null && find(item, at => at === ancestor) !== null;
    }

    // What the focus is in, and the item to stay inside of when it is crossed by position.
    function place() {
        const dialog = dialogs.find(dialog => dialog.visible);
        if (dialog)
            return within(focusItem, dialog.contentItem) || focusItem === null ? {
                "name": "form",
                "scope": dialog.contentItem
            } : {
                "name": "menu"
            };
        if (hostWindow.settingsOpen && (focusItem === null || within(focusItem, surface)))
            return {
                "name": "settings",
                "scope": settings.item?.page ?? null
            };
        if (within(focusItem, library.toolbar))
            return {
                "name": "toolbar",
                "scope": library.toolbar
            };
        return {
            "name": focusItem === null || within(focusItem, surface) ? "page" : "menu"
        };
    }

    // What scrolls holds the item, short of the scope.
    function scroller(item, scope) {
        for (let parent = item.parent; parent && parent !== scope; parent = parent.parent) {
            if (parent instanceof Flickable)
                return parent;
        }
        return null;
    }

    // What lies below a scrolling area, such as a dialog's buttons, comes after all of it, also the part scrolled
    // out of sight below them.
    function stops(scope) {
        const all = FocusNavigation.tabStops(scope).filter(item => item.width > 0 && item.height > 0).map(item => {
            const at = item.mapToItem(scope, item.width / 2, item.height / 2);
            return {
                "item": item,
                "x": at.x,
                "y": at.y,
                "row": Math.round(at.y / 16),
                "scroller": scroller(item, scope)
            };
        });
        const bottoms = all.filter(stop => stop.scroller).map(stop => stop.scroller.mapToItem(scope, 0, stop.scroller.height).y);
        const below = bottoms.length > 0 ? Math.min(...bottoms) : Infinity;
        for (const stop of all) {
            if (!stop.scroller && stop.y > below)
                stop.row += 1e6;
        }
        return all.sort((a, b) => a.row - b.row || a.x - b.x);
    }

    // Next to each other, though their middles are at different heights.
    function beside(a, b) {
        return Math.abs(a.y - b.y) < (a.item.height + b.item.height) / 2 && Math.abs(a.x - b.x) >= (a.item.width + b.item.width) / 2;
    }

    function step(scope, action) {
        const all = stops(scope);
        const here = all.find(stop => within(focusItem, stop.item));
        let next = null;
        if (!here)
            next = all[0];
        else if (action === "left" || action === "right") {
            const row = all.filter(stop => stop.row === here.row);
            next = row[row.indexOf(here) + (action === "left" ? -1 : 1)] ?? all.filter(stop => beside(stop, here) && (action === "left") === (stop.x < here.x)).sort((a, b) => Math.abs(a.y - here.y) - Math.abs(b.y - here.y) || Math.abs(a.x - here.x) - Math.abs(b.x - here.x))[0];
        } else {
            const down = action === "down";
            const beyond = all.filter(stop => !beside(stop, here) && (down ? stop.row > here.row : stop.row < here.row));
            const row = (down ? beyond[0] : beyond[beyond.length - 1])?.row;
            next = beyond.filter(stop => stop.row === row).sort((a, b) => Math.abs(a.x - here.x) - Math.abs(b.x - here.x))[0];
        }
        if (!next)
            return false;
        FocusNavigation.focusItem(next.item, action === "up" || action === "left");
        if (typeof scope.revealRow === "function")
            scope.revealRow(find(next.item, item => item.isSettingsRow === true) ?? next.item);
        return true;
    }

    // A dropdown opens in a window of its own, so its value is changed in place.
    function turn(dropdown, delta) {
        const keys = dropdown.optionKeys;
        if (keys.length > 0)
            dropdown.commitOption(keys[(keys.indexOf(dropdown.currentValue) + delta + keys.length) % keys.length]);
    }

    // Whether something to focus sits right beside the focus on that side, which left and right then go to. What is
    // further, such as the list of settings pages, is not.
    function besideFocus(scope, action) {
        const all = stops(scope);
        const here = all.find(stop => within(focusItem, stop.item));
        const close = stop => Math.abs(stop.x - here.x) - (stop.item.width + here.item.width) / 2 <= Theme.spacingXL;
        return !!here && all.some(stop => stop !== here && beside(stop, here) && close(stop) && (action === "left") === (stop.x < here.x));
    }

    function dropdownAt(item) {
        return find(item, at => at.optionKeys !== undefined && typeof at.commitOption === "function");
    }

    function move(action) {
        const at = place();
        const key = {
            "up": Qt.Key_Up,
            "down": Qt.Key_Down,
            "left": Qt.Key_Left,
            "right": Qt.Key_Right
        }[action];
        const sideways = action === "left" || action === "right";
        if (at.name === "page" || at.name === "menu") {
            if (at.name === "page" && (focusItem === null || focusItem === surface))
                hostWindow.focusContent();
            else
                sender.press(key);
            return;
        }
        if (at.name === "toolbar" && action === "down") {
            library.focusGrid();
            return;
        }
        if (!at.scope)
            return;
        // The focus sits on the picture inside the grid.
        const pictures = find(focusItem, item => item instanceof GridView);
        if (pictures && pictures.count > 0) {
            const before = pictures.currentIndex;
            sender.press(key);
            if (pictures.currentIndex !== before || sideways)
                return;
        }
        if (sideways) {
            // A dropdown changes in place, unless that would keep the gamepad from what is beside it. A then changes it.
            const dropdown = dropdownAt(focusItem);
            if (dropdown && !besideFocus(at.scope, action)) {
                turn(dropdown, action === "left" ? -1 : 1);
                return;
            }
            if (find(focusItem, item => typeof item.stepBy === "function" || item instanceof DTabBar || typeof item.focusSegment === "function")) {
                sender.press(key);
                return;
            }
        }
        // A dialog of several areas keeps the moves inside one, given a way to step within an area.
        const dialog = at.name === "form" ? dialogs.find(dialog => dialog.visible) : null;
        if (typeof dialog?.padMove === "function" && dialog.padMove(action, area => step(area, action)))
            return;
        step(at.scope, action);
    }

    function accept() {
        const at = place();
        if (focusItem instanceof TextInput) {
            if (focusItem.readOnly)
                move("down");
            else
                keyboard.get().show(focusItem);
            return;
        }
        const dropdown = dropdownAt(focusItem);
        if (dropdown && at.name !== "menu") {
            turn(dropdown, 1);
            return;
        }
        // A second press while a game is still starting would stop it.
        if (focusItem instanceof PlayButton && Date.now() - Games.launchedAt < 4000)
            return;
        sender.press(Qt.Key_Return);
        settling = true;
        Qt.callLater(settle);
    }

    // Shows where you are in what just opened. A dialog that asks starts on its first button, which is Cancel, so
    // that pressing twice confirms nothing.
    function settle() {
        if (!settling)
            return;
        const at = place();
        if (at.name === "menu")
            sender.press(Qt.Key_Home);
        else if (at.name === "form" && !stops(at.scope).some(stop => within(focusItem, stop.item)))
            step(at.scope, "down");
    }

    // The button that opened a menu closes it again.
    property string menuButton: ""

    function handle(action, repeated) {
        settling = false;
        if (hostWindow.asleep) {
            hostWindow.wake();
            return;
        }
        if (keyboard.item?.opened) {
            if (action === "search")
                keyboard.item.close();
            else
                keyboard.item.handle(action);
            return;
        }
        if (hostWindow.menuOpen) {
            hostWindow.menuPressed(action);
            return;
        }
        if (repeated && action === "play")
            return;
        if (lost && ["up", "down", "left", "right", "accept"].includes(action)) {
            refocus();
            return;
        }
        switch (action) {
        case "up":
        case "down":
        case "left":
        case "right":
            move(action);
            return;
        }
        if (action === "accept") {
            menuButton = "";
            accept();
            return;
        }
        if (action === "back") {
            sender.press(Qt.Key_Escape);
            return;
        }
        if (action === "play" && ToastService.actionLabel !== "") {
            ToastService.runAction();
            return;
        }
        const name = place().name;
        if (name === "form") {
            const dialog = dialogs.find(dialog => dialog.visible);
            if (typeof dialog.padAction === "function" && dialog.padAction(action))
                return;
            if (typeof dialog.turnPage === "function" && (action === "next" || action === "previous"))
                dialog.turnPage(action === "next" ? 1 : -1);
            else if (action === "settings" && dialog.mainAction)
                dialog.mainAction.clicked();
            return;
        }
        if (name === "menu") {
            if (action === menuButton)
                sender.press(Qt.Key_Escape);
            return;
        }
        menuButton = action;
        switch (action) {
        case "settings":
            if (hostWindow.settingsOpen) {
                hostWindow.goBack();
                return;
            }
            hostWindow.openSettings(0);
            Qt.callLater(enterSettings);
            return;
        case "previous":
        case "next":
            if (hostWindow.settingsOpen) {
                settings.item.turnPage(action === "next" ? 1 : -1);
                Qt.callLater(enterSettings);
            } else if (hostWindow.onLibrary && library.turnGroup(action === "next" ? 1 : -1)) {
                Qt.callLater(library.focusGrid);
            }
            return;
        case "previousGroup":
        case "nextGroup":
            if (!hostWindow.onLibrary)
                return;
            library.turnView(action === "nextGroup" ? 1 : -1);
            Qt.callLater(library.focusGrid);
            return;
        case "search":
            search();
            return;
        case "more":
            hostWindow.toggleMenu();
            return;
        case "menu":
            if (hostWindow.onLibrary && within(focusItem, library.tabs)) {
                if (library.tabs.openOptions()) {
                    settling = true;
                    Qt.callLater(settle);
                }
                return;
            }
            if (!hostWindow.onLibrary || library.shown.length === 0)
                return;
            library.focusGrid();
            library.openMenu();
            settling = true;
            Qt.callLater(settle);
            return;
        case "play":
            const game = hostWindow.game ?? (hostWindow.onLibrary ? library.shown[library.selected] : null);
            // A press soon after starting a game neither starts nor stops it again.
            if (!game || Date.now() - Games.launchedAt < 4000)
                return;
            if (!Games.isRunning(game.id))
                Games.launch(game);
            else if (!Games.isStopping(game.id))
                Games.stop(game, Games.canForce(game.id));
            return;
        }
    }

    // From the page of a game it goes back to the library first.
    function search() {
        if (hostWindow.settingsOpen) {
            settings.item.focusSearch();
        } else {
            if (!hostWindow.onLibrary)
                hostWindow.goBack();
            library.toolbar.focusSearch();
        }
        Qt.callLater(() => {
            if (focusItem instanceof TextInput)
                keyboard.get().show(focusItem);
        });
    }

    function enterSettings() {
        const page = settings.item?.page;
        const all = page ? stops(page) : [];
        // The last of the first row: a changed setting has a reset button before its control.
        const first = all.filter(stop => stop.row === all[0].row).pop();
        if (first)
            FocusNavigation.focusItem(first.item, false);
        if (page)
            page.contentY = 0;
    }

    Connections {
        target: Gamepad
        enabled: root.ready
        function onPressed(action, repeated) {
            root.handle(action, repeated);
        }
    }

    Loader {
        id: senderLoader
        active: Gamepad.connected && SettingsData.gamepad
        source: "KeySender.qml"
    }

    onReadyChanged: {
        if (!ready)
            keyboard.item?.close();
    }

    OnDemand {
        id: keyboard

        sourceComponent: PadKeyboard {
            sender: root.sender
        }
    }

    Component.onDestruction: Gamepad.wanted = false

    Binding {
        target: Gamepad
        property: "wanted"
        value: root.Window.active
    }

    // On the surface, which holds every page: over them it would take the hover from all of them.
    HoverHandler {
        property point last

        parent: root.surface

        onPointChanged: {
            const at = point.scenePosition;
            if (Math.abs(at.x - last.x) + Math.abs(at.y - last.y) > 6) {
                last = Qt.point(at.x, at.y);
                Gamepad.inUse = false;
                Gamepad.keysUsed = false;
            }
        }
    }

    // Hides the pointer while the keyboard or the gamepad is in use; moving the mouse brings it back. It lies over the
    // layer of dialogs and menus, which is above the window's content.
    MouseArea {
        property point last
        property bool placed: false

        parent: root.surface?.Controls.Overlay.overlay ?? null
        anchors.fill: parent
        z: 1000
        visible: Gamepad.pointerless
        hoverEnabled: true
        acceptedButtons: Qt.NoButton
        cursorShape: Qt.BlankCursor
        onVisibleChanged: placed = false
        onWheel: wheel => {
            wheel.accepted = false;
            Gamepad.inUse = false;
            Gamepad.keysUsed = false;
        }
        onPositionChanged: mouse => {
            if (!placed) {
                last = Qt.point(mouse.x, mouse.y);
                placed = true;
                return;
            }
            if (Math.abs(mouse.x - last.x) + Math.abs(mouse.y - last.y) > 6) {
                Gamepad.inUse = false;
                Gamepad.keysUsed = false;
            }
        }
    }
}
