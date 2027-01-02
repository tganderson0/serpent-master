import SwiftUI
import UIKit
import UniformTypeIdentifiers

@MainActor
final class AppModel: ObservableObject {
    @Published var api: API?
    @Published var user: User?
    @Published var workspace: Workspace?
    @Published var error: String?
    @Published var busy = false
    @Published var restoring = true

    var preferenceAccount: String? {
        guard let api, let user else { return nil }
        return "autosave|\(api.baseURL.absoluteString)|\(user.username.lowercased())"
    }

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

private enum WorkspaceStyle {
    static let canvas = adaptive(0xffffff, 0x020617)
    static let panel = adaptive(0xf8fafc, 0x0f172a)
    static let selected = adaptive(0xe2e8f0, 0x334155)
    static let border = adaptive(0xe2e8f0, 0x1e293b)
    static let ink = adaptive(0x0f172a, 0xf1f5f9)
    static let muted = adaptive(0x475569, 0x94a3b8)

    private static func adaptive(_ light: UInt32, _ dark: UInt32) -> Color {
        Color(uiColor: UIColor { traits in
            let hex = traits.userInterfaceStyle == .dark ? dark : light
            return UIColor(red: CGFloat((hex >> 16) & 255) / 255,
                           green: CGFloat((hex >> 8) & 255) / 255,
                           blue: CGFloat(hex & 255) / 255, alpha: 1)
        })
    }
}

private extension View {
    func workspaceSurface() -> some View {
        frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(WorkspaceStyle.canvas)
            .toolbarBackground(WorkspaceStyle.canvas, for: .navigationBar)
            .toolbarBackground(.visible, for: .navigationBar)
            .navigationBarTitleDisplayMode(.inline)
    }

    func navigatorPanel() -> some View {
        padding(12)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(WorkspaceStyle.panel, in: RoundedRectangle(cornerRadius: 12))
            .overlay { RoundedRectangle(cornerRadius: 12).strokeBorder(WorkspaceStyle.border) }
    }
}

private struct NavigatorRow: View {
    let title: String
    let icon: String
    var subtitle: String? = nil

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: icon).frame(width: 20).foregroundStyle(WorkspaceStyle.muted)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 3) {
                Text(title).font(.subheadline).foregroundStyle(WorkspaceStyle.ink)
                if let subtitle { Text(subtitle).font(.caption).foregroundStyle(WorkspaceStyle.muted) }
            }
            Spacer(minLength: 4)
            Image(systemName: "chevron.right").font(.caption2).foregroundStyle(WorkspaceStyle.muted)
                .accessibilityHidden(true)
        }
        .padding(.horizontal, 8)
        .frame(minHeight: 44)
        .contentShape(Rectangle())
    }
}

struct RootView: View {
    @EnvironmentObject private var model: AppModel
    @AppStorage("appearance") private var appearance = "System"

    var body: some View {
        Group {
            if model.restoring { ProgressView("Restoring session…") }
            else if model.user == nil { SignInView() } else { WorkspaceView() }
        }
        .tint(WorkspaceStyle.ink)
        .preferredColorScheme(appearance == "Dark" ? .dark : appearance == "Light" ? .light : nil)
        .task { if model.restoring { await model.restore() } }
    }
}

struct SignInView: View {
    @EnvironmentObject private var model: AppModel
    @AppStorage("serverOrigin") private var server = ""
    @State private var username = ""
    @State private var password = ""

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                Text("Serpentmaster").font(.largeTitle.weight(.semibold))
                VStack(alignment: .leading, spacing: 12) {
                    Text("Sign in").font(.headline)
                    Text("Server").font(.subheadline.weight(.medium))
                    TextField("https://example.com", text: $server)
                        .accessibilityLabel("Server")
                        .textInputAutocapitalization(.never).autocorrectionDisabled().keyboardType(.URL)
                        .textFieldStyle(.roundedBorder)
                    Text("Username").font(.subheadline.weight(.medium))
                    TextField("", text: $username)
                        .accessibilityLabel("Username")
                        .textInputAutocapitalization(.never).autocorrectionDisabled()
                        .textContentType(.username).textFieldStyle(.roundedBorder)
                    Text("Password").font(.subheadline.weight(.medium))
                    SecureField("", text: $password)
                        .accessibilityLabel("Password")
                        .textContentType(.password).textFieldStyle(.roundedBorder)
                    if let error = model.error { Text(error).foregroundStyle(.red) }
                    Button {
                        Task {
                            await model.signIn(server: server, username: username, password: password)
                            password = ""
                        }
                    } label: {
                        if model.busy { ProgressView() } else { Text("Sign in") }
                    }
                    .buttonStyle(.borderedProminent)
                    .disabled(model.busy || server.isEmpty || username.isEmpty || password.isEmpty)
                }
            }
            .frame(maxWidth: 420, alignment: .leading)
            .padding(.horizontal, 24)
            .padding(.vertical, 48)
            .frame(maxWidth: .infinity)
        }.workspaceSurface()
    }
}

struct WorkspaceView: View {
    @State private var searching = false
    @State private var showingProfile = false

