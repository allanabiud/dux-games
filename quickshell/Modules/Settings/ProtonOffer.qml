import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// A Proton build that can be downloaded, with its download in the same place, or the installed one.
Column {
    id: root

    property var build: null
    // The installed build, which shows with its update and removal instead.
    property var runner: null
    property string about: ""
    readonly property bool installed: build !== null && Runners.runners.some(runner => runner.name === build.name)
    readonly property bool loading: build !== null && Downloads.names.includes(build.name)

    signal updating
    signal removeAsked(var runner)

    visible: build !== null || runner !== null
    width: parent?.width ?? 0

    InstalledRunnerRow {
        visible: root.runner !== null
        runner: root.runner ?? {
            "id": "",
            "name": ""
        }
        marked: true
        onUpdating: root.updating()
        onRemoveAsked: runner => root.removeAsked(runner)
    }

    SettingsRow {
        visible: root.runner === null && root.build !== null && !root.loading
        iconName: root.build?.newest ? "new_releases" : "deployed_code"
        title: root.build?.name ?? ""
        subtitle: [root.build?.newest ? I18n.tr("Newest") : "", root.about, Downloads.size(root.build?.size ?? 0)].filter(part => part !== "").join(" · ")
        keywords: "proton ge cachyos download install newest older version"

        DButton {
            anchors.verticalCenter: parent.verticalCenter
            visible: !root.installed
            variant: root.build?.newest ? "tonal" : "text"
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

        visible: root.runner === null && root.loading
        name: root.build?.name ?? ""
        keywords: "download progress pause cancel"
        onVisibleChanged: {
            if (visible && takeFocus)
                focusButton();
            takeFocus = false;
        }
    }
}
