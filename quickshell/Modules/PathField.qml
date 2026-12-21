import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services

// A path that can be typed, or picked in the desktop's file chooser.
DTextField {
    id: root

    property string label: ""
    property string placeholder: ""
    property string dialogTitle: ""
    property string startDir: ""
    property bool folder: false
    property bool choosing: false

    signal picked(string path)
    signal edited

    function choose() {
        choosing = true;
        Backend.call("dialog.open", {
            "title": dialogTitle,
            "dir": folder && text ? text : startDir,
            "folder": folder
        }, result => {
            root.choosing = false;
            if (result.error) {
                ToastService.show(result.error);
                return;
            }
            if (!result.path)
                return;
            root.text = result.path;
            root.picked(result.path);
        });
    }

    outlined: true
    labelText: label
    placeholderText: placeholder
    onTextEdited: edited()
    trailingContent: DActionButton {
        buttonSize: Theme.buttonHeightXS
        iconName: "folder_open"
        enabled: !root.choosing
        tooltipText: I18n.tr("Browse")
        onClicked: root.choose()
    }
}