    @AppStorage("appearance") private var appearance = "System"
    @State private var navigatorVisible = true

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 8) {
                        Button(navigatorVisible ? "Hide navigator" : "Show navigator", systemImage: "line.3.horizontal") {
                            withAnimation { navigatorVisible.toggle() }
                        }.labelStyle(.iconOnly).frame(width: 44, height: 44)
                        Text("Serpentmaster").font(.headline).accessibilityAddTraits(.isHeader)
                    }
                    HStack {
                        Button("Search workspace", systemImage: "magnifyingglass") { searching = true }
                            .labelStyle(.iconOnly).frame(width: 44, height: 44)
                        Spacer()
                        Button("Profile & settings", systemImage: "person.crop.circle") { showingProfile = true }
                            .labelStyle(.iconOnly).frame(width: 44, height: 44)
                        Spacer()
                        HStack(spacing: 2) {
                            themeButton("Light", icon: "sun.max")
                            themeButton("System", icon: "display")
                            themeButton("Dark", icon: "moon")
                        }
                        .padding(3)
                        .background(WorkspaceStyle.panel, in: Capsule())
                        .overlay { Capsule().strokeBorder(WorkspaceStyle.border) }
                        .accessibilityElement(children: .contain)
                        .accessibilityLabel("Color theme")
                    }
                }
                .foregroundStyle(WorkspaceStyle.ink)
                .padding(.horizontal, 12)
                Divider().overlay(WorkspaceStyle.border).padding(.horizontal, 12)
                if navigatorVisible {
                    FolderContents(folderID: nil)
                } else {
                    Text("Show the navigator or search to open a page.")
                        .font(.subheadline).foregroundStyle(WorkspaceStyle.muted).padding(20)
                        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                }
            }
                .background(WorkspaceStyle.canvas)
                .toolbar(.hidden, for: .navigationBar)
                .sheet(isPresented: $searching) {
                    NavigationStack { WorkspaceSearch() }
                }
                .sheet(isPresented: $showingProfile) {
                    NavigationStack { WorkspaceProfile() }
                }
        }
    }
    private func themeButton(_ theme: String, icon: String) -> some View {
        Button {
            appearance = theme
        } label: {
            Image(systemName: icon)
                .font(.subheadline)
                .frame(width: 38, height: 38)
                .background(appearance == theme ? WorkspaceStyle.selected : .clear, in: Circle())
                .contentShape(Circle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(theme)
        .accessibilityAddTraits(appearance == theme ? .isSelected : [])
    }

}

private struct WorkspaceProfile: View {
    @EnvironmentObject private var model: AppModel
    @Environment(\.dismiss) private var dismiss
    @AppStorage("appearance") private var appearance = "System"

    var body: some View {
        Form {
            Section("Account") {
                if let user = model.user { Text(user.username) }
                if let error = model.error { Text(error).foregroundStyle(.red) }
                Button("Sign out", role: .destructive) { Task { await model.signOut() } }.disabled(model.busy)
            }
            Section("Preferences") {
                Picker("Appearance", selection: $appearance) {
                    ForEach(["System", "Light", "Dark"], id: \.self) { Text($0) }
                }
                if let account = model.preferenceAccount {
                    AutosaveSetting(key: account)
                }
            }
        }
        .scrollContentBackground(.hidden)
        .workspaceSurface()
        .navigationTitle("Profile & settings")
        .toolbar { Button("Done") { dismiss() } }
    }
}

private struct AutosaveSetting: View {
    @AppStorage private var enabled: Bool

    init(key: String) {
        _enabled = AppStorage(wrappedValue: true, key)
    }

    var body: some View { Toggle("Autosave", isOn: $enabled) }
}

private struct WorkspaceSearch: View {
    @EnvironmentObject private var model: AppModel
    @Environment(\.dismiss) private var dismiss
    @FocusState private var focused: Bool
    @State private var query = ""

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                TextField("Folder names and page titles", text: $query)
                    .textFieldStyle(.roundedBorder).focused($focused)
                    .accessibilityLabel("Search folder names and page titles")
                if let workspace = model.workspace {
                    let term = query.trimmingCharacters(in: .whitespacesAndNewlines)
                    if !term.isEmpty {
                        let folders = workspace.folders.filter { $0.name.localizedCaseInsensitiveContains(term) }
                            .sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
                        let pages = (workspace.pages + workspace.archived_pages)
                            .filter { $0.title.localizedCaseInsensitiveContains(term) }
                            .sorted { $0.title.localizedStandardCompare($1.title) == .orderedAscending }
                        VStack(alignment: .leading, spacing: 0) {
                            if folders.isEmpty && pages.isEmpty {
                                Text("No matching folders or pages.").foregroundStyle(WorkspaceStyle.muted)
                            }
                            ForEach(folders) { folder in
                                NavigationLink {
                                    if folder.archived { ArchiveContents().navigationTitle("Archive") }
                                    else { FolderContents(folderID: folder.id).navigationTitle("Serpentmaster") }
                                } label: {
                                    NavigatorRow(title: folder.name, icon: "folder", subtitle: folder.archived
                                                 ? "Archive" : workspace.folderPath(folder.parent_id))
                                }
                            }
                            ForEach(pages) { page in
                                NavigationLink { PageView(page: page) } label: {
                                    NavigatorRow(title: page.title, icon: "doc.text", subtitle:
                                        workspace.archived_pages.contains { $0.id == page.id }
                                        ? "Archive" : workspace.folderPath(page.folder_id))
                                }
                            }
                        }.buttonStyle(.plain).navigatorPanel()
                    }
                }
            }.padding(16)
        }
        .workspaceSurface()
        .navigationTitle("Search workspace")
        .toolbar { Button("Done") { dismiss() } }
        .onAppear { focused = true }
    }
}

