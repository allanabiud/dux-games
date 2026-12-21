import QtQuick
import QtTest

// Presses keys inside our own window. Qt offers this only in its test module, so it is loaded when a gamepad is.
Item {
    function press(key) {
        events.keyClick(key, Qt.NoModifier, -1);
    }

    // One character of ASCII.
    function type(character) {
        events.keyClickChar(character, Qt.NoModifier, -1);
    }

    TestEvent {
        id: events
    }
}
