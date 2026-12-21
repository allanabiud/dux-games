import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// Names a new collection for a game, or renames one.
OverlayDialog {
    id: root

    property var game: null
    property string renamed: ""
    property string failure: ""
    readonly property string name: nameField.text.trim()

    signal named(string from, string to)

    function create(target) {
        game = target;
        renamed = "";
        start("");
    }

    function rename(collection) {
        game = null;
        renamed = collection;
        start(collection);
    }

    function start(text) {
        failure = "";
        nameField.text = text;
        open();
        nameField.forceActiveFocus();
        nameField.selectAll();
    }

    function submit() {
        if (name === "")
            return;
        const from = renamed;
        const to = name;
        Backend.call(from ? "collections.rename" : "games.setCollections", from ? {
            "from": from,
            "to": to
        } : {
            "id": game.id,
            "names": [...(Games.find(game.id)?.collections ?? []), to]
        }, result => {
            root.failure = result.error || "";
            if (result.error)
                return;
            root.close();
            if (from)
                root.named(from, to);
        });
    }

    title: renamed ? I18n.tr("Rename collection") : I18n.tr("New collection")
    supportingText: renamed ? "" : I18n.tr("%1 is added to it.").arg(game?.name ?? "")
    maximumWidth: 420
    acceptEnabled: name !== ""
    onAccepted: submit()

    DTextField {
        id: nameField
        width: parent.width
        outlined: true
        labelText: I18n.tr("Name")
        maximumLength: 60
        onAccepted: root.submit()
    }

    StyledText {
        width: parent.width
        visible: root.failure !== ""
        text: root.failure
        color: Theme.error
        wrapMode: Text.Wrap
    }

    actions: [
        DButton {
            text: root.renamed ? I18n.tr("Rename") : I18n.tr("Create")
            enabled: root.name !== ""
            onClicked: root.submit()
        }
    ]
}