struct FolderContents: View {
    @EnvironmentObject private var model: AppModel
    @Environment(\.dismiss) private var dismiss
    @State private var renaming = false
    @State private var archiving = false
    @State private var folderError: String?
    let folderID: String?
    @State private var creating: CreateKind?
    @State private var name = ""
    @State private var creatingRequest = false
    @State private var createError: String?

    enum CreateKind: String, Identifiable {
        case page = "Page", folder = "Folder"
        var id: String { rawValue }
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                if let error = folderError ?? model.error { Text(error).foregroundStyle(.red) }
                if model.user?.must_change_password == true {
                    Text("Your password must be changed. Use the web app to update it.").foregroundStyle(.secondary)
                }
                if let workspace = model.workspace {
                    VStack(alignment: .leading, spacing: 4) {
                        HStack {
                            Label(workspace.folderPath(folderID), systemImage: folderID == nil ? "house" : "folder")
                                .font(.subheadline.weight(.semibold))
                                .accessibilityAddTraits(.isHeader)
                                .padding(.horizontal, 8)
                                .frame(maxWidth: .infinity, minHeight: 34, alignment: .leading)
                                .background(WorkspaceStyle.selected, in: RoundedRectangle(cornerRadius: 6))
                            Menu("Create new item", systemImage: "plus") {
                                Button("New page", systemImage: "doc.badge.plus") { name = ""; createError = nil; creating = .page }
                                Button("New folder", systemImage: "folder.badge.plus") { name = ""; createError = nil; creating = .folder }
                            }.labelStyle(.iconOnly).frame(minWidth: 44, minHeight: 44).disabled(creatingRequest)
                            if let folder = workspace.folders.first(where: { $0.id == folderID }) {
                                Menu("Folder actions", systemImage: "ellipsis") {
                                    Button("Rename folder", systemImage: "pencil") { name = folder.name; renaming = true }
                                    Button("Archive folder", systemImage: "archivebox") { archiving = true }
                                }.labelStyle(.iconOnly).frame(minWidth: 44, minHeight: 44).disabled(creatingRequest)
                            }
                        }
                        Divider().overlay(WorkspaceStyle.border)
                        folderRows(workspace)
                        if folderID == nil {
                            Divider().overlay(WorkspaceStyle.border).padding(.vertical, 6)
                            NavigationLink { SharedContents(parentID: nil).navigationTitle("Shared with me") } label: {
                                NavigatorRow(title: "Shared with me", icon: "person.2")
                            }
                            Divider().overlay(WorkspaceStyle.border)
                            NavigationLink { ArchiveContents().navigationTitle("Archive") } label: {
                                NavigatorRow(title: "Archive", icon: "archivebox")
                            }
                        }
                    }.buttonStyle(.plain).navigatorPanel()
                    if folderID == nil {
                        Text("Create a page or select one to start writing.")
                            .font(.subheadline).foregroundStyle(WorkspaceStyle.muted)
                            .padding(8)
                    }
                }
            }.frame(maxWidth: 720).padding(16).frame(maxWidth: .infinity)
        }
        .workspaceSurface()
        .refreshable { await model.refresh() }
        .alert("Rename folder", isPresented: $renaming) {
            TextField("Folder name", text: $name)
            Button("Cancel", role: .cancel) {}
            Button("Save") { Task { await updateFolder(archive: false) } }
                .disabled(name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
        }
        .confirmationDialog("Archive folder?", isPresented: $archiving, titleVisibility: .visible) {
            Button("Archive") { Task { await updateFolder(archive: true) } }
        }
        .sheet(item: $creating) { kind in
            NavigationStack {
                Form {
                    TextField(kind == .page ? "Page title" : "Folder name", text: $name)
                    if let createError { Text(createError).foregroundStyle(.red) }
                }
                .navigationTitle("New \(kind.rawValue.lowercased())")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Cancel") { creating = nil }.disabled(creatingRequest)
                    }
                    ToolbarItem(placement: .confirmationAction) {
                        Button("Create") { Task { await create(kind) } }
                            .disabled(creatingRequest || name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    }
                }
            }.interactiveDismissDisabled(creatingRequest)
        }
    }

    private struct Item: Identifiable {
        let id: String
        let title: String
        let order: Int64?
        let page: PageSummary?
    }

    private func folderRows(_ workspace: Workspace) -> some View {
        let folders = workspace.folders.filter { $0.parent_id == folderID && !$0.archived }
            .map { Item(id: $0.id, title: $0.name, order: $0.sort_order, page: nil) }
        let pages = workspace.pages.filter { $0.folder_id == folderID }
            .map { Item(id: $0.id, title: $0.title, order: $0.sort_order, page: $0) }
        let rows = (folders + pages).sorted {
            if $0.order != $1.order { return ($0.order ?? Int64.max) < ($1.order ?? Int64.max) }
            return $0.title.localizedStandardCompare($1.title) == .orderedAscending
        }
        return VStack(alignment: .leading, spacing: 0) {
            if rows.isEmpty {
                Text("This folder is empty.").font(.subheadline).foregroundStyle(WorkspaceStyle.muted).padding(8)
            }
            ForEach(rows) { row in
                if let page = row.page {
                    NavigationLink { PageView(page: page) } label: { NavigatorRow(title: row.title, icon: "doc.text") }
                } else {
                    NavigationLink { FolderContents(folderID: row.id).navigationTitle("Serpentmaster") } label: {
                        NavigatorRow(title: row.title, icon: "folder")
                    }
                }
            }
        }
    }

    private func updateFolder(archive: Bool) async {
        guard !creatingRequest, let folderID, let api = model.api else { return }
        creatingRequest = true
        folderError = nil
        defer { creatingRequest = false }
        do {
            let encoder = JSONEncoder()
            let body = archive ? try encoder.encode(["archived": true]) : try encoder.encode(["name": name])
            let action = archive ? "archive" : "name"
            let _: Folder = try await api.request("/api/v1/folders/\(folderID)/\(action)", method: "PUT", body: body)
            await model.refresh()
            if archive { dismiss() }
        } catch { folderError = error.localizedDescription }
    }

    private func create(_ kind: CreateKind) async {
        guard let api = model.api else { return }
        creatingRequest = true
        defer { creatingRequest = false }
        do {
            let body: [String: String] = kind == .page
                ? ["title": name, "folder_id": folderID].compactMapValues { $0 }
                : ["name": name, "parent_id": folderID].compactMapValues { $0 }
            let data = try JSONEncoder().encode(body)
            if kind == .page {
                let _: Page = try await api.request("/api/v1/pages", method: "POST", body: data)
            } else {
                let _: Folder = try await api.request("/api/v1/folders", method: "POST", body: data)
            }
            creating = nil
            await model.refresh()
        } catch { createError = error.localizedDescription }
    }
}

