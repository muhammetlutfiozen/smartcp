import SwiftUI

private struct OrderItem: Decodable, Identifiable {
    let id: Int
    let description: String
    let amount: String
    let billingCycle: String?
    let domain: String?

    enum CodingKeys: String, CodingKey {
        case id, description, amount
        case billingCycle = "billing_cycle"
        case domain
    }
}

private struct OrderFull: Decodable {
    let id: Int
    let number: String
    let status: String
    let date: String
    let amount: String
    let currency: String
    let paymentMethod: String
    let notes: String?
    let invoiceID: Int
    let client: ClientRef?
    let items: [OrderItem]?

    enum CodingKeys: String, CodingKey {
        case id, number, status, date, amount, currency
        case paymentMethod = "payment_method"
        case notes
        case invoiceID = "invoice_id"
        case client, items
    }
}

/// OrderDetailView lets an operator clear the pending-order queue from a phone,
/// which is the single most time-sensitive task in the panel.
struct OrderDetailView: View {
    let orderID: Int

    @EnvironmentObject private var session: Session
    @Environment(\.dismiss) private var dismiss
    @State private var order: OrderFull?
    @State private var loading = true
    @State private var error: String?
    @State private var working = false
    @State private var confirm: Action?

    private enum Action: String, Identifiable {
        case accept, cancel
        var id: String { rawValue }

        var title: String { self == .accept ? "Siparişi onayla" : "Siparişi iptal et" }
        var detail: String {
            self == .accept
                ? "Hizmetler oluşturulur ve sunucu modülüyle kurulum başlatılır."
                : "Sipariş iptal edilir; oluşturulmuş kayıtlar durur."
        }
    }

    var body: some View {
        Group {
            if loading, order == nil {
                ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let error, order == nil {
                LoadFailure(message: error) { Task { await load() } }
            } else if let order {
                content(order)
            }
        }
        .background(Theme.groupBackground)
        .navigationTitle(order?.number ?? "Sipariş")
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .confirmationDialog(
            confirm?.title ?? "", isPresented: Binding(
                get: { confirm != nil },
                set: { if !$0 { confirm = nil } }),
            titleVisibility: .visible
        ) {
            if let confirm {
                Button(confirm.title, role: confirm == .cancel ? .destructive : nil) {
                    Task { await act(confirm) }
                }
            }
            Button("Vazgeç", role: .cancel) {}
        } message: {
            Text(confirm?.detail ?? "")
        }
    }

    private func content(_ order: OrderFull) -> some View {
        let status = StatusLabel.order(order.status)
        return ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                Card {
                    VStack(alignment: .leading, spacing: 10) {
                        HStack {
                            Text(order.client?.display ?? "—").font(.headline)
                            Spacer()
                            Badge(text: status.0, tone: status.1)
                        }
                        LabeledContent("Tarih", value: Format.dateTime(order.date))
                        LabeledContent("Ödeme yöntemi", value: order.paymentMethod)
                        LabeledContent("Tutar",
                                       value: Format.money(order.amount, order.currency))
                            .font(.body.weight(.semibold))
                    }
                    .font(.subheadline)
                }

                if let items = order.items, !items.isEmpty {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("KALEMLER")
                            .font(.footnote.weight(.semibold))
                            .foregroundStyle(.secondary)
                        VStack(spacing: 0) {
                            ForEach(Array(items.enumerated()), id: \.element.id) { index, item in
                                if index > 0 { Divider().padding(.leading, 16) }
                                HStack {
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text(item.description)
                                            .font(.subheadline)
                                        if let domain = item.domain, !domain.isEmpty {
                                            Text(domain)
                                                .font(.caption)
                                                .foregroundStyle(.secondary)
                                        }
                                    }
                                    Spacer()
                                    Text(Format.money(item.amount, order.currency))
                                        .font(.subheadline.weight(.medium))
                                        .monospacedDigit()
                                }
                                .padding(16)
                            }
                        }
                        .background(Theme.cardBackground, in: RoundedRectangle(cornerRadius: 16))
                    }
                }

                if let notes = order.notes, !notes.isEmpty {
                    Card {
                        VStack(alignment: .leading, spacing: 6) {
                            Text("Müşteri notu")
                                .font(.footnote.weight(.semibold))
                                .foregroundStyle(.secondary)
                            Text(notes).font(.subheadline)
                        }
                    }
                }

                if order.status == "pending" || order.status == "fraud" {
                    VStack(spacing: 10) {
                        Button {
                            confirm = .accept
                        } label: {
                            Label("Onayla ve kur", systemImage: "checkmark.circle")
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 12)
                        }
                        .background(Theme.primary, in: RoundedRectangle(cornerRadius: 12))
                        .foregroundStyle(.white)

                        Button {
                            confirm = .cancel
                        } label: {
                            Label("İptal et", systemImage: "xmark.circle")
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 12)
                        }
                        .background(Theme.cardBackground, in: RoundedRectangle(cornerRadius: 12))
                        .foregroundStyle(Theme.danger)
                    }
                    .disabled(working)
                    .opacity(working ? 0.6 : 1)
                }

                if let error {
                    Text(error).font(.caption).foregroundStyle(Theme.danger)
                }
            }
            .padding(16)
        }
    }

    private struct ActionBody: Encodable {
        let action: String
        let provision: Bool
    }

    private func load() async {
        loading = true
        defer { loading = false }
        do {
            order = try await session.api.get("admin/orders/\(orderID)", as: OrderFull.self)
            error = nil
        } catch let failure as APIError {
            error = failure.message
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func act(_ action: Action) async {
        working = true
        defer { working = false }
        struct Empty: Decodable {}
        do {
            _ = try await session.api.post(
                "admin/orders/\(orderID)/action",
                body: ActionBody(action: action.rawValue, provision: action == .accept),
                as: Empty.self)
            await load()
        } catch let failure as APIError {
            error = failure.message
        } catch {
            self.error = error.localizedDescription
        }
    }
}
