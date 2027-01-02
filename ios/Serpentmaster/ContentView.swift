import SwiftUI

@MainActor
final class AppModel: ObservableObject {
    @Published var api: API?
    @Published var user: User?
    @Published var workspace: Workspace?
    @Published var error: String?
    @Published var busy = false
    @Published var restoring = true

    func signIn(server: String, username: String, password: String) async {
        busy = true
        error = nil
        defer { busy = false }
        do {
            let client = try API(server: server)
            let signedIn = try await client.login(username: username, password: password)
            let data: Workspace = try await client.request("/api/v1/workspace")
            api = client
            user = signedIn
            workspace = data
        } catch { self.error = error.localizedDescription }
    }

    func restore() async {
        defer { restoring = false }
        do {
            guard let saved = try SessionStore.load() else { return }
            let client = try API(server: saved.server, saved: saved)
            let current: User = try await client.request("/api/v1/auth/me")
            let data: Workspace = try await client.request("/api/v1/workspace")
            api = client
            user = current
            workspace = data
        } catch {
            if (error as? APIError)?.status == 401 {
                do { try SessionStore.delete() }
                catch { self.error = error.localizedDescription; return }
            }
            self.error = error.localizedDescription
        }
    }

    func refresh() async {
        guard let api else { return }
        do { workspace = try await api.request("/api/v1/workspace"); error = nil }
        catch { self.error = error.localizedDescription }
    }

    func signOut() async {
        guard let api else { return }
        busy = true
        error = nil
        defer { busy = false }
        do {
            try await api.logout()
            self.api = nil
            user = nil
            workspace = nil
        } catch {
            self.error = "Could not sign out: \(error.localizedDescription) Please try again."
        }
    }

}

struct RootView: View {
    @EnvironmentObject private var model: AppModel
    var body: some View {
        Group {
            if model.restoring { ProgressView("Restoring session…") }
            else if model.user == nil { SignInView() } else { WorkspaceView() }
        }.task { if model.restoring { await model.restore() } }
    }
}

struct SignInView: View {
    @EnvironmentObject private var model: AppModel
    @AppStorage("serverOrigin") private var server = ""
    @State private var username = ""
    @State private var password = ""

    var body: some View {
        NavigationStack {
            Form {
                Section("Server") {
                    TextField("https://example.com", text: $server)
                        .textInputAutocapitalization(.never).autocorrectionDisabled().keyboardType(.URL)
                }
                Section("Account") {
                    TextField("Username", text: $username)
                        .textInputAutocapitalization(.never).autocorrectionDisabled()
                    SecureField("Password", text: $password)
                }
                if let error = model.error { Text(error).foregroundStyle(.red) }
                Button {
                    Task {
                        await model.signIn(server: server, username: username, password: password)
                        password = ""
                    }
                } label: {
                    if model.busy { ProgressView() } else { Text("Sign in") }
                }.disabled(model.busy || server.isEmpty || username.isEmpty || password.isEmpty)
            }.navigationTitle("Serpentmaster")
        }
    }
}

struct WorkspaceView: View {
    @EnvironmentObject private var model: AppModel
    var body: some View {
        NavigationStack {
            FolderContents(folderID: nil)
                .navigationTitle("Workspace")
                .toolbar {
                    ToolbarItem(placement: .primaryAction) {
                        Button("Sign out") { Task { await model.signOut() } }.disabled(model.busy)
                    }
                }
        }
    }
}

struct FolderContents: View {
    @EnvironmentObject private var model: AppModel
    let folderID: String?

    var body: some View {
        List {
            if let error = model.error { Text(error).foregroundStyle(.red) }
            if model.user?.must_change_password == true {
                Text("Your password must be changed. Use the web app to update it.").foregroundStyle(.secondary)
            }
            if let workspace = model.workspace {
                let folders = workspace.folders.filter { $0.parent_id == folderID && !$0.archived }
                let pages = workspace.pages.filter { $0.folder_id == folderID }
                if folders.isEmpty && pages.isEmpty { Text("This folder is empty.").foregroundStyle(.secondary) }
                ForEach(folders) { folder in
                    NavigationLink {
                        FolderContents(folderID: folder.id).navigationTitle(folder.name)
                    } label: { Label(folder.name, systemImage: "folder") }
                }
                ForEach(pages) { page in
                    NavigationLink {
                        PageView(page: page)
                    } label: { Label(page.title, systemImage: "doc.text") }
                }
            }
        }.refreshable { await model.refresh() }
    }
}

struct PageView: View {
    @EnvironmentObject private var model: AppModel
    let page: PageSummary
    @State private var content: Page?
    @State private var error: String?

    var body: some View {
        Group {
            if let content {
                ScrollView {
                    // Show source verbatim so custom directives and unsupported Markdown are never lost.
                    Text(content.markdown.isEmpty ? "This page is empty." : content.markdown)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .textSelection(.enabled).padding()
                }
            } else if let error {
                ContentUnavailableView("Could not open page", systemImage: "exclamationmark.triangle", description: Text(error))
            } else { ProgressView() }
        }
        .navigationTitle(content?.title ?? page.title)
        .navigationBarTitleDisplayMode(.inline)
        .task {
            guard let api = model.api else { return }
            do { content = try await api.request("/api/v1/pages/\(page.id)") }
            catch { self.error = error.localizedDescription }
        }
    }
}
