import SwiftUI
import UIKit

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
    @State private var creating: CreateKind?
    @State private var name = ""
    @State private var creatingRequest = false
    @State private var createError: String?

    enum CreateKind: String, Identifiable {
        case page = "Page", folder = "Folder"
        var id: String { rawValue }
    }

    var body: some View {
        List {
            if let error = model.error { Text(error).foregroundStyle(.red) }
            if model.user?.must_change_password == true {
                Text("Your password must be changed. Use the web app to update it.").foregroundStyle(.secondary)
            }
            if let workspace = model.workspace {
                if folderID == nil {
                    NavigationLink { SharedContents(parentID: nil).navigationTitle("Shared with me") } label: {
                        Label("Shared with me", systemImage: "person.2")
                    }
                    NavigationLink { ArchiveContents().navigationTitle("Archive") } label: {
                        Label("Archive", systemImage: "archivebox")
                    }
                }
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
        }
        .refreshable { await model.refresh() }
        .toolbar {
            ToolbarItem(placement: .secondaryAction) {
                Menu("Create", systemImage: "plus") {
                    Button("New page", systemImage: "doc.badge.plus") { name = ""; createError = nil; creating = .page }
                    Button("New folder", systemImage: "folder.badge.plus") { name = ""; createError = nil; creating = .folder }
                }
            }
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
        List {
            let items = (model.workspace?.shared_items ?? []).filter { $0.parent_id == parentID }
            if items.isEmpty { Text("No shared items.").foregroundStyle(.secondary) }
            ForEach(items) { item in
                if item.is_folder {
                    NavigationLink { SharedContents(parentID: item.id).navigationTitle(item.label) } label: {
                        Label(item.label, systemImage: "folder")
                    }
                } else {
                    NavigationLink {
                        PageView(page: PageSummary(id: item.id, folder_id: nil, title: item.label, sort_order: nil))
                    } label: {
                        VStack(alignment: .leading) {
                            Label(item.label, systemImage: "doc.text")
                            Text("Shared by \(item.owner_name) · \(item.can_edit ? "Can edit" : "View only")")
                                .font(.caption).foregroundStyle(.secondary)
                        }
                    }
                }
            }
        }.refreshable { await model.refresh() }
    }
}

struct ArchiveContents: View {
    @EnvironmentObject private var model: AppModel
    var body: some View {
        List {
            let pages = model.workspace?.archived_pages ?? []
            if pages.isEmpty { Text("No archived pages.").foregroundStyle(.secondary) }
            ForEach(pages) { page in
                NavigationLink { PageView(page: page) } label: { Label(page.title, systemImage: "doc.text") }
            }
        }.refreshable { await model.refresh() }
    }
}

struct PageView: View {
    @EnvironmentObject private var model: AppModel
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
                                            insertion = SlashInsertion(range: queryRange(query), text: command.source)
                                        }.buttonStyle(.bordered)
                                    }
                                }.padding(8)
                            }.background(.bar)
                        }
                    }
                } else {
                    ScrollView {
                        MarkdownPreview(markdown: content.markdown)
                            .frame(maxWidth: .infinity, alignment: .leading).padding()
                    }
                }
            } else if let error {
                ContentUnavailableView("Could not open page", systemImage: "exclamationmark.triangle", description: Text(error))
            } else { ProgressView() }
        }
        .navigationTitle(content?.title ?? page.title)
        .navigationBarTitleDisplayMode(.inline)
        .navigationBarBackButtonHidden(editing)
        .toolbar {
            if let content, content.access != "view" {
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
                } else {
                    ToolbarItem(placement: .primaryAction) {
                        Button("Edit", systemImage: "pencil") {
                            draft = content.markdown
                            error = nil
                            editing = true
                        }
                    }
                }
            }
        }
        .safeAreaInset(edge: .bottom) {
            if editing, let error {
                Text(error).font(.footnote).foregroundStyle(.red).padding().frame(maxWidth: .infinity).background(.bar)
            }
        }
        .onChange(of: draft) { _, _ in
            guard editing, error == nil else { return }
            autosaveTask?.cancel()
            autosaveTask = Task {
                do { try await Task.sleep(for: .seconds(2)) } catch { return }
                guard !Task.isCancelled else { return }
                Task { await save(close: false) }
            }
        }
        .onDisappear { autosaveTask?.cancel() }
        .confirmationDialog("Discard your unsaved changes?", isPresented: $confirmDiscard, titleVisibility: .visible) {
            Button("Discard changes", role: .destructive) { editing = false; error = nil }
            Button("Keep editing", role: .cancel) { }
        }
        .task {
            guard let api = model.api else { return }
            do { content = try await api.request("/api/v1/pages/\(page.id)") }
            catch { self.error = error.localizedDescription }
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
    private func queryRange(_ query: String) -> NSRange {
        NSRange(location: selection.location - (query as NSString).length - 1, length: (query as NSString).length + 1)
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
        enum Kind { case paragraph, heading(Int), code, quote, list, callout(String), rule }
        let id: Int
        let text: String
        let kind: Kind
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
                        formatted(block.text).font(level == 1 ? .largeTitle : level == 2 ? .title : .title3).bold()
                    case .code:
                        ScrollView(.horizontal) { Text(block.text).font(.system(.body, design: .monospaced)).textSelection(.enabled) }
                            .padding().frame(maxWidth: .infinity, alignment: .leading)
                            .background(.quaternary, in: RoundedRectangle(cornerRadius: 8))
                    case .quote:
                        formatted(block.text).foregroundStyle(.secondary).padding(.leading, 12)
                            .overlay(alignment: .leading) { Rectangle().fill(.secondary).frame(width: 3) }
                    case .callout(let variant):
                        VStack(alignment: .leading, spacing: 6) {
                            Label(variant.capitalized, systemImage: variant == "warning" || variant == "alert" ? "exclamationmark.triangle" : "info.circle").font(.headline)
                            MarkdownPreview(markdown: block.text)
                        }.padding().frame(maxWidth: .infinity, alignment: .leading)
                            .background(Color.accentColor.opacity(0.1), in: RoundedRectangle(cornerRadius: 10))
                    case .rule: Divider()
                    case .list, .paragraph: formatted(block.text)
                    }
                }
            }.textSelection(.enabled)
        }
    }

    private func formatted(_ source: String) -> Text {
        Text((try? AttributedString(markdown: source, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace))) ?? AttributedString(source))
    }
}
