import SwiftUI
import WebKit

struct RichTextEditor: View {
    let url: URL
    let cookie: HTTPCookie
    let onClose: () -> Void

    @State private var ready = false
    @State private var failed = false

    var body: some View {
        ZStack {
            ServerWebView(url: url, cookie: cookie, onReady: { ready = true },
                          onClose: onClose, onFailure: { failed = true })
                .opacity(ready && !failed ? 1 : 0)
                .accessibilityHidden(!ready || failed)

            if failed {
                ContentUnavailableView {
                    Label("Could not open rich-text editor", systemImage: "exclamationmark.triangle")
                } description: {
                    Text("Check your connection and server version. You can also edit the page as Markdown source.")
                } actions: {
                    Button("Return to page", action: onClose).buttonStyle(.bordered)
                }
            } else if !ready {
                VStack(spacing: 16) {
                    ProgressView("Loading editor…")
                    Button("Cancel", action: onClose)
                }
            }
        }
        .interactiveDismissDisabled()
        .task {
            do { try await Task.sleep(for: .seconds(25)) } catch { return }
            if !ready { failed = true }
        }
    }
}

private struct ServerWebView: UIViewRepresentable {
    let url: URL
    var cookie: HTTPCookie? = nil
    var reference: BeyondReference? = nil
    var onHeight: ((CGFloat) -> Void)? = nil
    var onReady: () -> Void = {}
    var onClose: () -> Void = {}
    let onFailure: () -> Void

    func makeCoordinator() -> Coordinator { Coordinator(self) }

    func makeUIView(context: Context) -> WKWebView {
        let configuration = WKWebViewConfiguration()
        configuration.websiteDataStore = .nonPersistent()
        configuration.userContentController.add(context.coordinator, name: "serpentmasterEditor")

        let view = WKWebView(frame: .zero, configuration: configuration)
        view.navigationDelegate = context.coordinator
        view.uiDelegate = context.coordinator
        if reference != nil {
            view.scrollView.isScrollEnabled = false
            view.isOpaque = false
            view.backgroundColor = .clear
        }
        if let cookie {
            configuration.websiteDataStore.httpCookieStore.setCookie(cookie) { [weak view] in
                view?.load(URLRequest(url: url))
            }
        } else {
            view.load(URLRequest(url: url))
        }
        return view
    }

    func updateUIView(_ view: WKWebView, context: Context) {
        context.coordinator.editor = self
    }

    static func dismantleUIView(_ view: WKWebView, coordinator: Coordinator) {
        view.stopLoading()
        view.configuration.userContentController.removeScriptMessageHandler(forName: "serpentmasterEditor")
        view.navigationDelegate = nil
        view.uiDelegate = nil
    }

    final class Coordinator: NSObject, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler {
        var editor: ServerWebView

        init(_ editor: ServerWebView) { self.editor = editor }

        private func isSurfaceURL(_ url: URL?) -> Bool {
            guard let url else { return false }
            let expected = editor.url
            return url.scheme == expected.scheme && url.host == expected.host && url.port == expected.port &&
                url.path == expected.path && url.user == nil && url.password == nil
        }

        func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
            guard message.frameInfo.isMainFrame, isSurfaceURL(message.frameInfo.request.url) else { return }
            if let height = message.body as? Double, height.isFinite, height > 0 {
                editor.onHeight?(CGFloat(height))
                return
            }
            switch message.body as? String {
            case "ready":
                if let reference = editor.reference, let view = message.webView {
                    view.callAsyncJavaScript(
                        "window.dispatchEvent(new CustomEvent('serpentmaster-reference', { detail: { source, encoded } }))",
                        arguments: ["source": reference.source, "encoded": reference.encoded],
                        in: nil, in: .page
                    ) { result in
                        if case .failure = result { self.editor.onFailure() }
                    }
                }
                editor.onReady()
            case "close": editor.onClose()
            case "unavailable": editor.onFailure()
            default: break
            }
        }

