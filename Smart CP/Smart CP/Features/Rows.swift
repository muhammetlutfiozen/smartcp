import SwiftUI

/// OrderRow renders one order the same way on the dashboard and in the list.
struct OrderRow: View {
    let order: OrderSummary

    var body: some View {
        let status = StatusLabel.order(order.status)
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 3) {
                Text(order.number)
                    .font(.subheadline.weight(.medium))
                    .monospaced()
                Text(order.client?.display ?? "—")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            Spacer(minLength: 8)
            VStack(alignment: .trailing, spacing: 4) {
                Text(Format.money(order.amount, order.currency))
                    .font(.subheadline.weight(.semibold))
                    .monospacedDigit()
                Badge(text: status.0, tone: status.1)
            }
        }
    }
}

/// TicketRow renders one support ticket.
struct TicketRow: View {
    let ticket: TicketSummary

    var body: some View {
        let status = StatusLabel.ticket(ticket.status)
        let priority = StatusLabel.priority(ticket.priority)
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 3) {
                Text(ticket.subject)
                    .font(.subheadline.weight(.medium))
                    .lineLimit(1)
                HStack(spacing: 6) {
                    Text(ticket.number).monospaced()
                    if let client = ticket.client?.display, !client.isEmpty {
                        Text("·")
                        Text(client).lineLimit(1)
                    }
                }
                .font(.caption)
                .foregroundStyle(.secondary)
            }
            Spacer(minLength: 8)
            VStack(alignment: .trailing, spacing: 4) {
                Badge(text: status.0, tone: status.1)
                if ticket.priority == "high" {
                    Badge(text: priority.0, tone: priority.1)
                }
            }
        }
    }
}

/// ClientRowView renders one account.
struct ClientRowView: View {
    let client: ClientRow

    var body: some View {
        let status = StatusLabel.client(client.status)
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 3) {
                Text(client.display)
                    .font(.subheadline.weight(.medium))
                    .lineLimit(1)
                Text(client.email)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            Spacer(minLength: 8)
            VStack(alignment: .trailing, spacing: 4) {
                Text(client.clientNumber)
                    .font(.caption)
                    .monospaced()
                    .foregroundStyle(.secondary)
                Badge(text: status.0, tone: status.1)
            }
        }
    }
}

/// InvoiceRowView renders one invoice.
struct InvoiceRowView: View {
    let invoice: InvoiceRow

    var body: some View {
        let status = StatusLabel.invoice(invoice.status)
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 3) {
                Text(invoice.number)
                    .font(.subheadline.weight(.medium))
                    .monospaced()
                Text(invoice.client?.display ?? "—")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            Spacer(minLength: 8)
            VStack(alignment: .trailing, spacing: 4) {
                Text(Format.money(invoice.total, invoice.currency))
                    .font(.subheadline.weight(.semibold))
                    .monospacedDigit()
                Badge(text: status.0, tone: status.1)
            }
        }
    }
}
