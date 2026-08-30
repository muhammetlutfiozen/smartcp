import SwiftUI

/// TicketDetailView is the thread plus the reply box — the one thing an
/// operator most often needs to do from a phone.
struct TicketDetailView: View {
    let ticketID: Int

    @EnvironmentObject private var session: Session
    @State private var ticket: TicketDetail.Body?
    @State private var loading = true
    @State private var error: String?
    @State private var reply = ""
    @State private var internalNote = false
    @State private var closeAfter = false
    @State private var sending = false
    @FocusState private var replyFocused: Bool

    var body: some View {
        Group {
            if loading, ticket == nil {
                ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let error, ticket == nil {
                LoadFailure(message: error) { Task { await load() } }
            } else if let ticket {
                thread(ticket)
            }
        }
        .background(Theme.groupBackground)
        .navigationTitle(ticket?.number ?? "Talep")
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
    }

    private func thread(_ ticket: TicketDetail.Body) -> some View {
        VStack(spacing: 0) {
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    header(ticket)

                    message(
                        author: ticket.client?.display ?? "Müşteri",
                        body: ticket.message,
                        at: ticket.createdAt,
                        kind: .customer)

                    ForEach(ticket.replies ?? []) { item in
                        message(
                            author: item.name ?? (item.fromStaff ? "Personel" : "Müşteri"),
                            body: item.message,
                            at: item.date,
                            kind: item.isInternal ? .note : (item.fromStaff ? .staff : .customer))
                    }
                }
                .padding(16)
            }

            replyBox
        }
    }

    private func header(_ ticket: TicketDetail.Body) -> some View {
        let status = StatusLabel.ticket(ticket.status)
        let priority = StatusLabel.priority(ticket.priority)
        return Card {
            VStack(alignment: .leading, spacing: 8) {
                Text(ticket.subject).font(.headline)
                HStack(spacing: 8) {
                    Badge(text: status.0, tone: status.1)
                    Badge(text: priority.0, tone: priority.1)
                    Spacer()
                    Text(Format.date(ticket.createdAt))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
        }
    }

    private enum MessageKind { case customer, staff, note }

    private func message(author: String, body: String, at: String, kind: MessageKind) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text(author).font(.subheadline.weight(.semibold))
                Spacer()
                Text(Format.dateTime(at))
                    .font(.caption2)
                    .foregroundStyle(.secondary)
            }
            Text(body)
                .font(.subheadline)
                .fixedSize(horizontal: false, vertical: true)
            if kind == .note {
                Badge(text: "Dahili not", tone: .warning)
            }
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(
            kind == .note ? Theme.warning.opacity(0.12) : Theme.cardBackground,
            in: RoundedRectangle(cornerRadius: 14))
        .overlay(alignment: .leading) {
            if kind != .customer {
                Rectangle()
                    .fill(kind == .note ? Theme.warning : Theme.primary)
                    .frame(width: 3)
                    .clipShape(RoundedRectangle(cornerRadius: 2))
            }
        }
    }

    private var replyBox: some View {
        VStack(spacing: 10) {
            if let error, ticket != nil {
                Text(error).font(.caption).foregroundStyle(Theme.danger)
            }

            TextField("Yanıtınızı yazın…", text: $reply, axis: .vertical)
                .lineLimit(1...5)
                .padding(12)
                .background(Theme.cardBackground, in: RoundedRectangle(cornerRadius: 12))
                .focused($replyFocused)

            HStack(spacing: 14) {
                Toggle("Dahili not", isOn: $internalNote)
                    .toggleStyle(.button)
                    .font(.caption)
                Toggle("Kapat", isOn: $closeAfter)
                    .toggleStyle(.button)
                    .font(.caption)
                Spacer()
                Button {
                    Task { await send() }
                } label: {
                    if sending {
                        ProgressView().tint(.white).frame(width: 60)
                    } else {
                        Text("Gönder").frame(width: 60)
                    }
                }
                .buttonStyle(.borderedProminent)
                .disabled(sending || reply.trimmingCharacters(in: .whitespaces).count < 2)
            }
        }
        .padding(12)
        .background(.bar)
    }

    private struct ReplyBody: Encodable {
        let message: String
        let interna1: Bool
        let closeTicket: Bool

        enum CodingKeys: String, CodingKey {
            case message
            case interna1 = "internal"
            case closeTicket = "close_ticket"
        }
    }

    private func load() async {
        loading = true
        defer { loading = false }
        do {
            ticket = try await session.api
                .get("admin/tickets/\(ticketID)", as: TicketDetail.self).ticket
            error = nil
        } catch let failure as APIError {
            error = failure.message
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func send() async {
        sending = true
        defer { sending = false }
        replyFocused = false
        do {
            struct Empty: Decodable {}
            _ = try? await session.api.post(
                "admin/tickets/\(ticketID)/reply",
                body: ReplyBody(message: reply, interna1: internalNote, closeTicket: closeAfter),
                as: Empty.self)
            reply = ""
            internalNote = false
            closeAfter = false
            await load()
        }
    }
}