struct SharedContents: View {
    @EnvironmentObject private var model: AppModel
    let parentID: String?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                let items = (model.workspace?.shared_items ?? []).filter { $0.parent_id == parentID }
                if items.isEmpty { Text("No shared items.").foregroundStyle(WorkspaceStyle.muted).padding(8) }
                ForEach(items) { item in
                    NavigationLink {
                        if item.is_folder {
                            SharedContents(parentID: item.id).navigationTitle(item.label)
                        } else {
                            PageView(page: PageSummary(id: item.id, folder_id: nil, title: item.label, sort_order: nil))
                        }
                    } label: {
                        NavigatorRow(title: item.label, icon: item.is_folder ? "folder" : "doc.text",
                                     subtitle: "Shared by \(item.owner_name) · \(item.can_edit ? "Can edit" : "View only")")
                    }
                }
            }.buttonStyle(.plain).navigatorPanel().padding(16)
        }.workspaceSurface().refreshable { await model.refresh() }
    }
}

struct ArchiveContents: View {
    @EnvironmentObject private var model: AppModel
    @State private var restoringFolder: Folder?
    @State private var restoring = false
    @State private var error: String?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                if let error { Text(error).foregroundStyle(.red) }
                VStack(alignment: .leading, spacing: 4) {
                    Text("Archived folders").font(.subheadline.weight(.semibold)).accessibilityAddTraits(.isHeader)
                    let folders = (model.workspace?.folders ?? []).filter(\.archived)
                    if folders.isEmpty { Text("No archived folders.").foregroundStyle(WorkspaceStyle.muted) }
                    ForEach(folders) { folder in
                        Menu {
                            Button("Restore", systemImage: "arrow.uturn.backward") { restoringFolder = folder }
                        } label: {
                            NavigatorRow(title: folder.name, icon: "folder")
                        }.disabled(restoring)
                    }
                }.navigatorPanel()
                VStack(alignment: .leading, spacing: 4) {
                    Text("Archived pages").font(.subheadline.weight(.semibold)).accessibilityAddTraits(.isHeader)
                    let pages = model.workspace?.archived_pages ?? []
                    if pages.isEmpty { Text("No archived pages.").foregroundStyle(WorkspaceStyle.muted) }
                    ForEach(pages) { page in
                        NavigationLink { PageView(page: page) } label: {
                            NavigatorRow(title: page.title, icon: "doc.text")
                        }
                    }
                }.buttonStyle(.plain).navigatorPanel()
            }.padding(16)
        }
        .workspaceSurface()
        .refreshable { await model.refresh() }
        .confirmationDialog("Restore folder?", isPresented: Binding(
            get: { restoringFolder != nil },
            set: { if !$0 { restoringFolder = nil } }
        ), presenting: restoringFolder) { folder in
            Button("Restore") { Task { await restore(folder) } }
        } message: { folder in Text(folder.name) }
    }

    private func restore(_ folder: Folder) async {
        guard !restoring, let api = model.api else { return }
        restoring = true
        error = nil
        defer { restoring = false }
        do {
            let body = try JSONEncoder().encode(["archived": false])
            let _: Folder = try await api.request("/api/v1/folders/\(folder.id)/archive", method: "PUT", body: body)
            await model.refresh()
            error = model.error
        } catch { self.error = error.localizedDescription }
    }
}

