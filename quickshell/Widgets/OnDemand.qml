import QtQuick

// A menu or dialog that is only made once it is needed, which leaves the start of the app quicker.
Loader {
    function get() {
        active = true;
        return item;
    }

    active: false
}
