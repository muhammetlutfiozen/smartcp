import Foundation

// MARK: - Authentication

struct LoginResult: Decodable {
    let accessToken: String
    let refreshToken: String
    let requires2FA: Bool?

    enum CodingKeys: String, CodingKey {
        case accessToken = "access_token"
        case refreshToken = "refresh_token"
        case requires2FA = "requires_2fa"
    }
}

struct Actor: Decodable {
    let scope: String
    let id: Int
    let name: String
    let email: String
    let permissions: [String]?

    func can(_ permission: String) -> Bool {
        guard let permissions else { return false }
        return permissions.contains("*") || permissions.contains(permission)
    }
}

struct MeResponse: Decodable {
    let actor: Actor
}

// MARK: - Dashboard

struct Dashboard: Decodable {
    struct Income: Decodable {
        let today: String
        let thisMonth: String
        let outstanding: String
        let overdue: String
        let mrr: String

        enum CodingKeys: String, CodingKey {
            case today
            case thisMonth = "this_month"
            case outstanding, overdue, mrr
        }
    }

    struct Counts: Decodable {
        let clients: Int
        let activeServices: Int
        let suspendedServices: Int
        let domains: Int
        let pendingOrders: Int
        let openTickets: Int
        let overdueInvoices: Int
        let serversDown: Int

        enum CodingKeys: String, CodingKey {
            case clients
            case activeServices = "active_services"
            case suspendedServices = "suspended_services"
            case domains
            case pendingOrders = "pending_orders"
            case openTickets = "open_tickets"
            case overdueInvoices = "overdue_invoices"
            case serversDown = "servers_down"
        }
    }

    let income: Income
    let counts: Counts
    let currency: String
    let recentOrders: [OrderSummary]?
    let recentTickets: [TicketSummary]?

    enum CodingKeys: String, CodingKey {
        case income, counts, currency
        case recentOrders = "recent_orders"
        case recentTickets = "recent_tickets"
    }
}

// MARK: - Records

struct ClientRef: Decodable {
    let firstName: String?
    let lastName: String?
    let companyName: String?

    enum CodingKeys: String, CodingKey {
        case firstName = "first_name"
        case lastName = "last_name"
        case companyName = "company_name"
    }

    var display: String {
        if let companyName, !companyName.isEmpty { return companyName }
        return [firstName, lastName].compactMap { $0 }.joined(separator: " ")
            .trimmingCharacters(in: .whitespaces)
    }
}

struct OrderSummary: Decodable, Identifiable {
    let id: Int
    let number: String
    let status: String
    let date: String
    let amount: String
    let currency: String
    let client: ClientRef?
}

struct TicketSummary: Decodable, Identifiable {
    let id: Int
    let number: String
    let subject: String
    let status: String
    let priority: String
    let lastReply: String?
    let client: ClientRef?

    enum CodingKeys: String, CodingKey {
        case id, number, subject, status, priority
        case lastReply = "last_reply"
        case client
    }
}

struct TicketReply: Decodable, Identifiable {
    let id: Int
    let name: String?
    let message: String
    let date: String
    let adminID: Int?
    let interna1: Bool?

    enum CodingKeys: String, CodingKey {
        case id, name, message, date
        case adminID = "admin_id"
        case interna1 = "internal"
    }

    var fromStaff: Bool { adminID != nil }
    var isInternal: Bool { interna1 == true }
}

struct TicketDetail: Decodable {
    struct Body: Decodable {
        let id: Int
        let number: String
        let subject: String
        let message: String
        let status: String
        let priority: String
        let createdAt: String
        let client: ClientRef?
        let replies: [TicketReply]?

        enum CodingKeys: String, CodingKey {
            case id, number, subject, message, status, priority
            case createdAt = "created_at"
            case client, replies
        }
    }
    let ticket: Body
}

struct ClientRow: Decodable, Identifiable {
    let id: Int
    let clientNumber: String
    let firstName: String
    let lastName: String
    let companyName: String
    let email: String
    let status: String
    let credit: String
    let currency: String

