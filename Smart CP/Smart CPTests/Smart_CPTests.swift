import Testing
import Foundation
@testable import Smart_CP

/// URL normalisation is what stands between "the operator typed it wrong" and
/// "the app cannot connect", so it is worth pinning down.
struct BaseURLTests {
    @Test func addsSchemeAndAPIRoot() {
        #expect(APIClient.baseURL(from: "panel.ornek.com")?.absoluteString
                == "https://panel.ornek.com/api/v1")
    }

    @Test func keepsAnExplicitScheme() {
        #expect(APIClient.baseURL(from: "http://localhost:8099")?.absoluteString
                == "http://localhost:8099/api/v1")
    }

    @Test func stripsTrailingSlashes() {
        #expect(APIClient.baseURL(from: "https://panel.ornek.com///")?.absoluteString
                == "https://panel.ornek.com/api/v1")
    }

    @Test func toleratesAPastedPanelPath() {
        // Operators copy the address bar, which usually reads .../admin.
        #expect(APIClient.baseURL(from: "https://panel.ornek.com/admin")?.absoluteString
                == "https://panel.ornek.com/api/v1")
        #expect(APIClient.baseURL(from: "https://panel.ornek.com/api/v1")?.absoluteString
                == "https://panel.ornek.com/api/v1")
    }

    @Test func rejectsEmptyInput() {
        #expect(APIClient.baseURL(from: "   ") == nil)
    }
}

/// Money and dates arrive as strings; these assert the app never mangles them.
struct FormattingTests {
    @Test func formatsTurkishLira() {
        let text = Format.money("1234.5", "TRY")
        #expect(text.contains("1.234,50"))
    }

    @Test func survivesAnUnparseableAmount() {
        #expect(Format.money("abc", "TRY") == "abc TRY")
    }

    @Test func formatsFractionalISODates() {
        // The API sends both fractional and plain second precision.
        #expect(Format.date("2026-08-30T07:42:31.917Z") != "—")
        #expect(Format.date("2026-08-30T07:42:31Z") != "—")
        #expect(Format.date(nil) == "—")
    }
}

/// Status wording must match the web panel exactly; a mismatch confuses staff
/// who use both.
struct StatusLabelTests {
    @Test func mapsKnownStatuses() {
        #expect(StatusLabel.order("pending").0 == "Beklemede")
        #expect(StatusLabel.ticket("customer_reply").0 == "Müşteri yanıtı")
        #expect(StatusLabel.invoice("paid").0 == "Ödendi")
        #expect(StatusLabel.client("closed").0 == "Kapalı")
    }

    @Test func passesUnknownStatusesThrough() {
        #expect(StatusLabel.order("beklenmeyen").0 == "beklenmeyen")
    }
}

/// LiveAPITests run against a Smart CP instance on localhost:8099. They are the
/// only check that the app's Codable models match what the server actually
/// sends, so they skip rather than fail when no server is running.
struct LiveAPITests {
    private static let site = "http://localhost:8099"
    private static let username = "admin@smartcp.local"
    private static let password = "SmokeTest!2026"

    private func serverIsUp() async -> Bool {
        guard let url = URL(string: "\(Self.site)/api/v1/health") else { return false }
        var request = URLRequest(url: url)
        request.timeoutInterval = 3
        guard let (_, response) = try? await URLSession.shared.data(for: request) else {
            return false
        }
        return (response as? HTTPURLResponse)?.statusCode == 200
    }

    @Test func signsInAndDecodesTheDashboard() async throws {
        guard await serverIsUp() else { return }

        let api = APIClient()
        let result = try await api.login(
            siteURL: Self.site, username: Self.username, password: Self.password)
        #expect(!result.accessToken.isEmpty)

        var credentials = Credentials(siteURL: Self.site, username: Self.username)
        credentials.accessToken = result.accessToken
        credentials.refreshToken = result.refreshToken
        await api.update(credentials)

        let me = try await api.get("me", as: MeResponse.self)
        #expect(me.actor.scope == "admin")

        // Decoding the dashboard exercises the nested income/counts models.
        let dashboard = try await api.get("admin/dashboard", as: Dashboard.self)
        #expect(!dashboard.currency.isEmpty)
        #expect(dashboard.counts.clients >= 0)
        #expect(!dashboard.income.mrr.isEmpty)
    }

    @Test func decodesTheListScreens() async throws {
        guard await serverIsUp() else { return }

        let api = APIClient()
        let result = try await api.login(
            siteURL: Self.site, username: Self.username, password: Self.password)
        var credentials = Credentials(siteURL: Self.site, username: Self.username)
        credentials.accessToken = result.accessToken
        await api.update(credentials)

        // Each list screen decodes its own model; a field rename on the server
        // shows up here rather than as an empty screen on a phone.
        _ = try await api.get("admin/orders", query: ["per_page": "5"], as: [OrderSummary].self)
        _ = try await api.get("admin/tickets", query: ["per_page": "5"], as: [TicketSummary].self)
        _ = try await api.get("admin/clients", query: ["per_page": "5"], as: [ClientRow].self)
        _ = try await api.get("admin/invoices", query: ["per_page": "5"], as: [InvoiceRow].self)
    }
}
