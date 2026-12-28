# Changelog

## Unreleased

### Changes

- The bar of the chosen game is docked along the bottom of the library and more compact. The covers end above it, and with no game chosen it shows how many games are shown.

### Fixes

- The mouse pointer is hidden over dialogs and menus too while the gamepad or keyboard is in use.

## v0.6.6 (2026-12-27)

### Fixes

- Games added to Steam are added again with the new path when Dux Games is installed elsewhere, such as from a package after `make install`, instead of pointing at a program that is gone.
- The focus ring on the tabs at the side of the artwork and edit dialogs is no longer cut off at its sides.
- A cover or banner that has not shown after a few seconds is loaded once more.

## v0.6.5 (2026-12-26)

### Changes

- On a gamepad, left and right go to what sits right beside a dropdown, which A then changes, so a dropdown no longer blocks the way. The migrate tool's From and To are one above the other.
- Dropdowns in the install and import dialogs widen to show the whole program name.
- The saves dialog says what a backup or restore did in a toast, where it can't be missed.

### Fixes

- A backup started right after another one ended is no longer turned away as if one were still being made.

## v0.6.0 (2026-12-26)

### New Features

- Migrate, in the Games settings, points games at their install or prefix folders after these were moved, and moves Windows games to another runner. It shows which games it finds, and backs up the library first.
- Logs in a game's menu opens the logs folder or a dialog with the log of the last run, which follows the game while it runs and can be copied.
- Backups show their progress while they run, automatic ones included, and say when they are done.

### Changes

- Backup files are named `dux-games-manual-…` or `dux-games-auto-…`, and the list groups the ones you made apart from the automatic ones.
- Play says Starting… until the game has started, a game another launcher starts says so, and a game that closes right after it started points to its logs.
- Restoring a backup, putting back saves and deleting a prefix show that they are running and when they are done.
- The saves dialog shows where the saves are beside the backups, with the automatic backups apart from the kept ones, and the gamepad moves within each and across between them.

## v0.5.0 (2026-12-26)

### New Features

- In a narrow window the bar keeps the game's name readable, with Play as an icon and Edit and Saves in its menu, and the carousel gives way to the covers until the window is wider.
- The artwork size goes down to 80 px, in steps of 20 in the settings and with Ctrl and + or −.

### Changes

- Runners of one version no longer offer an update; the Latest runner of each project is the one that follows new builds.
- Covers no longer show when a game was last played, since the bar below the library does; a Windows game keeps its logo.

## v0.4.0 (2026-12-26)

### New Features

- On the desktop, a bar along the bottom of the library shows the chosen game, over the covers so they never move. F9 or the toolbar button hides it until a game is opened again. Double-clicking a game plays it, and so does Enter once the bar shows it. The gamepad still opens the game's page.
- F2 edits the chosen game and Delete removes it.
- The keyboard's arrows stay in the list they are in, and Tab moves between the parts of the window. The gamepad still moves everywhere.
- The keyboard and the gamepad show their focus ring and hide the pointer; moving the mouse brings the pointer and its hover back and hides the ring, so the two never show at once.

### Fixes

- The covers show only the day a game was last played, which fits, rather than a cut-off date and time.
- Scrolling with the wheel no longer moves the room kept above the first row of covers, so the ring of a game in it stays whole.

## v0.3.6 (2026-12-26)

### New Features

- Last played shows the time as well as the day.
- The saves dialog lists the backups with the chosen one beside them. With a gamepad, A puts it back, Y deletes it and Start backs up now.

### Fixes

- The gamepad reaches every row of a long dialog, before the buttons at its bottom.
- Deleting a prefix with read-only folders in it, as some games and installers leave, deletes all of it instead of stopping halfway, so the next start makes the prefix again.

## v0.3.5 (2026-12-26)

### New Features

- Delete prefix in a Windows game's menu deletes its prefix and keeps the game, so its next start makes a new one.
- Removing a Windows game offers to delete its prefix whichever app made it, and says when the game itself or other games are in there.
- Both ask whether to back up the game's saves first.
- Importing from another launcher can give Windows games the default runner instead of the Wine they ran with there.
- The gamepad's X or Square button stops the chosen game while it runs, and the button hints say so.
- The saves dialog is laid out in sections: which game the saves were matched to, where they are now, and the backups, each saying why it was made.

### Fixes

- A game that ends within a minute, such as one that failed to start, no longer backs up its saves.
- Only the backups made after playing or by automatic backups give way to newer ones. Those made by you, before putting one back or before deleting a prefix stay until you delete them.

## v0.3.4 (2026-12-26)

### New Features

- A welcome screen for an empty library, with importing first and the other ways to add a game beside it.
- The gamepad's Start button presses the main button of a dialog, such as Save in the game editor, shown in the button hints.
- The game page has Open logs once a game has run.
- Dux Games can be translated: each language is a file in `quickshell/translations`, see CONTRIBUTING.
- In Steam's Game Mode, the app starts fullscreen and stays so.

