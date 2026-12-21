import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// The newest build of a Proton project, with its download in the same place.
Column {
    id: root

    property var family: null
    property var build: null
    readonly property bool installed: build !== null && Runners.runners.some(runner => runner.name === build.name)
    readonly property bool loading: build !== null && Downloads.names.includes(build.name)

    visible: build !== null
    width: parent?.width ?? 0

    SettingsRow {
        visible: !root.loading
        iconName: "deployed_code"
        title: root.build?.name ?? ""
        subtitle: root.family.about + " · " + Downloads.size(root.build?.size ?? 0)
        keywords: "proton ge umu download install newest"

        DButton {
            anchors.verticalCenter: parent.verticalCenter
            visible: !root.installed
            variant: "tonal"
            iconName: "download"
            text: I18n.tr("Download")
            onClicked: {
                progress.takeFocus = activeFocus;
                Downloads.start(root.build.name);
            }
        }

        StyledText {
            anchors.verticalCenter: parent.verticalCenter
            visible: root.installed
            text: I18n.tr("Installed")
            color: Theme.primary
            font.weight: Theme.fontWeightMedium
        }
    }

    DownloadRow {
        id: progress

        property bool takeFocus: false

        visible: root.loading
        name: root.build?.name ?? ""
        keywords: "download progress pause cancel"
        onVisibleChanged: {
            if (visible && takeFocus)
                focusButton();
            takeFocus = false;
        }
    }
}
