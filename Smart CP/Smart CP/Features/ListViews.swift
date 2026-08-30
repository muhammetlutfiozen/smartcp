import SwiftUI

/// PagedList is the shared shape of every list screen: search, first page,
/// pull to refresh and a retry on failure. Keeping it in one place means the
/// four list screens behave identically.
struct PagedList<Item: Decodable & Identifiable, Row: View, Destination: View>: View {
    let title: String
    let path: String
    let searchPrompt: String?
    let emptyTitle: String
    @ViewBuilder let row: (Item) -> Row
    @ViewBuilder let destination: (Item) -> Destination

    @EnvironmentObject private var session: Session
    @State private var items: [Item] = []
    @State private var query = ""
    @State private var loading = true
    @State private var error: String?
    @State private var searchTask: Task<Void, Never>?

    var body: some View {
        NavigationStack {
            Group {
                if loading, items.isEmpty {
                    ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
                } else if let error, items.isEmpty {
                    LoadFailure(message: error) { Task { await load() } }
                } else if items.isEmpty {
                    ScrollView {
                        EmptyHint(title: emptyTitle,
                                  subtitle: query.isEmpty ? nil : "Aramanızla eşleşen kayıt yok.")
                            .padding(.top, 60)
                    }
                } else {
                    List(items) { item in
                        NavigationLink { destination(item) } label: { row(item) }
                    }
                    .listStyle(.plain)
                }
            }
            .background(Theme.groupBackground)
            .navigationTitle(title)
            .refreshable { await load() }
        }
        .modifier(SearchIfNeeded(prompt: searchPrompt, text: $query))
        .onChange(of: query) { _, _ in
            // Debounce so a typed word is one request, not one per keystroke.
            searchTask?.cancel()
            searchTask = Task {
                try? await Task.sleep(for: .milliseconds(350))
                guard !Task.isCancelled else { return }
                await load()
            }
        }
        .task { await load() }
    }

    private func load() async {
        loading = true
        defer { loading = false }
        var params = ["per_page": "50"]
        if !query.trimmingCharacters(in: .whitespaces).isEmpty { params["q"] = query }
        do {
            items = try await session.api.get(path, query: params, as: [Item].self)
            error = nil
        } catch let failure as APIError {
            error = failure.message
        } catch {
            self.error = error.localizedDescription
        }
    }
}

/// SearchIfNeeded adds the search bar only to the screens that have one.
private struct SearchIfNeeded: ViewModifier {
    let prompt: String?
    @Binding var text: String

    func body(content: Content) -> some View {
        if let prompt {
            content.searchable(text: $text, prompt: prompt)
        } else {
            content
        }
    }
}

// MARK: - Screens

struct OrdersView: View {
    var body: some View {
        PagedList<OrderSummary, OrderRow, OrderDetailView>(
            title: "Siparişler",
            path: "admin/orders",
            searchPrompt: nil,
            emptyTitle: "Sipariş yok",
            row: { OrderRow(order: $0) },
            destination: { OrderDetailView(orderID: $0.id) })
    }
}

struct TicketsView: View {
    var body: some View {
        PagedList<TicketSummary, TicketRow, TicketDetailView>(
            title: "Destek",
            path: "admin/tickets",
            searchPrompt: "Konu veya numara",
            emptyTitle: "Destek talebi yok",
            row: { TicketRow(ticket: $0) },
            destination: { TicketDetailView(ticketID: $0.id) })
    }
}

struct ClientsView: View {
    var body: some View {
        PagedList<ClientRow, ClientRowView, ClientDetailView>(
            title: "Müşteriler",
            path: "admin/clients",
            searchPrompt: "Ad, e-posta veya müşteri no",
            emptyTitle: "Müşteri yok",
            row: { ClientRowView(client: $0) },
            destination: { ClientDetailView(client: $0) })
    }
}

struct InvoicesView: View {
    var body: some View {
        PagedList<InvoiceRow, InvoiceRowView, EmptyView>(
            title: "Faturalar",
            path: "admin/invoices",
            searchPrompt: "Fatura numarası",
            emptyTitle: "Fatura yok",
            row: { InvoiceRowView(invoice: $0) },
            destination: { _ in EmptyView() })
    }
}

/// ClientDetailView shows what the list row cannot: contact details and balance.
struct ClientDetailView: View {
    let client: ClientRow

    var body: some View {
        List {
            Section("Hesap") {
                LabeledContent("Müşteri no", value: client.clientNumber)
                LabeledContent("Ad", value: "\(client.firstName) \(client.lastName)")
                if !client.companyName.isEmpty {
                    LabeledContent("Şirket", value: client.companyName)
                }
                LabeledContent("Durum", value: StatusLabel.client(client.status).0)
            }
            Section("İletişim") {
                Link(destination: URL(string: "mailto:\(client.email)")!) {
                    LabeledContent("E-posta", value: client.email)
                }
            }
            Section("Finans") {
                LabeledContent("Bakiye",
                               value: Format.money(client.credit, client.currency))
            }
        }
        .navigationTitle(client.display)
        .navigationBarTitleDisplayMode(.inline)
    }
}