### Fixes

- The packages require Qt's image formats, so WebP covers and banners from SteamGridDB always show. Arch left them out before.
- A game without a logo shows its name in the app's own font, bold, instead of a serif display font.
- The Fedora, Debian and Ubuntu packages open on X11 sessions too.
- While Steam runs, its copy of a controller no longer makes each press count twice.
- Without another choice, the default runner is GE-Proton (Latest), which follows new builds, instead of the build that was downloaded.
- The runner choice in Settings and the game editor shows the whole name of a build.
- The backup folder sits with the list of backups, since every backup goes there, not only automatic ones.
- The window is named Dux Games in the taskbar and when switching windows.
- Covers fade in as they load, and reduce motion keeps them from growing on hover.

## v0.3.3 (2026-12-26)

### New Features

- Each Proton project in Settings › Runners has a Latest row that downloads its newest build and updates it. While a Latest runner is used, new builds are downloaded by themselves, checked weekly when the app starts or a game ends, and the old build goes unless a game was set to it.
- Date formats such as DD/MM/YYYY, MM/DD/YYYY, YYYY-MM-DD and D MMM YYYY, and time formats with or without seconds, each shown with today as an example. They are used for every date in the app.
- Covers and banners show when the hovered or chosen game was last played, next to its platform.

### Fixes

- The name under a game in covers and banners is no longer covered by its ring when the game is chosen or hovered.
- The focus ring in the settings sidebar and the menu goes around the button and follows its corners, as everywhere else.

## v0.3.2 (2026-12-26)

### New Features

- GE-Proton (Latest) and Proton-CachyOS (Latest) runners, for a game or the default, which start the newest installed build of each.

### Fixes

- The screen no longer dims while the app is used with a gamepad, until 5 minutes after the last press. On GNOME, keeping the screen on is now asked of its session manager, which it listens to, also while a game runs.
- The window opens maximised on desktops that float windows, such as GNOME and KDE, and remembers when it was not. Tiling desktops place it as before.
- A game whose Proton build was removed, by Dux Games or by another launcher, starts with the newest build of the same project.
- Switching a game between Proton and Wine keeps its saves and settings, since both now use the same Windows profile in its prefix.
- The gamepad no longer gets stuck when the focus was left on something that closed. The next press brings it back.

## v0.3.1 (2026-12-26)

### Fixes

- The menu no longer marks its first row when opened with the mouse.
- The ring around a game in the first row of covers or the first column of banners is no longer cut off.
- The app's icon shows in GNOME and other desktops that load icons with gdk-pixbuf.

## v0.3.0 (2026-12-25)

### New Features

- A list view with each game's icon, where it comes from, playtime and when it was last played. Its headings sort the library.
- A menu that slides in on any page, with Back on a gamepad or the button next to the search: Library, Settings, Fullscreen and Close Dux Games.
- The library's collections, favorites and hidden games are tabs, which LB and RB go through.
- One View and sort button in place of the view, sort, hidden games and settings buttons.
- The gamepad's button hints are in a bar along the bottom, with pictures of the controller's own buttons.
- A game's options open beside its artwork, never over it.
- The cover under the pointer rises, gets a ring and shows its name in the accent colour.
- Drop a game, an installer or a folder of games on the window to add it.
- Typing in the library searches it.
- Ctrl with the mouse wheel, or with + and −, makes the covers bigger or smaller a column at a time. Ctrl+0 puts them back.
- Covers, buttons and rows show when the pointer is over them. The window used to keep that from them.
- The mouse's back button goes back from a game's page or settings.
- A Backups page in the settings. Back up everything, only the games and settings, or only game saves into a backup folder, and restore or delete them from the list there. Artwork and the SteamGridDB key stay out; missing artwork can be fetched again in the artwork settings.
- Automatic backups, off until turned on in the Backups settings, of everything, the games and settings, or the game saves. Every week by default and kept 5 at a time in ~/Backups/Dux Games, they are made a minute after the app starts or when a game ends, once one is due.
- Restoring game saves offers to put the newest saves back into the games.
- Game saves are backed up when a game ends, keeping the last 5, and can be put back from Saves on a game's page or in its menu. Where a game saves comes from the Ludusavi manifest, and works for games Dux Games starts itself.
- A game's Saves can take folders of its own, for games whose saves the manifest doesn't know.
- A game's Saves shows the folders it looks in and what they hold, how the game was matched, with a link to its PCGamingWiki page, and deletes backups.
- Back up all saves now, in the Backups settings.
- The Backups settings show when the last automatic backup was made, why it failed, when the next is due, and which games' saves were left out.
- A game's Saves says when only the folders you added are used.
- Date and time formats in the Appearance settings, used for every date in the app. They follow Dux Shell until changed.
- With a gamepad, Y, Start and X go to the library, settings and fullscreen from the menu, and the hint bar shows that the bumpers turn settings pages.
- The focus ring is 2 px in the theme's accent color by default, and its color can be chosen in the Appearance settings. The library marks its current game with it, around the cover, and a focused text button is filled in its color.
- Deleting a game's prefix backs up its saves first.
- The runner settings have a tab for each Proton project with its installed and downloadable builds, and an Installed only switch. Other runners have a tab of their own.

