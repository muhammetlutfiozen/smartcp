import Combine
import Foundation
import SwiftUI

/// SessionStore is the persistence side of a sign-in: the site address and
/// username are ordinary preferences, the tokens and API secret are not.
enum SessionStore {
    private static let siteKey = "smartcp.site_url"
    private static let userKey = "smartcp.username"
    private static let identifierKey = "smartcp.api_identifier"

    static func load() -> Credentials? {
        let defaults = UserDefaults.standard
        guard let site = defaults.string(forKey: siteKey), !site.isEmpty else { return nil }

        let credentials = Credentials(
            siteURL: site,
            username: defaults.string(forKey: userKey) ?? "",
            accessToken: Keychain.get("access_token"),
            refreshToken: Keychain.get("refresh_token"),
            apiIdentifier: defaults.string(forKey: identifierKey),
            apiSecret: Keychain.get("api_secret"))

        // Without either credential style there is no usable session.
        guard credentials.accessToken != nil || credentials.usesAPIToken else { return nil }
        return credentials
    }

    static func save(_ credentials: Credentials) {
        let defaults = UserDefaults.standard
        defaults.set(credentials.siteURL, forKey: siteKey)
        defaults.set(credentials.username, forKey: userKey)
        defaults.set(credentials.apiIdentifier, forKey: identifierKey)

        Keychain.set(credentials.accessToken, for: "access_token")
        Keychain.set(credentials.refreshToken, for: "refresh_token")
        Keychain.set(credentials.apiSecret, for: "api_secret")
    }

    static func persist(tokens: LoginResult) {
        Keychain.set(tokens.accessToken, for: "access_token")
        Keychain.set(tokens.refreshToken, for: "refresh_token")
    }

    static func clear() {
        let defaults = UserDefaults.standard
        defaults.removeObject(forKey: siteKey)
        defaults.removeObject(forKey: userKey)
        defaults.removeObject(forKey: identifierKey)
        for key in ["access_token", "refresh_token", "api_secret"] { Keychain.remove(key) }
    }
}

/// Session is the app's single source of truth for "who is signed in and where".
/// Views observe it; the API client is configured from it.
@MainActor
final class Session: ObservableObject {
    @Published private(set) var credentials: Credentials?
    @Published private(set) var actor: Actor?
    @Published var signingIn = false
    @Published var loginError: String?

    let api = APIClient()

    var isSignedIn: Bool { credentials != nil }
    var siteHost: String {
        guard let raw = credentials?.siteURL,
              let url = APIClient.baseURL(from: raw) else { return "" }
        return url.host ?? raw
    }

    init() {
        if let stored = SessionStore.load() {
            credentials = stored
            Task {
                await api.update(stored)
                await loadActor()
            }
        }
    }

    /// signIn accepts the WHMCS-style form: a site address plus either staff
    /// credentials or an API token. When a token is supplied it wins, because
    /// it is the credential the operator explicitly chose for this device.
    func signIn(site: String, username: String, password: String, apiToken: String) async {
        signingIn = true
        loginError = nil
        defer { signingIn = false }

        let token = apiToken.trimmingCharacters(in: .whitespacesAndNewlines)
        do {
            if !token.isEmpty {
                let parts = token.split(separator: ":", maxSplits: 1).map(String.init)
                guard parts.count == 2, !parts[0].isEmpty, !parts[1].isEmpty else {
                    loginError = "API token biçimi kimlik:gizli-anahtar olmalıdır."
                    return
                }
                let who = try await api.verifyAPIToken(
                    siteURL: site, identifier: parts[0], secret: parts[1])
                let credentials = Credentials(
                    siteURL: site, username: who.name,
                    apiIdentifier: parts[0], apiSecret: parts[1])
                await finish(credentials, actor: who)
                return
            }

            guard !username.isEmpty, !password.isEmpty else {
                loginError = "Kullanıcı adı ve parola gerekli."
                return
            }
            let result = try await api.login(
                siteURL: site, username: username, password: password)
            if result.requires2FA == true {
                loginError = "Bu hesapta iki adımlı doğrulama açık. "
                    + "Mobil giriş için Ayarlar → API anahtarları'ndan bir token üretin."
                return
            }
            var credentials = Credentials(siteURL: site, username: username)
            credentials.accessToken = result.accessToken
            credentials.refreshToken = result.refreshToken
            await api.update(credentials)

            let me = try await api.get("me", as: MeResponse.self)
            guard me.actor.scope == "admin" || me.actor.scope == "api" else {
                loginError = "Bu uygulama yönetim hesapları içindir."
                return
            }
            await finish(credentials, actor: me.actor)
        } catch let error as APIError {
            loginError = error.message
        } catch {
            loginError = error.localizedDescription
        }
    }

    private func finish(_ credentials: Credentials, actor: Actor) async {
        SessionStore.save(credentials)
        await api.update(credentials)
        self.credentials = credentials
        self.actor = actor
    }

    private func loadActor() async {
        do {
            actor = try await api.get("me", as: MeResponse.self).actor
        } catch let error as APIError where error.status == 401 || error.status == 403 {
            // A revoked token or a deleted account would otherwise leave every
            // screen stuck on an error it cannot recover from.
            signOut()
        } catch {
            // A network blip is not a reason to drop the session.
        }
    }

    func signOut() {
        SessionStore.clear()
        credentials = nil
        actor = nil
        Task { await api.update(nil) }
    }
}
