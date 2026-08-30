import SwiftUI

/// DashboardView is the operator's morning glance: money in, queues waiting.
struct DashboardView: View {
    @EnvironmentObject private var session: Session
    @State private var data: Dashboard?
    @State private var error: String?
    @State private var loading = true

    var body: some View {
        NavigationStack {
            Group {
                if loading, data == nil {
                    ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
                } else if let error, data == nil {
                    LoadFailure(message: error) { Task { await load() } }
                } else if let data {
                    content(data)
                }
            }
            .background(Theme.groupBackground)
            .navigationTitle("Kontrol Paneli")
            .refreshable { await load() }
        }
        .task { await load() }
    }

    private func content(_ data: Dashboard) -> some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], spacing: 12) {
                    StatTile(label: "Bugünkü tahsilat",
                             value: Format.money(data.income.today, data.currency),
                             systemImage: "turkishlirasign.circle", tone: .success)
                    StatTile(label: "Bu ay",
                             value: Format.money(data.income.thisMonth, data.currency),
                             systemImage: "chart.line.uptrend.xyaxis", tone: .info)
                    StatTile(label: "Aylık yinelenen",
                             value: Format.money(data.income.mrr, data.currency),
                             systemImage: "arrow.triangle.2.circlepath", tone: .info)
                    StatTile(label: "Gecikmiş",
                             value: Format.money(data.income.overdue, data.currency),
                             systemImage: "exclamationmark.triangle",
                             tone: Decimal(string: data.income.overdue) ?? 0 > 0 ? .danger : .neutral)
                }

                section("Bekleyen işler") {
                    VStack(spacing: 0) {
                        queueRow("Onay bekleyen sipariş", data.counts.pendingOrders,
                                 "cart", tone: data.counts.pendingOrders > 0 ? .warning : .neutral)
                        Divider().padding(.leading, 44)
                        queueRow("Açık destek talebi", data.counts.openTickets,
                                 "lifepreserver", tone: data.counts.openTickets > 0 ? .warning : .neutral)
                        Divider().padding(.leading, 44)
                        queueRow("Gecikmiş fatura", data.counts.overdueInvoices,
                                 "doc.text", tone: data.counts.overdueInvoices > 0 ? .danger : .neutral)
                        Divider().padding(.leading, 44)
                        queueRow("Erişilemeyen sunucu", data.counts.serversDown,
                                 "server.rack", tone: data.counts.serversDown > 0 ? .danger : .neutral)
                    }
                    .background(Theme.cardBackground, in: RoundedRectangle(cornerRadius: 16))
                }

                section("Portföy") {
                    HStack(spacing: 12) {
                        StatTile(label: "Müşteri", value: "\(data.counts.clients)",
                                 systemImage: "person.2")
                        StatTile(label: "Aktif hizmet", value: "\(data.counts.activeServices)",
                                 systemImage: "cube.box", tone: .success)
                        StatTile(label: "Alan adı", value: "\(data.counts.domains)",
                                 systemImage: "globe")
                    }
                }

                if let orders = data.recentOrders, !orders.isEmpty {
                    section("Son siparişler") {
                        VStack(spacing: 0) {
                            ForEach(Array(orders.prefix(5).enumerated()), id: \.element.id) { index, order in
                                if index > 0 { Divider().padding(.leading, 16) }
                                OrderRow(order: order)
                                    .padding(.horizontal, 16)
                                    .padding(.vertical, 12)
                            }
                        }
                        .background(Theme.cardBackground, in: RoundedRectangle(cornerRadius: 16))
                    }
                }

                if let tickets = data.recentTickets, !tickets.isEmpty {
                    section("Son destek talepleri") {
                        VStack(spacing: 0) {
                            ForEach(Array(tickets.prefix(5).enumerated()), id: \.element.id) { index, ticket in
                                if index > 0 { Divider().padding(.leading, 16) }
                                NavigationLink {
                                    TicketDetailView(ticketID: ticket.id)
                                } label: {
                                    TicketRow(ticket: ticket)
                                        .padding(.horizontal, 16)
                                        .padding(.vertical, 12)
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .background(Theme.cardBackground, in: RoundedRectangle(cornerRadius: 16))
                    }
                }
            }
            .padding(16)
        }
    }

    @ViewBuilder
    private func section<Content: View>(
        _ title: String, @ViewBuilder content: () -> Content
    ) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(title)
                .font(.footnote.weight(.semibold))
                .foregroundStyle(.secondary)
                .textCase(.uppercase)
            content()
        }
    }

    private func queueRow(
        _ title: String, _ count: Int, _ image: String, tone: StatusTone
    ) -> some View {
        HStack(spacing: 12) {
            Image(systemName: image)
                .foregroundStyle(tone.color)
                .frame(width: 24)
            Text(title).font(.subheadline)
            Spacer()
            Text("\(count)")
                .font(.subheadline.weight(.semibold))
                .monospacedDigit()
                .foregroundStyle(count > 0 ? tone.color : .secondary)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
    }

    private func load() async {
        loading = true
        defer { loading = false }
        do {
            data = try await session.api.get("admin/dashboard", as: Dashboard.self)
            error = nil
        } catch let failure as APIError {
            error = failure.message
        } catch {
            self.error = error.localizedDescription
        }
    }
}