struct PageView: View {
    @EnvironmentObject private var model: AppModel
    @Environment(\.dismiss) private var dismiss
    @AppStorage("appearance") private var appearance = "System"
    @State private var showingRichEditor = false
    @State private var showingDetails = false
    @State private var newTitle = ""
    @State private var newFolder: String?
    @State private var actionError: String?
    @State private var confirmingArchive = false
    @State private var showingOutline = false
    @State private var headingTarget: Int?
    @State private var exporting = false

    let page: PageSummary
    @State private var content: Page?
    @State private var draft = ""
    @State private var editing = false
    @State private var saving = false
    @State private var error: String?
    @State private var confirmDiscard = false
    @State private var autosaveTask: Task<Void, Never>?
    @State private var selection = NSRange(location: 0, length: 0)
    @State private var insertion: SlashInsertion?

    var body: some View {
        Group {
            if let content {
                if editing {
                    VStack(spacing: 0) {
                        MarkdownSourceEditor(text: $draft, selection: $selection, insertion: $insertion, editable: !saving)
                        if let query = slashQuery {
                            ScrollView(.horizontal) {
                                HStack {
                                    ForEach(slashCommands.filter { query.isEmpty || $0.name.lowercased().contains(query) }) { command in
                                        Button(command.name) {
                                            insertion = SlashInsertion(range: slashRange, text: command.source)
                                        }.buttonStyle(.bordered)
                                    }
                                }.padding(8)
                            }.background(.bar)
                        }
                    }
                } else {
                    ScrollViewReader { reader in
                        ScrollView {
                            VStack(alignment: .leading, spacing: 16) {
                                HStack(spacing: 8) {
                                    Text(content.title).font(.title3.weight(.semibold))
                                        .accessibilityAddTraits(.isHeader)
                                        .frame(maxWidth: .infinity, alignment: .leading)
                                    if content.archived {
                                        Text("Archived").font(.caption).foregroundStyle(WorkspaceStyle.muted)
                                    }
                                    pageActions(content)
                                }
                                Divider().overlay(WorkspaceStyle.border)
                                MarkdownPreview(markdown: content.markdown)
                            }
                            .padding(16)
                            .frame(maxWidth: 760, alignment: .leading)
                            .frame(maxWidth: .infinity)
                        }
                        .onChange(of: headingTarget) { _, target in
                            if let target { withAnimation { reader.scrollTo(target, anchor: .top) } }
                        }
                    }
                }
            } else if let error {
                ContentUnavailableView("Could not open page", systemImage: "exclamationmark.triangle", description: Text(error))
            } else { ProgressView() }
        }
        .workspaceSurface()
        .navigationTitle("Serpentmaster")
        .navigationBarBackButtonHidden(editing)
        .toolbar {
            if let content {
                if editing {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Close") {
                            autosaveTask?.cancel()
                            if draft == content.markdown { editing = false } else { confirmDiscard = true }
                        }.disabled(saving)
                    }
                    ToolbarItem(placement: .confirmationAction) {
                        Button("Save") { autosaveTask?.cancel(); Task { await save(close: true) } }.disabled(saving)
                    }
                }
            }
        }
        .fullScreenCover(isPresented: $showingRichEditor, onDismiss: {
            Task {
                await reloadPage()
                await model.refresh()
            }
        }) {
            if let api = model.api, let cookie = api.editorCookie(), let url = editorURL(api: api) {
                RichTextEditor(url: url, cookie: cookie) { showingRichEditor = false }
            } else {
                Button("Return to page") { showingRichEditor = false }
            }
        }
        .sheet(isPresented: $showingDetails) {
            NavigationStack {
                Form {
                    TextField("Page title", text: $newTitle)
                    Picker("Folder", selection: $newFolder) {
                        Text("Workspace").tag(nil as String?)
                        if let workspace = model.workspace {
                            ForEach(workspace.folders.filter { !$0.archived }) { folder in
                                Text(workspace.folderPath(folder.id)).tag(Optional(folder.id))
                            }
                        }
                    }
                    if let actionError { Text(actionError).foregroundStyle(.red) }
                }
                .navigationTitle("Rename or move")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Cancel") { showingDetails = false }.disabled(saving)
                    }
                    ToolbarItem(placement: .confirmationAction) {
                        Button("Save") { Task { await updateDetails() } }
                            .disabled(saving || newTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    }
                }
            }.interactiveDismissDisabled(saving)
        }
        .sheet(isPresented: $showingOutline) {
            NavigationStack {
                ScrollView {
                    VStack(alignment: .leading, spacing: 4) {
                        let headings = MarkdownPreview(markdown: content?.markdown ?? "").headings
                        if headings.isEmpty { Text("No headings.").foregroundStyle(WorkspaceStyle.muted) }
                        ForEach(headings) { heading in
                            Button {
                                showingOutline = false
                                headingTarget = heading.id
                            } label: {
                                Text(heading.text).padding(.leading, CGFloat(heading.level - 1) * 12)
                                    .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                                    .contentShape(Rectangle())
                            }.buttonStyle(.plain)
                        }
                    }.navigatorPanel().padding(16)
                }
                .workspaceSurface()
                .navigationTitle("Table of contents")
                .toolbar { Button("Done") { showingOutline = false } }
            }.presentationDetents([.medium, .large])
        }
        .fileExporter(isPresented: $exporting, document: MarkdownFile(text: content?.markdown ?? ""),
                      contentType: UTType(filenameExtension: "md") ?? .plainText,
                      defaultFilename: content?.title ?? page.title) { result in
            if case .failure(let error) = result { actionError = error.localizedDescription }
        }
        .confirmationDialog(content?.archived == true ? "Restore page?" : "Archive page?",
                            isPresented: $confirmingArchive, titleVisibility: .visible) {
            Button(content?.archived == true ? "Restore" : "Archive") { Task { await changeArchive() } }
        }
        .safeAreaInset(edge: .bottom) {
            if let message = editing ? error : (showingDetails ? nil : actionError) {
                Text(message).font(.footnote).foregroundStyle(.red).padding()
                    .frame(maxWidth: .infinity).background(WorkspaceStyle.panel)
            }
        }
        .onChange(of: draft) { _, _ in scheduleAutosave() }
        .onDisappear { autosaveTask?.cancel() }
        .confirmationDialog("Discard your unsaved changes?", isPresented: $confirmDiscard, titleVisibility: .visible) {
            Button("Discard changes", role: .destructive) { editing = false; error = nil }
            Button("Keep editing", role: .cancel) { scheduleAutosave() }
        }
        .task { await reloadPage() }
    }

    private var autosaveEnabled: Bool {
        guard let key = model.preferenceAccount else { return true }
        return (UserDefaults.standard.object(forKey: key) as? Bool) ?? true
    }

    private func editorURL(api: API) -> URL? {
        guard let id = UUID(uuidString: page.id),
              var components = URLComponents(url: api.baseURL, resolvingAgainstBaseURL: false) else { return nil }
        components.path = "/ios/editor/\(id.uuidString.lowercased())"
        components.queryItems = [
            URLQueryItem(name: "theme", value: appearance.lowercased()),
            URLQueryItem(name: "autosave", value: autosaveEnabled ? "true" : "false")
        ]
        return components.url
    }

    private func reloadPage() async {
        guard let api = model.api else { return }
        do {
            content = try await api.request("/api/v1/pages/\(page.id)")
            error = nil
        } catch {
            if content == nil { self.error = error.localizedDescription }
            else { actionError = error.localizedDescription }
        }
    }

    @ViewBuilder
    private func pageActions(_ content: Page) -> some View {
        if content.access != "view" && !content.archived {
            Button("Edit page", systemImage: "pencil") { showingRichEditor = true }
            .labelStyle(.iconOnly)
            .frame(width: 44, height: 44)
            .overlay { RoundedRectangle(cornerRadius: 8).strokeBorder(WorkspaceStyle.border) }
            .disabled(saving)
        }
        Menu("Page actions", systemImage: "ellipsis") {
            Button("Table of contents", systemImage: "list.bullet") {
                headingTarget = nil
                showingOutline = true
            }
            if content.access != "view" && !content.archived {
                Button("Edit Markdown source", systemImage: "chevron.left.forwardslash.chevron.right") {
                    draft = content.markdown
                    error = nil
                    editing = true
                }
            }
            Button("Download Markdown", systemImage: "square.and.arrow.down") { exporting = true }
            if content.access == "owner" {
                if !content.archived {
                    Button("Rename or move", systemImage: "square.and.pencil") {
                        newTitle = content.title
                        newFolder = content.folder_id
                        actionError = nil
                        showingDetails = true
                    }
                }
                Button(content.archived ? "Restore" : "Archive",
                       systemImage: content.archived ? "arrow.uturn.backward" : "archivebox") {
                    confirmingArchive = true
                }
            }
        }
        .labelStyle(.iconOnly)
        .frame(width: 44, height: 44)
        .overlay { RoundedRectangle(cornerRadius: 8).strokeBorder(WorkspaceStyle.border) }
        .disabled(saving)
    }

    private func scheduleAutosave() {
        autosaveTask?.cancel()
        guard editing, error == nil, autosaveEnabled else { return }
        autosaveTask = Task {
            do { try await Task.sleep(for: .seconds(2)) } catch { return }
            guard !Task.isCancelled else { return }
            Task { await save(close: false) }
        }
    }

    private func updateDetails() async {
        guard !saving, let api = model.api, let content, content.access == "owner", !content.archived else { return }
        saving = true
        actionError = nil
        defer { saving = false }
        do {
            let update = PageUpdate(title: newTitle, markdown: content.markdown, folder_id: newFolder,
                                    revision: content.revision)
            let body = try JSONEncoder().encode(update)
            self.content = try await api.request("/api/v1/pages/\(page.id)", method: "PUT", body: body)
            showingDetails = false
            await model.refresh()
            actionError = model.error
        } catch { showActionError(error) }
    }

    private struct ArchiveUpdate: Encodable {
        let archived: Bool
        let revision: Int32
    }

    private func changeArchive() async {
        guard !saving, let api = model.api, let content, content.access == "owner" else { return }
        saving = true
        actionError = nil
        defer { saving = false }
        do {
            let body = try JSONEncoder().encode(ArchiveUpdate(archived: !content.archived, revision: content.revision))
            self.content = try await api.request("/api/v1/pages/\(page.id)/archive", method: "PUT", body: body)
            await model.refresh()
            dismiss()
        } catch { showActionError(error) }
    }

    private func showActionError(_ error: Error) {
        if (error as? APIError)?.status == 409 {
            actionError = "This page changed elsewhere. Reopen it before trying again."
        } else {
            actionError = error.localizedDescription
        }
    }

    private struct SlashCommand: Identifiable {
        let name: String
        let source: String
        var id: String { name }
    }
    private var slashCommands: [SlashCommand] {
        ["Callout", "Info", "Warning", "Alert", "Success"].map {
            SlashCommand(name: $0, source: ":::\($0.lowercased())\n\n:::")
        } + ["YouTube", "Encounter", "Jellyfin", "D&D Beyond"].map {
            let directive = $0 == "D&D Beyond" ? "dndbeyond" : $0.lowercased()
            return SlashCommand(name: $0, source: "::\(directive)")
        }
    }
    private var slashQuery: String? {
        let text = draft as NSString
        guard selection.length == 0, selection.location <= text.length else { return nil }
        let remainder = text.substring(from: selection.location)
        let suffix = remainder.components(separatedBy: "\n").first ?? ""
        guard suffix.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return nil }
        let prefix = text.substring(to: selection.location) as NSString
        let line = prefix.substring(from: prefix.lineRange(for: NSRange(location: prefix.length, length: 0)).location)
        guard line.hasPrefix("/"), !line.dropFirst().contains(where: { $0.isWhitespace }) else { return nil }
        return String(line.dropFirst()).lowercased()
    }
    private var slashRange: NSRange {
        let prefix = (draft as NSString).substring(to: selection.location) as NSString
        return prefix.lineRange(for: NSRange(location: prefix.length, length: 0))
    }

    private func save(close: Bool) async {
        guard !saving, let api = model.api, let content else { return }
        if draft == content.markdown { if close { editing = false }; return }
        saving = true
        error = nil
        defer { saving = false }
        do {
            let update = PageUpdate(title: content.title, markdown: draft, folder_id: content.folder_id, revision: content.revision)
            let body = try JSONEncoder().encode(update)
            let saved: Page = try await api.request("/api/v1/pages/\(page.id)", method: "PUT", body: body)
            self.content = saved
            if close { editing = false }
        } catch {
            if (error as? APIError)?.status == 409 {
                self.error = "This page changed elsewhere. Your draft is still here; copy it before reopening the page to compare changes."
            } else {
                self.error = "Could not save: \(error.localizedDescription) Your draft is still here."
            }
        }
    }
}

