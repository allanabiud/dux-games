import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Modules.Library
import qs.Widgets

// What is otherwise only a key or a small button away, for a gamepad.
DMenu {
    id: root

    required property var hostWindow
    required property LibraryPage library

    function show() {
        openAt((parent.width - width) / 2, (parent.height - implicitHeight) / 2);
    }

    component Action: MenuAction {
        property var run: null

        onClicked: {
            root.close();
            run();
        }
    }

    Action {
        visible: root.library.hiddenCount > 0
        iconName: root.library.showingHidden ? "visibility" : "visibility_off"
        text: root.library.showingHidden ? I18n.tr("Show the library") : I18n.tr("Show hidden games")
        run: () => {
            root.library.showHidden = !root.library.showingHidden;
            root.hostWindow.showLibrary();
        }
    }

    Action {
        iconName: root.hostWindow.fullscreen ? "fullscreen_exit" : "fullscreen"
        text: root.hostWindow.fullscreen ? I18n.tr("Leave fullscreen") : I18n.tr("Fullscreen")
        run: () => {
            root.hostWindow.gaveWay = false;
            root.hostWindow.fullscreen = !root.hostWindow.fullscreen;
        }
    }

    DMenuDivider {}

    Action {
        iconName: "close"
        text: I18n.tr("Close Dux Games")
        run: () => root.hostWindow.closed()
    }
}
