import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services

// A download with its progress, and buttons to pause, go on and cancel.
SettingsRow {
    id: root

    required property string name
    readonly property var download: Downloads.find(name)
    readonly property string stage: download?.stage ?? ""

    function focusButton() {
        cancel.forceActiveFocus(Qt.TabFocusReason);
    }

    title: name
    subtitle: download ? Downloads.status(download) : ""
    subtitleColor: stage === "failed" ? Theme.error : supportingContentColor

    Row {
        anchors.verticalCenter: parent.verticalCenter
        spacing: Theme.spacingXS

        DActionButton {
            enabled: ["download", "paused", "failed"].includes(root.stage)
            buttonSize: Theme.iconButtonSize
            iconName: root.stage === "paused" ? "play_arrow" : root.stage === "failed" ? "refresh" : "pause"
            tooltipText: root.stage === "paused" ? I18n.tr("Resume") : root.stage === "failed" ? I18n.tr("Try again") : I18n.tr("Pause")
            Accessible.name: tooltipText
            onClicked: root.stage === "download" ? Downloads.pause(root.name) : Downloads.start(root.name)
        }

        DActionButton {
            id: cancel

            enabled: root.stage !== "cancel"
            buttonSize: Theme.iconButtonSize
            iconName: "close"
            tooltipText: I18n.tr("Cancel")
            Accessible.name: tooltipText
            onClicked: Downloads.cancel(root.name)
        }
    }

    body: DLinearProgress {
        width: parent.width
        indeterminate: ["unpack", "setup", "cancel"].includes(root.stage)
        color: ["paused", "failed"].includes(root.stage) ? Theme.outline : Theme.primary
        value: root.download?.total > 0 ? root.download.done / root.download.total : 0
    }
}
