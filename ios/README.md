# iOS prototype

Open `Serpentmaster.xcodeproj` in Xcode and run the Serpentmaster scheme on an iOS 17 or newer simulator. For a physical device, select your development team in Signing & Capabilities and use an HTTPS server reachable from the device. Start the local server with `make dev` and use `http://localhost:5173` in the simulator. On a physical device, localhost refers to the device itself.

Enter the server origin and an existing account's credentials. Browse folders and pages, pull down to refresh, and select a page to read its Markdown source. The prototype does not yet render formatted Markdown, show shared or archived items, or edit pages. Password changes must be performed in the web app.

The app remembers the server origin, but not the password. It stores the active session cookie in the device Keychain and restores it on launch. Signing out calls the server to revoke the session and removes it from Keychain; if the server cannot be reached, sign-out remains pending and can be retried. HTTPS is required except for loopback HTTP development. The app does not support server URLs with a path prefix.

To check the simulator build without signing:

```sh
xcodebuild -project ios/Serpentmaster.xcodeproj -scheme Serpentmaster -sdk iphonesimulator -configuration Debug CODE_SIGNING_ALLOWED=NO build
```