        func webView(_ view: WKWebView, decidePolicyFor action: WKNavigationAction) async -> WKNavigationActionPolicy {
            if action.targetFrame?.isMainFrame == false { return .allow }
            if isSurfaceURL(action.request.url) { return .allow }
            if action.navigationType == .linkActivated,
               let url = action.request.url, ["https", "http"].contains(url.scheme ?? "") {
                await UIApplication.shared.open(url)
            } else if action.targetFrame?.isMainFrame == true && view.url == nil {
                editor.onFailure()
            }
            return .cancel
        }

        func webView(_ view: WKWebView, decidePolicyFor navigationResponse: WKNavigationResponse) async -> WKNavigationResponsePolicy {
            guard navigationResponse.isForMainFrame else { return .allow }
            guard isSurfaceURL(navigationResponse.response.url),
                  let response = navigationResponse.response as? HTTPURLResponse,
                  (200..<300).contains(response.statusCode) else {
                editor.onFailure()
                return .cancel
            }
            return .allow
        }

        func webView(_ view: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
            if (error as NSError).code != NSURLErrorCancelled { editor.onFailure() }
        }

        func webView(_ view: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
            editor.onFailure()
        }

        func webViewWebContentProcessDidTerminate(_ view: WKWebView) {
            editor.onFailure()
        }

        func webView(_ view: WKWebView, createWebViewWith configuration: WKWebViewConfiguration,
                     for action: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
            if action.navigationType == .linkActivated, let url = action.request.url,
               ["https", "http"].contains(url.scheme ?? "") {
                UIApplication.shared.open(url)
            }
            return nil
        }
    }
}

private struct BeyondReference {
    let source: String
    let encoded: String

    private static let attribute = #/(?:\{|\s)(url|snapshot)=(?:"([^"]*)"|'([^']*)'|([^\s}]+))/#

    init(directive: String) {
        let attributes = directive.matches(of: Self.attribute)
        func value(for key: String) -> String {
            guard let match = attributes.first(where: { $0.1 == key }) else { return "" }
            return String(match.2 ?? match.3 ?? match.4 ?? "")
        }
        source = value(for: "url")
        encoded = value(for: "snapshot")
    }

    var sourceURL: URL? {
        guard let url = URL(string: source), url.scheme == "https", let host = url.host?.lowercased(),
              host == "dndbeyond.com" || host == "www.dndbeyond.com" else { return nil }
        return url
    }
}

struct BeyondSnapshotPreview: View {
    @EnvironmentObject private var model: AppModel
    @AppStorage("appearance") private var appearance = "System"
    @State private var height: CGFloat?
    @State private var failed = false
    let directive: String

    var body: some View {
        let reference = BeyondReference(directive: directive)
        if let url = surfaceURL, !failed {
            ZStack(alignment: .top) {
                ServerWebView(url: url, reference: reference,
                              onHeight: { height = $0 }, onFailure: { failed = true })
                    .frame(height: height ?? 48)
                    .opacity(height == nil ? 0 : 1)
                    .accessibilityHidden(height == nil)
                if height == nil {
                    ProgressView("Loading D&D Beyond card…").padding(8)
                }
            }
            .task {
                do { try await Task.sleep(for: .seconds(15)) } catch { return }
                if height == nil { failed = true }
            }
        } else {
            VStack(alignment: .leading, spacing: 6) {
                Label("D&D Beyond preview unavailable", systemImage: "book.closed")
                if let source = reference.sourceURL {
                    Link("Open in D&D Beyond", destination: source).font(.subheadline)
                }
            }
            .padding(12)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(.quaternary, in: RoundedRectangle(cornerRadius: 8))
        }
    }

    private var surfaceURL: URL? {
        guard let api = model.api,
              var components = URLComponents(url: api.baseURL, resolvingAgainstBaseURL: false) else { return nil }
        components.path = "/ios/reference"
        components.queryItems = [URLQueryItem(name: "theme", value: appearance.lowercased())]
        return components.url
    }
}