private struct MarkdownFile: FileDocument {
    static var readableContentTypes: [UTType] { [UTType(filenameExtension: "md") ?? .plainText] }
    let text: String

    init(text: String) { self.text = text }

    init(configuration: ReadConfiguration) throws {
        guard let data = configuration.file.regularFileContents, let text = String(data: data, encoding: .utf8) else {
            throw CocoaError(.fileReadCorruptFile)
        }
        self.text = text
    }

    func fileWrapper(configuration: WriteConfiguration) throws -> FileWrapper {
        FileWrapper(regularFileWithContents: Data(text.utf8))
    }
}

private struct SlashInsertion {
    let range: NSRange
    let text: String
}

private struct MarkdownSourceEditor: UIViewRepresentable {
    @Binding var text: String
    @Binding var selection: NSRange
    @Binding var insertion: SlashInsertion?
    let editable: Bool

    func makeCoordinator() -> Coordinator { Coordinator(self) }
    func makeUIView(context: Context) -> UITextView {
        let view = UITextView()
        view.delegate = context.coordinator
        view.font = .monospacedSystemFont(ofSize: 17, weight: .regular)
        view.adjustsFontForContentSizeCategory = true
        view.autocorrectionType = .no
        view.backgroundColor = .clear
        view.text = text
        return view
    }
    func updateUIView(_ view: UITextView, context: Context) {
        context.coordinator.parent = self
        view.isEditable = editable
        if view.text != text { view.text = text }
        if let insertion, NSMaxRange(insertion.range) <= (view.text as NSString).length {
            view.selectedRange = insertion.range
            view.insertText(insertion.text)
            if insertion.text.hasPrefix(":::"), insertion.text.hasSuffix("\n:::") {
                view.selectedRange = NSRange(location: insertion.range.location + (insertion.text as NSString).length - 4, length: 0)
            }
            let updated = view.text ?? ""
            let selected = view.selectedRange
            DispatchQueue.main.async {
                text = updated
                selection = selected
                self.insertion = nil
            }
        }
    }
    final class Coordinator: NSObject, UITextViewDelegate {
        var parent: MarkdownSourceEditor
        init(_ parent: MarkdownSourceEditor) { self.parent = parent }
        func textViewDidChange(_ view: UITextView) { parent.text = view.text; parent.selection = view.selectedRange }
        func textViewDidChangeSelection(_ view: UITextView) { parent.selection = view.selectedRange }
    }
}

