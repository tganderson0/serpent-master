# iOS prototype

Open `Serpentmaster.xcodeproj` in Xcode and run the Serpentmaster scheme on an iOS 17 or newer simulator. For a physical device, select your development team in Signing & Capabilities and use an HTTPS server reachable from the device. Start the local server with `make dev` and use `http://localhost:5173` in the simulator. On a physical device, localhost refers to the device itself.

The simulator home screen includes the Serpentmaster PWA. Use it as the reference when comparing iOS feature parity.

Enter the server origin and an existing account's credentials. Use the workspace navigator to browse and create folders and pages, or use Search to find folder names and page titles, including archived items. Pull down to refresh. Folder actions support renaming and archiving. The Archive lists archived folders and pages and lets owners restore them.

Pages open in View mode. Use the pencil to open the same formatted editor and save controls as the mobile website. The iOS editor also has touch buttons for bold, italic, inline code, headings, and lists. D&D Beyond cards and other website blocks use the shared editor and Markdown format. View mode uses the same D&D Beyond card renderer, including artwork saved with the page.

The rich-text editor and D&D Beyond card renderer require a server running the updated frontend. On older servers, use **Edit Markdown source** in the page actions menu. This menu also opens the table of contents, exports Markdown, and lets owners rename, move, or archive a page. Profile & settings controls the color theme and per-account autosave on this device.

Managing share links and changing passwords are available in the web app.

The app remembers the server origin, but not the password. It stores the active session cookie in the device Keychain and restores it on launch. Signing out calls the server to revoke the session and removes it from Keychain; if the server cannot be reached, sign-out remains pending and can be retried. HTTPS is required except for loopback HTTP development. The app does not support server URLs with a path prefix.

To check the simulator build without signing:

```sh
xcodebuild -project ios/Serpentmaster.xcodeproj -scheme Serpentmaster -sdk iphonesimulator -configuration Debug CODE_SIGNING_ALLOWED=NO build
```
