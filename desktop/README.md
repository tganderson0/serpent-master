# Serpentmaster desktop prototype

The Wails app opens a trusted, existing Serpentmaster server in the system webview. Enter its origin, choose **Connect**, then choose **Open Serpentmaster** and sign in. The app saves the server address in `Serpentmaster/server.txt` under your OS user configuration directory. The webview manages the session cookie.

To change servers, close the app and remove that file, or launch the executable from a terminal with `-server https://docs.example.com` for a one-time override. On macOS, you can pass arguments with `open -n desktop/dist/Serpentmaster.app --args -server https://docs.example.com`.

For local development, start the web stack with `make dev` and connect the app to `http://localhost:5173`. HTTP is accepted for loopback addresses.

Build from the repository root with Go 1.26 or newer. The desktop app has its own Go module.

| Platform | Build | Output and requirements |
| --- | --- | --- |
| macOS | `make desktop-mac` | `desktop/dist/Serpentmaster.app`. Requires Xcode command-line tools. The bundle is ad hoc signed for local use. |
| Windows | `make desktop-windows` | `desktop/dist/Serpentmaster.exe`. Requires Microsoft Edge WebView2 Runtime on the target machine. |
| Linux | `make desktop-linux` | `desktop/dist/serpentmaster`. On Ubuntu 24.04 install `libgtk-4-dev` and `libwebkitgtk-6.0-dev` to build. The target machine needs GTK 4 and WebKitGTK 6.0. |

Run `make desktop-test` for the setup tests. The Desktop builds workflow packages a macOS app ZIP, a Windows executable, and a Linux ZIP. Build artifacts are intended for prototype testing. Navigation and external links currently follow the platform webview's behavior.

## Host desktop downloads

The website exposes `/download` to desktop browsers. To include binaries in the hosted web build, collect the files from the Desktop builds workflow into one directory and run `make desktop-downloads DESKTOP_ARTIFACT_DIR=/path/to/artifacts` before building and deploying the production image. For local builds, package the Linux binary with `zip -j desktop/dist/Serpentmaster-linux-amd64.zip desktop/dist/serpentmaster` and run `make desktop-downloads` to stage the contents of `desktop/dist`. Use `make desktop-mac-universal` to build the Mac download for both Apple Silicon and Intel.

The staging command copies the available packages under `frontend/public/desktop-builds/` and publishes their manifest. The directory is ignored by Git. Vite serves these files in development and embeds them in the production frontend build. The downloads page lists only staged packages and uses browser platform and architecture hints when available. Windows and Linux packages currently target x64.
