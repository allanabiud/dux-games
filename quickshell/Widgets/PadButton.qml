import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services

// A button of the gamepad as the controller in use draws it. The pictures are Kenney's Input Prompts.
DSVGIcon {
    id: root

    // What the button does, such as "accept" or "previous".
    property string button: ""
    property color tint: Theme.surfaceText

    visible: button !== ""
    size: Theme.iconSize
    asynchronous: false
    source: button === "" ? "" : Qt.resolvedUrl(`../Assets/pad/${Gamepad.layout}/${button}.svg`)
    colorOverride: tint
    Accessible.name: Gamepad.labels[button] ?? ""
}