// Preview is derived from source and never changes the saved Markdown.
private struct MarkdownPreview: View {
    let markdown: String
    private struct Block: Identifiable {
        enum Kind { case paragraph, heading(Int), code, quote, list, callout(String), beyond, rule }
        let id: Int
        let text: String
        let kind: Kind
    }

    struct Heading: Identifiable {
        let id: Int
        let level: Int
        let text: String
    }

    var headings: [Heading] {
        blocks.compactMap { block in
            guard case .heading(let level) = block.kind else { return nil }
            return Heading(id: block.id, level: level, text: block.text)
        }
    }

    private var blocks: [Block] {
        let lines = markdown.components(separatedBy: "\n")
        let variants = ["callout", "info", "warning", "alert", "success"]
        var result: [Block] = []
        var paragraph: [String] = []
        var index = 0
        func append(_ text: String, _ kind: Block.Kind) {
            result.append(Block(id: result.count, text: text, kind: kind))
        }
        func flush() {
            if !paragraph.isEmpty { append(paragraph.joined(separator: "\n"), .paragraph); paragraph = [] }
        }
        while index < lines.count {
            let line = lines[index]
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if trimmed.hasPrefix("```") || trimmed.hasPrefix("~~~") {
                flush()
                let marker = String(trimmed.prefix(3))
                index += 1
                var code: [String] = []
                while index < lines.count && !lines[index].trimmingCharacters(in: .whitespaces).hasPrefix(marker) {
                    code.append(lines[index]); index += 1
                }
                append(code.joined(separator: "\n"), .code)
                if index < lines.count { index += 1 }
                continue
            }
            if trimmed.hasPrefix(":::"), variants.contains(String(trimmed.dropFirst(3))),
               let end = lines[(index + 1)...].firstIndex(where: { $0.trimmingCharacters(in: .whitespaces) == ":::" }) {
                flush()
                append(lines[(index + 1)..<end].joined(separator: "\n"), .callout(String(trimmed.dropFirst(3))))
                index = end + 1; continue
            }
            if trimmed.isEmpty { flush(); index += 1; continue }
            let hashes = trimmed.prefix(while: { $0 == "#" }).count
            if (1...6).contains(hashes), trimmed.dropFirst(hashes).first == " " {
                flush(); append(String(trimmed.dropFirst(hashes + 1)), .heading(hashes))
            } else if trimmed == "::dndbeyond" || trimmed.hasPrefix("::dndbeyond{") {
                flush(); append(trimmed, .beyond)
            } else if trimmed == "---" || trimmed == "***" || trimmed == "___" {
                flush(); append("", .rule)
            } else if trimmed.hasPrefix("> ") {
                flush(); append(String(trimmed.dropFirst(2)), .quote)
            } else if trimmed.hasPrefix("- ") || trimmed.hasPrefix("* ") || trimmed.hasPrefix("+ ") {
                flush(); append("• " + trimmed.dropFirst(2), .list)
            } else { paragraph.append(line) }
            index += 1
        }
        flush()
        return result
    }

