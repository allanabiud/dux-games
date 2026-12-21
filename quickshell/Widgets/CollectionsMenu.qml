import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services

// The collections one game is in, and those it could be in.
DMenu {
    id: root

    property var game: null

    signal newRequested(var game)
    // A row was used, for the menu this one belongs to.
    signal used

    Repeater {
        model: Games.collections

        MenuAction {
            required property string modelData

            text: modelData
            checked: Games.isIn(root.game, modelData)
            onClicked: {
                const game = root.game;
                root.used();
                root.close();
                Games.toggleCollection(game, modelData);
            }
        }
    }

    DMenuDivider {
        visible: Games.collections.length > 0
    }

    MenuAction {
        iconName: "add"
        text: I18n.tr("New collection")
        onClicked: {
            const game = root.game;
            root.used();
            root.close();
            root.newRequested(game);
        }
    }
}
