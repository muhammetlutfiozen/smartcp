import SwiftUI

/// ContentView is the root switch: an unconfigured device sees the connection
/// form, a connected one sees the panel.
struct ContentView: View {
    @EnvironmentObject private var session: Session

    var body: some View {
        if session.isSignedIn {
            MainTabView()
        } else {
            LoginView()
        }
    }
}

/// MainTabView is the operator's panel. The tabs mirror the queues the web
/// panel puts in its sidebar, in the order a phone user reaches for them.
struct MainTabView: View {
    var body: some View {
        TabView {
            DashboardView()
                .tabItem { Label("Panel", systemImage: "square.grid.2x2") }
            OrdersView()
                .tabItem { Label("Siparişler", systemImage: "cart") }
            TicketsView()
                .tabItem { Label("Destek", systemImage: "lifepreserver") }
            ClientsView()
                .tabItem { Label("Müşteriler", systemImage: "person.2") }
            SettingsView()
                .tabItem { Label("Ayarlar", systemImage: "gearshape") }
        }
        .tint(Theme.primary)
    }
}

#Preview {
    ContentView().environmentObject(Session())
}
