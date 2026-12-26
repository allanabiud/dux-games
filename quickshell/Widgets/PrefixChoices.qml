import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services

// What deleting a Windows game's prefix takes with it, and whether its saves are backed up first.
SettingsGroup {
    id: root

    property var game: null
    // Asks whether to delete the prefix at all, instead of only how.
    property bool asking: false
    property bool deleting: false
    property bool backUp: true

    signal deletingToggled(bool checked)
    signal backUpToggled(bool checked)

    readonly property string prefix: game?.hasPrefix && !game?.launcher ? game.prefix : ""
    readonly property string warning: {
        if (prefix === "")
            return "";
        const notes = [Paths.shortenHome(prefix)];
        if ((game.exec ?? "").startsWith(prefix + "/"))
            notes.push(I18n.tr("The game itself is in there and goes too"));
        if ((game.sharingPrefix ?? []).length > 0)
            notes.push(I18n.tr("Also used by %1").arg(game.sharingPrefix.join(", ")));
        return notes.join(" · ");
    }

    visible: prefix !== ""

    SettingsToggleRow {
        visible: root.asking
        text: I18n.tr("Delete its Windows prefix too")
        description: root.warning
        checked: root.deleting
        onToggled: checked => root.deletingToggled(checked)
    }

    StyledText {
        width: parent.width
        visible: !root.asking
        leftPadding: Theme.spacingM
        rightPadding: Theme.spacingM
        text: root.warning
        color: Theme.surfaceVariantText
        wrapMode: Text.Wrap
    }

    SettingsToggleRow {
        visible: root.deleting
        text: I18n.tr("Back up its saves first")
        description: I18n.tr("Saves are often in the prefix. The known ones are kept with the game's backups.")
        checked: root.backUp
        onToggled: checked => root.backUpToggled(checked)
    }
}
