import QtQuick
import QtQuick.Controls
import qs.Common
import qs.DCommon.Widgets
import qs.Services

Popup {
    id: root

    property bool takesFocus: true
    property bool showCancel: true
    property string cancelText: I18n.tr("Cancel", "dialog button to cancel")
    property var cancelAction: () => root.close()
    property alias title: dialog.title
    property alias supportingText: dialog.supportingText
    property alias maximumWidth: dialog.maximumWidth
    property alias acceptEnabled: dialog.acceptEnabled
    property alias closeEnabled: dialog.closeEnabled
    default property alias content: dialog.content
    property alias actions: dialog.actions

    // What a SidePanes can take without making the dialog scroll.
    readonly property real paneHeight: Math.max(260, Math.min(460, height - 190))
    readonly property bool fieldFocused: dialog.Window.activeFocusItem instanceof TextInput
    // The button the gamepad's Start presses: the last one shown that is neither a text button nor a dangerous one.
    readonly property var mainAction: {
        const shown = (dialog.actions ?? []).filter(button => button?.visible && button.enabled && typeof button.variant === "string" && button.variant !== "text" && !button.danger);
        return shown[shown.length - 1] ?? null;
    }

    signal accepted
    signal rejected

    parent: Overlay.overlay
    width: parent?.width ?? 0
    height: (parent?.height ?? 0) - Gamepad.bottomInset
    padding: 0
    modal: true
    dim: false
    focus: takesFocus
    closePolicy: Popup.NoAutoClose
    background: null

    actions: TextButton {
        visible: root.showCancel
        text: root.cancelText
        onClicked: root.cancelAction()
    }

    // Room between the buttons for the focus ring of one of them.
    Component.onCompleted: {
        const row = dialog.actions[0]?.parent;
        if (row)
            row.spacing = Theme.spacingM;
    }
    onHeightChanged: Qt.callLater(dialog.revealFocus)
    onAboutToShow: dialog.opened = true
    onAboutToHide: dialog.opened = false
    onRejected: close()

    exit: Transition {
        PauseAnimation {
            duration: Theme.animationsEnabled ? Theme.expressiveDurations.expressiveEffects : 0
        }
    }

    contentItem: DDialog {
        id: dialog
        embedded: false
        opened: false
        focus: root.takesFocus
        onAccepted: {
            if (root.fieldFocused)
                return;
            root.accepted();
        }
        onRejected: root.rejected()
    }
}
