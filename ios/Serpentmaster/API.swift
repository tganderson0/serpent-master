import Foundation
import Security

struct Folder: Decodable, Identifiable {
    let id: String
    let parent_id: String?
    let name: String
    let archived: Bool
    let sort_order: Int64?
}
struct PageSummary: Decodable, Identifiable {
    let id: String
    let folder_id: String?
    let title: String
    let sort_order: Int64?
}
struct SharedItem: Decodable, Identifiable {
    let id: String
    let parent_id: String?
    let label: String
    let is_folder: Bool
    let can_edit: Bool
    let owner_name: String
}
struct Workspace: Decodable {
    let folders: [Folder]
    let pages: [PageSummary]
    let shared_items: [SharedItem]
    let archived_pages: [PageSummary]

    func folderPath(_ id: String?) -> String {
        var names: [String] = []
        var seen: Set<String> = []
        var current = id
        while let folderID = current, seen.insert(folderID).inserted,
              let folder = folders.first(where: { $0.id == folderID }) {
            names.append(folder.name)
            current = folder.parent_id
        }
        return names.isEmpty ? "Workspace" : names.reversed().joined(separator: " / ")
    }
}
struct Page: Decodable {
    let title: String
    let markdown: String
    let folder_id: String?
    let revision: Int32
    let archived: Bool
    let access: String
}

struct PageUpdate: Encodable {
    let title: String
    let markdown: String
    let folder_id: String?
    let revision: Int32

    private enum CodingKeys: String, CodingKey { case title, markdown, folder_id, revision }

    func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(title, forKey: .title)
        try container.encode(markdown, forKey: .markdown)
        try container.encode(folder_id, forKey: .folder_id)
        try container.encode(revision, forKey: .revision)
    }
}
struct User: Decodable {
    let username: String
    let must_change_password: Bool
}

struct APIError: LocalizedError {
    let message: String
    var status: Int? = nil
    var errorDescription: String? { message }
}

// Store one active server and its session together, protected by the device Keychain.
struct SavedSession: Codable {
    let server: String
    let cookieName: String
    let cookieValue: String
}

enum SessionStore {
    private static let service = "com.serpentsoftheeast.serpentmaster.ios.session"
    private static let account = "active"
    private static var query: [String: Any] {
        [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service,
         kSecAttrAccount as String: account]
    }

    static func load() throws -> SavedSession? {
        var item = query
        item[kSecReturnData as String] = true
        item[kSecMatchLimit as String] = kSecMatchLimitOne
        var result: CFTypeRef?
        let status = SecItemCopyMatching(item as CFDictionary, &result)
        if status == errSecItemNotFound { return nil }
        guard status == errSecSuccess, let data = result as? Data else {
            throw APIError(message: "Could not read the saved session from Keychain (\(status)).")
        }
        return try JSONDecoder().decode(SavedSession.self, from: data)
    }

    static func save(_ session: SavedSession) throws {
        let data = try JSONEncoder().encode(session)
        let status = SecItemUpdate(query as CFDictionary, [kSecValueData as String: data] as CFDictionary)
        if status == errSecItemNotFound {
            var item = query
            item[kSecValueData as String] = data
            item[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
            let addStatus = SecItemAdd(item as CFDictionary, nil)
            guard addStatus == errSecSuccess else { throw APIError(message: "Could not save the session in Keychain (\(addStatus)).") }
        } else if status != errSecSuccess {
            throw APIError(message: "Could not save the session in Keychain (\(status)).")
        }
    }

    static func delete() throws {
        let status = SecItemDelete(query as CFDictionary)
        guard status == errSecSuccess || status == errSecItemNotFound else {
            throw APIError(message: "Could not remove the saved session from Keychain (\(status)).")
        }
    }
}

// Do not forward credentials or session cookies through redirects.
private final class RedirectGuard: NSObject, URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask,
                    willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest,
                    completionHandler: @escaping (URLRequest?) -> Void) {
        completionHandler(nil)
    }
}

final class API {
    let baseURL: URL
    private let session: URLSession
    private var cookieName: String?
    private var cookieValue: String?