    var body: some View {
        if markdown.isEmpty { Text("This page is empty.").foregroundStyle(.secondary) }
        else {
            VStack(alignment: .leading, spacing: 10) {
                ForEach(blocks) { block in
                    switch block.kind {
                    case .heading(let level):
                        formatted(block.text)
                            .font(.system(level == 1 ? .largeTitle : level == 2 ? .title : .title3, design: .serif))
                            .padding(.top, 12).accessibilityAddTraits(.isHeader).id(block.id)
                    case .code:
                        ScrollView(.horizontal) { Text(block.text).font(.system(.body, design: .monospaced)).textSelection(.enabled) }
                            .padding().frame(maxWidth: .infinity, alignment: .leading)
                            .background(.quaternary, in: RoundedRectangle(cornerRadius: 8))
                    case .quote:
                        formatted(block.text).foregroundStyle(.secondary).padding(.leading, 12)
                            .overlay(alignment: .leading) { Rectangle().fill(.secondary).frame(width: 3) }
                    case .callout(let variant):
                        let accent = calloutColor(variant)
                        MarkdownPreview(markdown: block.text)
                            .padding(12)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(accent.opacity(0.14))
                            .overlay(alignment: .leading) { Rectangle().fill(accent).frame(width: 3) }
                            .clipShape(.rect(cornerRadius: 5))
                            .accessibilityElement(children: .contain)
                            .accessibilityLabel(variant.capitalized)
                    case .beyond:
                        BeyondSnapshotPreview(directive: block.text).id(block.text)
                    case .rule: Divider()
                    case .list, .paragraph: formatted(block.text)
                    }
                }
            }.textSelection(.enabled)
        }
    }

    private func calloutColor(_ variant: String) -> Color {
        switch variant {
        case "info": .blue
        case "warning": .orange
        case "alert": .red
        case "success": .green
        default: WorkspaceStyle.muted
        }
    }

    private func formatted(_ source: String) -> Text {
        Text((try? AttributedString(markdown: source, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace))) ?? AttributedString(source))
    }
}