    enum CodingKeys: String, CodingKey {
        case id
        case clientNumber = "client_number"
        case firstName = "first_name"
        case lastName = "last_name"
        case companyName = "company_name"
        case email, status, credit, currency
    }

    var display: String {
        companyName.isEmpty ? "\(firstName) \(lastName)".trimmingCharacters(in: .whitespaces)
                            : companyName
    }
}

struct InvoiceRow: Decodable, Identifiable {
    let id: Int
    let number: String
    let status: String
    let dueDate: String
    let total: String
    let currency: String
    let client: ClientRef?

    enum CodingKeys: String, CodingKey {
        case id, number, status
        case dueDate = "due_date"
        case total, currency, client
    }
}

// MARK: - Formatting helpers

enum Format {
    /// money renders a decimal string the API sends without ever going through
    /// a binary float.
    static func money(_ amount: String, _ currency: String) -> String {
        let formatter = NumberFormatter()
        formatter.numberStyle = .currency
        formatter.currencyCode = currency.isEmpty ? "TRY" : currency
        formatter.locale = Locale(identifier: "tr_TR")
        if let value = Decimal(string: amount) {
            return formatter.string(from: value as NSDecimalNumber) ?? "\(amount) \(currency)"
        }
        return "\(amount) \(currency)"
    }

    private static let iso: ISO8601DateFormatter = {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return formatter
    }()

    private static let isoPlain = ISO8601DateFormatter()

    static func date(_ value: String?) -> String {
        guard let value, !value.isEmpty else { return "—" }
        let parsed = iso.date(from: value) ?? isoPlain.date(from: value)
        guard let parsed else { return "—" }
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "tr_TR")
        formatter.dateFormat = "d MMM yyyy"
        return formatter.string(from: parsed)
    }

    static func dateTime(_ value: String?) -> String {
        guard let value, !value.isEmpty else { return "—" }
        let parsed = iso.date(from: value) ?? isoPlain.date(from: value)
        guard let parsed else { return "—" }
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "tr_TR")
        formatter.dateFormat = "d MMM yyyy HH:mm"
        return formatter.string(from: parsed)
    }
}

/// StatusLabel maps the API's machine statuses to Turkish text and a tint, so
/// every screen shows the same wording as the web panel.
enum StatusLabel {
    static func order(_ status: String) -> (String, StatusTone) {
        switch status {
        case "pending": return ("Beklemede", .warning)
        case "active": return ("Aktif", .success)
        case "fraud": return ("Dolandırıcılık", .danger)
        case "cancelled": return ("İptal", .neutral)
        default: return (status, .neutral)
        }
    }

    static func ticket(_ status: String) -> (String, StatusTone) {
        switch status {
        case "open": return ("Açık", .warning)
        case "answered": return ("Yanıtlandı", .success)
        case "customer_reply": return ("Müşteri yanıtı", .danger)
        case "in_progress": return ("İşlemde", .info)
        case "on_hold": return ("Beklemede", .neutral)
        case "closed": return ("Kapalı", .neutral)
        default: return (status, .neutral)
        }
    }

    static func invoice(_ status: String) -> (String, StatusTone) {
        switch status {
        case "paid": return ("Ödendi", .success)
        case "unpaid": return ("Ödenmedi", .warning)
        case "overdue", "collections": return ("Gecikmiş", .danger)
        case "cancelled": return ("İptal", .neutral)
        case "refunded": return ("İade", .info)
        default: return (status, .neutral)
        }
    }

    static func client(_ status: String) -> (String, StatusTone) {
        switch status {
        case "active": return ("Aktif", .success)
        case "inactive": return ("Pasif", .neutral)
        case "closed": return ("Kapalı", .danger)
        default: return (status, .neutral)
        }
    }

    static func priority(_ value: String) -> (String, StatusTone) {
        switch value {
        case "high": return ("Yüksek", .danger)
        case "medium": return ("Orta", .info)
        case "low": return ("Düşük", .neutral)
        default: return (value, .neutral)
        }
    }
}
