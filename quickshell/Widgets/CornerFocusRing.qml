import QtQuick
import qs.Common
import qs.DCommon.Widgets

// A focus ring around a button whose corners differ, as in a group of rows.
FocusRing {
    topLeftRadius: parent.topLeftRadius + Theme.focusRingOffset
    topRightRadius: parent.topRightRadius + Theme.focusRingOffset
    bottomLeftRadius: parent.bottomLeftRadius + Theme.focusRingOffset
    bottomRightRadius: parent.bottomRightRadius + Theme.focusRingOffset
}