### Fixes

- With a gamepad, the current game in the library no longer hides under the hint bar, and a pointer resting over the window no longer marks a second game.
- What a gamepad press asked for, like a game's saves, could wait for the next press or window switch to show.

## v0.2.0 (2026-12-22)

### New Features

- Corner radius, density, motion and ripple settings follow Dux Shell until changed in the app. Resetting one follows Dux Shell again.
- Favorites, and collections with names of your own. The library can show just one of them, and LT and RT go through them.
- Import from Lutris, in the same dialog as games folders. Linux and Windows games keep their settings and prefix and start without it, others start through Lutris. Its playtime comes along, also for games you already have.
- Import from Heroic. GOG games and the ones added by hand start directly, with Heroic's prefix and settings; Epic and Amazon games through Heroic.
- DXVK for games on Wine where Vulkan works. It is downloaded the first time a game needs it or from the runner settings, and can be turned off for each game.
- A Steam runtime switch for Linux games that don't open, in Edit > Launch. It is off by default.
- A note in the system settings when games cannot open a connected controller, with the package that allows it.
- A warning when 32-bit graphics drivers are missing, in the system settings and when a 32-bit game starts.
- Games that are not installed any more say so, and offer to remove them.
- Wine and Proton builds of Lutris and Heroic can be chosen as runners.
- Steam gets a game's new name and artwork the next time it is closed, or through Update in Steam.
- A game started from Steam stops when Steam stops it.
- Done on the on-screen keyboard goes from the search to its results.
- Add to Steam in a game's menu. Steam starts it through Dux Games, with its artwork.
- Import from Steam. Installed games start through it, and bring their playtime, cover, banner and logo.
- An on-screen keyboard for gamepads. A on a text field opens it.
- Pressing the right stick jumps to the search, which says how many games it goes through.
- Windows games through Wine or Proton. Each game gets its own prefix.
- Importing a games folder finds Windows games too. A game that has a Linux version next to it is added as that.
- Game installers: Add > Game installer runs a Windows or Linux installer, finds the game afterwards and adds it. Windows ones get a new prefix, and GOG's Linux ones are unpacked without their own setup.
- Leaves fullscreen while an installer or Windows tool is open, and returns to it after.
- Windows tools in a game's menu: run a patch or other file in its prefix, add components such as vcrun2022 with winetricks and see how far each one is, open Wine's settings or the prefix folder.
- MangoHud, GameMode and gamescope for each game, or any other command in front of it.
- Uses the fixes Proton comes with for games it knows, by their GOG number or title. They can be turned off for each game.
- DLL overrides for each Windows game, for mods and patches that need them.
- Default locations for installed games, prefixes and Proton builds.
- Runners page in the settings to download, update and remove GE-Proton and Proton-CachyOS builds, and choose the default. An update moves the games to the new build and removes the old one.
- Windows games are marked in the library, which can show only Linux or only Windows games.
- Wider dialogs with tabs at the side for editing games, choosing artwork, adding components and importing. A new game's cover, banner, logo and icon show up once the name is entered, and can be changed before it is added.
- Settings are split into Library, Artwork, Runners, Controls, System, Appearance and About. System shows the dependencies games need.
- Games without a cover or banner show their name on a colour of their own.
- Downloads can be paused, continued and cancelled, from the Runners page or the library.
- Game logs are off until turned on in the settings, and then kept for the last 2 runs of each game, up to 10 MB each.

### Fixes

- The artwork settings name the games that miss artwork, and what they miss.
- The carousel could keep showing the artwork of another game after moving through it quickly.

## v0.1.0 (2026-12-21)

First version.

### New Features

- Library of Linux native games with playtime, last played, sorting, search and hidden games.
- Running games are picked up again when the app restarts.
- Import from one or more games folders, or add and edit games by hand.
- Cover, banner, icon and carousel views, and a page for each game.
- Artwork from SteamGridDB.
- Play, stop and force stop.
- The screen stays awake while a game runs.
- Gamepad support for Xbox, PlayStation and Nintendo controllers.
- Fullscreen.
- Tray icon, with the option to close to the tray while a game runs.
- Follows Dux Shell's colors, fonts and title bar.
- `dgames ipc` to list, start and stop games from a terminal.