    init(server: String, saved: SavedSession? = nil) throws {
        let input = server.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let components = URLComponents(string: input),
              let scheme = components.scheme?.lowercased(),
              let host = components.host?.lowercased(), !host.isEmpty,
              components.user == nil, components.password == nil,
              components.query == nil, components.fragment == nil,
              components.path.isEmpty || components.path == "/",
              scheme == "https" || (scheme == "http" && ["localhost", "127.0.0.1", "::1", "[::1]"].contains(host)),
              let url = components.url else {
            throw APIError(message: "Enter a server origin using HTTPS, such as https://example.com. HTTP is supported only for localhost.")
        }
        baseURL = url
        cookieName = saved?.cookieName
        cookieValue = saved?.cookieValue
        let config = URLSessionConfiguration.ephemeral
        config.httpShouldSetCookies = false
        config.httpCookieStorage = nil
        session = URLSession(configuration: config, delegate: RedirectGuard(), delegateQueue: nil)
    }

    private func send(_ path: String, method: String = "GET", body: Data? = nil) async throws -> Data {
        guard let url = URL(string: path, relativeTo: baseURL)?.absoluteURL else {
            throw APIError(message: "Invalid server URL.")
        }
        var request = URLRequest(url: url)
        request.httpMethod = method
        request.httpBody = body
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        if body != nil { request.setValue("application/json", forHTTPHeaderField: "Content-Type") }
        if let name = cookieName, let value = cookieValue {
            request.setValue("\(name)=\(value)", forHTTPHeaderField: "Cookie")
        }
        let (data, response) = try await session.data(for: request)
        guard let response = response as? HTTPURLResponse else { throw APIError(message: "Invalid server response.") }
        guard (200..<300).contains(response.statusCode) else {
            if response.statusCode == 401 { throw APIError(message: "Sign-in failed or your session has expired.", status: 401) }
            throw APIError(message: "The server returned HTTP \(response.statusCode).", status: response.statusCode)
        }
        if path != "/api/v1/auth/logout" {
            let headers = response.allHeaderFields.reduce(into: [String: String]()) { result, pair in
                if let key = pair.key as? String, let value = pair.value as? String { result[key] = value }
            }
            let expectedName = baseURL.scheme?.lowercased() == "https" ? "__Host-serpentmaster_session" : "serpentmaster_session"
            if let cookie = HTTPCookie.cookies(withResponseHeaderFields: headers, for: url).first(where: { $0.name == expectedName && !$0.value.isEmpty }),
               cookie.name != cookieName || cookie.value != cookieValue {
                let saved = SavedSession(server: baseURL.absoluteString, cookieName: cookie.name, cookieValue: cookie.value)
                try SessionStore.save(saved)
                cookieName = cookie.name
                cookieValue = cookie.value
            }
        }
        return data
    }

    func editorCookie() -> HTTPCookie? {
        guard let cookieName, let cookieValue else { return nil }
        let secure = baseURL.scheme?.lowercased() == "https" ? "; Secure" : ""
        return HTTPCookie.cookies(withResponseHeaderFields: [
            "Set-Cookie": "\(cookieName)=\(cookieValue); Path=/; HttpOnly; SameSite=Lax\(secure)"
        ], for: baseURL).first
    }

    func request<T: Decodable>(_ path: String, method: String = "GET", body: Data? = nil) async throws -> T {
        let data = try await send(path, method: method, body: body)
        do { return try JSONDecoder().decode(T.self, from: data) }
        catch { throw APIError(message: "Could not read the server response.") }
    }

    func login(username: String, password: String) async throws -> User {
        let body = try JSONEncoder().encode(["username": username, "password": password])
        let user: User = try await request("/api/v1/auth/login", method: "POST", body: body)
        guard cookieValue != nil else { throw APIError(message: "The server did not provide a session cookie.") }
        return user
    }

    func logout() async throws {
        _ = try await send("/api/v1/auth/logout", method: "POST")
        try SessionStore.delete()
        cookieName = nil
        cookieValue = nil
    }
}
