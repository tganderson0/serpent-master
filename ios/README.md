# iOS prototype

Open `Serpentmaster.xcodeproj` in Xcode and run the Serpentmaster scheme on an iOS 17 or newer simulator. For a physical device, select your development team in Signing & Capabilities and use an HTTPS server reachable from the device. Start the local server with `make dev` and use `http://localhost:5173` in the simulator. On a physical device, localhost refers to the device itself.

The simulator home screen includes the Serpentmaster PWA. Use it as the reference when comparing iOS feature parity.

Enter the server origin and an existing account's credentials. Browse and create folders and pages, pull down to refresh, and select a page to preview Markdown and callouts. Use the pencil button to edit Markdown source. Changes save after a short pause; Save also saves and closes the editor. If a page changes elsewhere, the app keeps your draft so you can copy it before reopening the page. The preview supports inline formatting, headings, basic lists, quotes, fenced code, and callout directives. Shared folders and pages and archived pages can be browsed from the workspace. In the source editor, type / at the start of a line to insert a special-block directive. Full Markdown rendering and rich text editing are not yet available. Password changes must be performed in the web app.

The app remembers the server origin, but not the password. It stores the active session cookie in the device Keychain and restores it on launch. Signing out calls the server to revoke the session and removes it from Keychain; if the server cannot be reached, sign-out remains pending and can be retried. HTTPS is required except for loopback HTTP development. The app does not support server URLs with a path prefix.

To check the simulator build without signing:

```sh
xcodebuild -project ios/Serpentmaster.xcodeproj -scheme Serpentmaster -sdk iphonesimulator -configuration Debug CODE_SIGNING_ALLOWED=NO build
```
