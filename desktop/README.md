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

## Publish desktop downloads

The three published desktop packages and their manifest live in Git under `frontend/public/desktop-builds/`. A regular `docker compose up --build -d` builds the server with these files and serves them at `/download`.

When releasing a new desktop shell, collect all three packages from the Desktop builds workflow into one directory and run `make desktop-downloads DESKTOP_ARTIFACT_DIR=/path/to/artifacts`. Review and commit the updated packages and manifest with the shell release. For a local release build, put the three packages in `desktop/dist` and run `make desktop-downloads`. Use `make desktop-mac-universal` for the Mac ZIP and `make desktop-linux desktop-linux-package` for the Linux ZIP. The Linux ZIP includes an app-menu launcher, icon, and installation instructions. Windows and Linux packages currently target x64.

## Updates

Users get web UI and API updates after the server is redeployed and they reload or reopen the app. Desktop shell updates, including icon changes, require downloading the new package from `/download` and replacing the installed app. The prototype has no automatic desktop updater. The saved server address is kept in the user configuration directory.
