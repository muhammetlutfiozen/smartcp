import SwiftUI

/// SettingsView shows which installation this device is bound to and how, and
/// is where an operator disconnects it.
struct SettingsView: View {
    @EnvironmentObject private var session: Session
    @State private var confirmSignOut = false

    var body: some View {
        NavigationStack {
            List {
                Section("Bağlantı") {
                    LabeledContent("Site", value: session.siteHost)
                    LabeledContent(
                        "Yöntem",
                        value: session.credentials?.usesAPIToken == true
                            ? "API token" : "Oturum parolası")
                }

                if let actor = session.actor {
                    Section("Hesap") {
                        LabeledContent("Ad", value: actor.name)
                        if !actor.email.isEmpty {
                            LabeledContent("E-posta", value: actor.email)
                        }
                        LabeledContent(
                            "İzinler",
                            value: actor.can("*")
                                ? "Tüm yetkiler"
                                : "\(actor.permissions?.count ?? 0) yetki")
                    }
                }

                Section {
                    Button(role: .destructive) {
                        confirmSignOut = true
                    } label: {
                        Label("Bağlantıyı kes", systemImage: "rectangle.portrait.and.arrow.right")
                    }
                } footer: {
                    Text("Kayıtlı adres ve anahtar bu cihazdan silinir.")
                }

                Section {
                    LabeledContent("Uygulama", value: Bundle.main.shortVersion)
                }
            }
            .navigationTitle("Ayarlar")
            .confirmationDialog(
                "Bağlantıyı kes", isPresented: $confirmSignOut, titleVisibility: .visible
            ) {
                Button("Bağlantıyı kes", role: .destructive) { session.signOut() }
                Button("Vazgeç", role: .cancel) {}
            }
        }
    }
}

extension Bundle {
    var shortVersion: String {
        let version = infoDictionary?["CFBundleShortVersionString"] as? String ?? "1.0"
        let build = infoDictionary?["CFBundleVersion"] as? String ?? "1"
        return "\(version) (\(build))"
    }
}
