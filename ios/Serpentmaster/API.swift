import Foundation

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
struct Workspace: Decodable {
    let folders: [Folder]
    let pages: [PageSummary]
}
struct Page: Decodable {
    let title: String
    let markdown: String
}
struct User: Decodable {
    let username: String
    let must_change_password: Bool
}

struct APIError: LocalizedError {
    let message: String
    var errorDescription: String? { message }
}

final class API {
    let baseURL: URL
    // An isolated in-memory cookie jar prevents sessions from being mixed between servers.
    private let session: URLSession

    init(server: String) throws {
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
        let config = URLSessionConfiguration.ephemeral
        config.httpCookieAcceptPolicy = .always
        config.httpShouldSetCookies = true
        session = URLSession(configuration: config)
    }

    func request<T: Decodable>(_ path: String, method: String = "GET", body: Data? = nil) async throws -> T {
        guard let url = URL(string: path, relativeTo: baseURL)?.absoluteURL else {
            throw APIError(message: "Invalid server URL.")
        }
        var request = URLRequest(url: url)
        request.httpMethod = method
        request.httpBody = body
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        if body != nil { request.setValue("application/json", forHTTPHeaderField: "Content-Type") }
        let (data, response) = try await session.data(for: request)
        guard let response = response as? HTTPURLResponse else { throw APIError(message: "Invalid server response.") }
        guard (200..<300).contains(response.statusCode) else {
            if response.statusCode == 401 { throw APIError(message: "Sign-in failed or your session has expired.") }
            throw APIError(message: "The server returned HTTP \(response.statusCode).")
        }
        do { return try JSONDecoder().decode(T.self, from: data) }
        catch { throw APIError(message: "Could not read the server response.") }
    }

    func login(username: String, password: String) async throws -> User {
        let body = try JSONEncoder().encode(["username": username, "password": password])
        return try await request("/api/v1/auth/login", method: "POST", body: body)
    }
}
