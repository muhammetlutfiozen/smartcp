import Foundation

/// APIError carries the machine code the server sends so a screen can react to
/// the reason, not just the message.
struct APIError: LocalizedError {
    let status: Int
    let code: String
    let message: String

    var errorDescription: String? { message }

    static func network(_ underlying: Error) -> APIError {
        APIError(status: 0, code: "network",
                 message: "Sunucuya ulaşılamadı: \(underlying.localizedDescription)")
    }

    static let notConfigured = APIError(
        status: 0, code: "not_configured",
        message: "Önce site adresi ve giriş bilgilerini girin.")
}

/// Envelope is the wrapper every Smart CP response uses.
private struct Envelope<T: Decodable>: Decodable {
    let data: T?
    let message: String?
}

private struct ErrorEnvelope: Decodable {
    struct Body: Decodable {
        let code: String
        let message: String
    }
    let error: Body
}

/// Credentials is everything the app needs to reach one installation. The
/// mobile login mirrors WHMCS's: a site address plus either a staff password or
/// a machine API token issued from Ayarlar → API anahtarları.
struct Credentials {
    var siteURL: String
    var username: String
    var accessToken: String?
    var refreshToken: String?
    /// apiIdentifier/apiSecret are set when signing in with an API token.
    var apiIdentifier: String?
    var apiSecret: String?

    var usesAPIToken: Bool { apiIdentifier?.isEmpty == false }
}

/// APIClient talks to one Smart CP installation. It is deliberately small: one
/// request builder, one decoder and the two authentication styles the server
/// accepts.
actor APIClient {
    private let session: URLSession
    private var credentials: Credentials?

    init() {
        let config = URLSessionConfiguration.default
        config.timeoutIntervalForRequest = 30
        config.waitsForConnectivity = true
        session = URLSession(configuration: config)
    }

    func update(_ credentials: Credentials?) {
        self.credentials = credentials
    }

    /// baseURL normalises what the operator typed: a bare host, a trailing
    /// slash or a full https:// address all resolve to the same API root.
    static func baseURL(from raw: String) -> URL? {
        var text = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { return nil }
        if !text.lowercased().hasPrefix("http://"), !text.lowercased().hasPrefix("https://") {
            text = "https://" + text
        }
        while text.hasSuffix("/") { text.removeLast() }
        // Tolerate someone pasting a panel URL rather than the site root.
        for suffix in ["/admin", "/panel", "/api/v1"] where text.lowercased().hasSuffix(suffix) {
            text.removeLast(suffix.count)
        }
        return URL(string: text + "/api/v1")
    }

    // MARK: - Requests

    func get<T: Decodable>(_ path: String, query: [String: String] = [:], as type: T.Type) async throws -> T {
        try await send(path, method: "GET", query: query, body: Optional<Int>.none, as: type)
    }

    @discardableResult
    func post<T: Decodable, B: Encodable>(
        _ path: String, body: B, as type: T.Type
    ) async throws -> T {
        try await send(path, method: "POST", query: [:], body: body, as: type)
    }

    /// login exchanges a staff password for a session. Returns the tokens so
    /// the caller can persist them.
    func login(siteURL: String, username: String, password: String) async throws -> LoginResult {
        guard let base = APIClient.baseURL(from: siteURL) else {
            throw APIError(status: 0, code: "bad_url", message: "Site adresi geçersiz.")
        }
        credentials = Credentials(siteURL: siteURL, username: username)

        var request = URLRequest(url: base.appendingPathComponent("auth/admin/login"))
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONEncoder().encode(
            ["email": username, "password": password])

        return try await perform(request, as: LoginResult.self)
    }

    /// verifyAPIToken confirms a machine credential can reach the admin API.
    func verifyAPIToken(siteURL: String, identifier: String, secret: String) async throws -> Actor {
        guard let base = APIClient.baseURL(from: siteURL) else {
            throw APIError(status: 0, code: "bad_url", message: "Site adresi geçersiz.")
        }
        var request = URLRequest(url: base.appendingPathComponent("me"))
        request.setValue(identifier, forHTTPHeaderField: "X-API-Identifier")
        request.setValue(secret, forHTTPHeaderField: "X-API-Secret")

        let me = try await perform(request, as: MeResponse.self)
        return me.actor
    }

    // MARK: - Internals

    private func send<T: Decodable, B: Encodable>(
        _ path: String, method: String, query: [String: String], body: B?, as type: T.Type
    ) async throws -> T {
        guard let credentials, let base = APIClient.baseURL(from: credentials.siteURL) else {
            throw APIError.notConfigured
        }

        var components = URLComponents(
            url: base.appendingPathComponent(path), resolvingAgainstBaseURL: false)!
        if !query.isEmpty {
            components.queryItems = query.map { URLQueryItem(name: $0.key, value: $0.value) }
        }

        var request = URLRequest(url: components.url!)
        request.httpMethod = method
        if let body {
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
            request.httpBody = try JSONEncoder().encode(body)
        }

        if credentials.usesAPIToken {
            request.setValue(credentials.apiIdentifier, forHTTPHeaderField: "X-API-Identifier")
            request.setValue(credentials.apiSecret, forHTTPHeaderField: "X-API-Secret")
        } else if let token = credentials.accessToken {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }

        do {
            return try await perform(request, as: type)
        } catch let error as APIError where error.status == 401 && !credentials.usesAPIToken {
            // A session token lives 30 minutes; refresh once and retry so the
            // operator is not thrown back to the login screen mid-task.
            guard try await refresh() else { throw error }
            return try await send(path, method: method, query: query, body: body, as: type)
        }
    }

    private func refresh() async throws -> Bool {
        guard let credentials, let refreshToken = credentials.refreshToken,
              let base = APIClient.baseURL(from: credentials.siteURL) else { return false }

        var request = URLRequest(url: base.appendingPathComponent("auth/refresh"))
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONEncoder().encode(["refresh_token": refreshToken])

        guard let result = try? await perform(request, as: LoginResult.self) else { return false }
        self.credentials?.accessToken = result.accessToken
        self.credentials?.refreshToken = result.refreshToken
        await MainActor.run { SessionStore.persist(tokens: result) }
        return true
    }

    private func perform<T: Decodable>(_ request: URLRequest, as type: T.Type) async throws -> T {
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await session.data(for: request)
        } catch {
            throw APIError.network(error)
        }

        let status = (response as? HTTPURLResponse)?.statusCode ?? 0
        guard (200..<300).contains(status) else {
            if let body = try? JSONDecoder().decode(ErrorEnvelope.self, from: data) {
                throw APIError(status: status, code: body.error.code, message: body.error.message)
            }
            throw APIError(status: status, code: "http_\(status)",
                           message: "Sunucu \(status) yanıtı döndürdü.")
        }

        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        guard let envelope = try? decoder.decode(Envelope<T>.self, from: data),
              let payload = envelope.data else {
            throw APIError(status: status, code: "decode",
                           message: "Sunucu yanıtı okunamadı.")
        }
        return payload
    }
}
