import QtQuick
import Quickshell
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// Runs an installer, a Windows one in a prefix of its own, and asks which of the new files starts the game.
OverlayDialog {
    id: root

    readonly property var install: Installer.current
    readonly property bool asking: install === null
    readonly property bool running: !asking && !Installer.done
    readonly property var choices: Installer.done ? install.choices ?? [] : []
    property int chosen: 0

    // What the backend knows about the chosen file.
    property var info: null
    // The other fields wait until it is known what the file is.
    readonly property bool known: info !== null
    property bool needsExecutable: false
    property bool starting: false
    readonly property string windowsPath: "Z:" + (install?.dir ?? "").replace(/\//g, "\\")
    // GOG's Linux games are unpacked right here, and Inno Setup is told the folder.
    readonly property bool asksForFolder: running && !["gog", "inno"].includes(install.kind) && !(install.kind === "nsis" && !/\s/.test(install.dir))
    property string failure: ""
    property int request: 0
    // Both follow the installer until the user changes them.
    property bool ownName: false
    property bool ownFolder: false
    readonly property string folder: folderField.text.trim()
    readonly property bool complete: pathField.text.trim() !== "" && nameField.text.trim() !== "" && folder !== ""

    signal addRequested(var choice)
    signal discardRequested

    function show() {
        Runners.refresh();
        if (opened)
            return;
        chosen = 0;
        if (asking)
            reset();
        open();
        if (asking)
            pathField.forceActiveFocus();
    }

    // Starts over with this installer, unless one is already being set up.
    function showFor(path) {
        show();
        if (asking && pathField.text.trim() === "")
            pathField.text = path;
    }

    function reset() {
        info = null;
        needsExecutable = false;
        failure = "";
        ownName = false;
        ownFolder = false;
        pathField.text = "";
        nameField.text = "";
        folderField.text = "";
        runnerRow.runner = "";
    }

    function inspect() {
        const id = ++request;
        const path = pathField.text.trim();
        info = null;
        needsExecutable = false;
        failure = "";
        if (!path.startsWith("/"))
            return;
        Backend.call("install.inspect", {
            "path": path
        }, result => {
            if (id !== root.request)
                return;
            root.failure = result.error || "";
            if (result.error)
                return;
            root.info = result;
            if (!root.ownName)
                nameField.text = result.name;
            nameField.forceActiveFocus();
        });
    }

    function change() {
        request++;
        info = null;
        needsExecutable = false;
        failure = "";
        pathField.forceActiveFocus();
    }

    function suggestFolder() {
        const name = nameField.text.replace(/[\/\\:*?"<>|]+/g, " ").replace(/\s+/g, " ").replace(/[. ]+$/, "").trim();
        if (!ownFolder)
            folderField.text = name ? (SettingsData.installDir || SettingsData.usualInstallDir) + "/" + name : "";
    }

    function openLicense() {
        Games.call("install.license", {
            "path": pathField.text.trim()
        }, result => Qt.openUrlExternally(Paths.fileUrl(result.path)));
    }

    function describeRun() {
        switch (install?.stopping ? "stopping" : install?.stage) {
        case "stopping":
            return I18n.tr("Stopping…");
        case "prefix":
            return I18n.tr("Setting up the prefix…");
        case "unpack":
            return I18n.tr("Unpacking…");
        default:
            return Games.isWindows(install) ? I18n.tr("Go through the installer in its own window. It can take a moment to open.") : I18n.tr("Go through the installer in the terminal that opens.");
        }
    }

    function start() {
        if (!complete || starting)
            return;
        starting = true;
        failure = "";
        Backend.call("install.start", {
            "path": pathField.text.trim(),
            "name": nameField.text.trim(),
            "dir": folder,
            "runner": runnerRow.runner,
            "makeExecutable": needsExecutable
        }, result => {
            root.starting = false;
            root.needsExecutable = result.needsExecutable === true;
            root.failure = result.error || "";
        });
    }

    function next() {
        addRequested(choices[chosen] ?? null);
    }

    onInstallChanged: {
        if (opened && install === null)
            close();
    }

    title: asking ? I18n.tr("Install a game") : running ? I18n.tr("Installing %1").arg(install.name) : install.error ? I18n.tr("Could not install %1").arg(install.name) : choices.length > 0 ? I18n.tr("Installed %1").arg(install.name) : I18n.tr("No new game found")
    maximumWidth: 640
    cancelText: asking ? I18n.tr("Cancel") : running ? I18n.tr("Hide") : I18n.tr("Later")
    acceptEnabled: asking ? known && complete && !starting : Installer.done
    onAccepted: asking ? start() : next()

    StyledText {
        width: parent.width
        visible: text !== ""
        text: root.failure || root.install?.error || ""
        color: Theme.error
        wrapMode: Text.Wrap
    }

    Column {
        width: parent.width
        spacing: Theme.spacingM
        visible: root.asking

        Column {
            width: parent.width
            spacing: Theme.spacingS
            visible: !root.known

            DIcon {
                anchors.horizontalCenter: parent.horizontalCenter
                name: "install_desktop"
                size: Theme.iconSizeLarge * 1.5
                color: Theme.primary
            }

            StyledText {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                text: I18n.tr("Choose an installer")
                font.pixelSize: Theme.fontSizeLarge
                font.weight: Theme.fontWeightMedium
            }

            StyledText {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                text: I18n.tr("A Windows setup, or a Linux installer such as GOG's.")
                color: Theme.surfaceVariantText
                wrapMode: Text.Wrap
            }
        }

        SettingsGroup {
            visible: root.known

            SettingsRow {
                title: pathField.text.split("/").pop()
                subtitle: (Games.isWindows(root.info) ? I18n.tr("Windows installer") : I18n.tr("Linux installer")) + (root.info?.kind === "gog" ? " · GOG" : "")
                leading: PlatformLogo {
                    anchors.verticalCenter: parent?.verticalCenter
                    game: root.info
                    size: Theme.iconSize
                    color: Theme.primary
                }

                DButton {
                    anchors.verticalCenter: parent.verticalCenter
                    variant: "text"
                    text: I18n.tr("Change")
                    onClicked: root.change()
                }
            }
        }

        PathField {
            id: pathField
            width: parent.width
            visible: !root.known
            label: I18n.tr("Windows or Linux installer")
            dialogTitle: I18n.tr("Choose the installer")
            startDir: text ? text.slice(0, text.lastIndexOf("/")) : ""
            onTextChanged: inspecting.restart()
            onAccepted: root.inspect()

            Timer {
                id: inspecting
                interval: 200
                onTriggered: root.inspect()
            }
        }

        DTextField {
            id: nameField
            width: parent.width
            visible: root.known
            outlined: true
            labelText: I18n.tr("Name")
            onTextEdited: root.ownName = text !== ""
            onTextChanged: root.suggestFolder()
            onAccepted: root.start()
        }

        PathField {
            id: folderField
            width: parent.width
            visible: root.known
            folder: true
            label: I18n.tr("Install folder")
            dialogTitle: I18n.tr("Choose the install folder")
            startDir: SettingsData.installDir || SettingsData.usualInstallDir
            onEdited: root.ownFolder = text !== ""
            onPicked: root.ownFolder = true
            onAccepted: root.start()
        }

        SettingsGroup {
            visible: Games.isWindows(root.info)

            RunnerRow {
                id: runnerRow
            }
        }

        StyledText {
            width: parent.width
            visible: root.needsExecutable
            text: I18n.tr("The installer is not marked as executable. Allow that to run it.")
            wrapMode: Text.Wrap
        }

        Item {
            width: parent.width
            height: readLicense.height
            visible: root.info?.license === true

            StyledText {
                anchors.left: parent.left
                anchors.right: readLicense.left
                anchors.verticalCenter: parent.verticalCenter
                text: I18n.tr("Installing it accepts the game's license agreement.")
                color: Theme.surfaceVariantText
                wrapMode: Text.Wrap
            }

            DButton {
                id: readLicense
                anchors.right: parent.right
                variant: "text"
                text: I18n.tr("Read it")
                onClicked: root.openLicense()
            }
        }
    }

    Column {
        width: parent.width
        spacing: Theme.spacingL
        visible: root.running

        DLoadingIndicator {
            anchors.horizontalCenter: parent.horizontalCenter
            visible: root.running && root.install?.stage !== "unpack"
        }

        DLinearProgress {
            width: parent.width
            visible: root.install?.stage === "unpack"
            value: root.install?.progress ?? 0
        }

        StyledText {
            width: parent.width
            text: root.describeRun()
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap
        }
    }

    SettingsGroup {
        visible: root.asksForFolder

        SettingsRow {
            readonly property string path: Games.isWindows(root.install) ? root.windowsPath : root.install?.dir ?? ""

            title: I18n.tr("Choose this folder in the installer")
            subtitle: path

            DActionButton {
                anchors.verticalCenter: parent.verticalCenter
                buttonSize: Theme.iconButtonSize
                iconName: "content_copy"
                tooltipText: I18n.tr("Copy")
                onClicked: Quickshell.clipboardText = parent.path
            }
        }
    }

    SettingsGroup {
        visible: root.choices.length > 0

        SettingsDropdownRow {
            text: I18n.tr("Starts with")
            description: Paths.shortenHome(root.choices[root.chosen]?.exec ?? "")
            dropdownWidth: Theme.dropdownWidthFor(root.choices[root.chosen]?.name ?? "", width * 0.7)
            optionValues: root.choices.map((choice, index) => String(index))
            options: root.choices.map(choice => choice.name)
            currentValue: String(root.chosen)
            onValueChanged: index => root.chosen = Number(index)
        }
    }

    StyledText {
        width: parent.width
        visible: Installer.done && root.choices.length === 0 && !root.install?.error
        text: Games.isWindows(root.install) ? I18n.tr("If the installation was cancelled, delete the prefix it started with. Otherwise choose the file that starts the game.") : I18n.tr("Choose the file that starts the game, unless the installation was cancelled.")
        wrapMode: Text.Wrap
    }

    actions: [
        DButton {
            visible: root.running
            variant: "tonal"
            danger: true
            text: root.install?.stopping ? I18n.tr("Force stop") : I18n.tr("Stop")
            onClicked: Games.call("install.stop", {})
        },
        DButton {
            visible: Installer.done
            variant: "tonal"
            danger: Games.isWindows(root.install)
            text: Games.isWindows(root.install) ? I18n.tr("Delete prefix") : I18n.tr("Don't add")
            onClicked: root.discardRequested()
        },
        DButton {
            visible: !root.running && (!root.asking || root.known)
            text: root.asking ? root.needsExecutable ? I18n.tr("Allow and install") : I18n.tr("Install") : root.choices.length > 0 ? I18n.tr("Continue") : I18n.tr("Choose file")
            enabled: root.acceptEnabled
            onClicked: root.asking ? root.start() : root.next()
        }
    ]
}
