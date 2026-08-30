import SwiftUI

/// LoginView is the WHMCS-style connection form: which installation, who you
/// are, and optionally the API token issued for this device.
struct LoginView: View {
    @EnvironmentObject private var session: Session

    @State private var site = ""
    @State private var username = ""
    @State private var password = ""
    @State private var apiToken = ""
    @State private var useToken = false
    @FocusState private var focused: Field?

    private enum Field { case site, username, password, token }

    var body: some View {
        ScrollView {
            VStack(spacing: 28) {
                header

                VStack(spacing: 16) {
                    field(
                        title: "Site adresi",
                        hint: "panel.ornek.com",
                        text: $site,
                        field: .site,
                        systemImage: "globe",
                        keyboard: .URL,
                        content: .URL)

                    Picker("Giriş yöntemi", selection: $useToken) {
                        Text("Parola").tag(false)
                        Text("API token").tag(true)
                    }
                    .pickerStyle(.segmented)

                    if useToken {
                        field(
                            title: "API token",
                            hint: "kimlik:gizli-anahtar",
                            text: $apiToken,
                            field: .token,
                            systemImage: "key.horizontal",
                            secure: true)

                        Text("Yönetim panelinde Ayarlar → API anahtarları bölümünden üretilir. "
                             + "Anahtarın izinleri uygulamada da geçerlidir.")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    } else {
                        field(
                            title: "Kullanıcı adı",
                            hint: "kullanıcı adı veya e-posta",
                            text: $username,
                            field: .username,
                            systemImage: "person",
                            content: .username)

                        field(
                            title: "Parola",
                            hint: "",
                            text: $password,
                            field: .password,
                            systemImage: "lock",
                            secure: true,
                            content: .password)
                    }
                }

                if let error = session.loginError {
                    Label(error, systemImage: "exclamationmark.circle")
                        .font(.footnote)
                        .foregroundStyle(Theme.danger)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }

                Button(action: submit) {
                    HStack {
                        if session.signingIn { ProgressView().tint(.white) }
                        Text(session.signingIn ? "Bağlanılıyor…" : "Giriş yap")
                            .font(.headline)
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 14)
                }
                .background(Theme.primary, in: RoundedRectangle(cornerRadius: 14))
                .foregroundStyle(.white)
                .disabled(session.signingIn || site.trimmingCharacters(in: .whitespaces).isEmpty)
                .opacity(site.trimmingCharacters(in: .whitespaces).isEmpty ? 0.6 : 1)

                Text("Bu uygulama yönetim hesapları içindir.")
                    .font(.caption)
                    .foregroundStyle(.tertiary)
            }
            .padding(24)
            .frame(maxWidth: 480)
            .frame(maxWidth: .infinity)
        }
        .background(Theme.groupBackground)
        .scrollDismissesKeyboard(.interactively)
    }

    private var header: some View {
        VStack(spacing: 12) {
            RoundedRectangle(cornerRadius: 18)
                .fill(Theme.primary)
                .frame(width: 68, height: 68)
                .overlay(
                    Image(systemName: "server.rack")
                        .font(.system(size: 30, weight: .semibold))
                        .foregroundStyle(.white))
            Text("Smart CP")
                .font(.largeTitle.weight(.bold))
            Text("Yönetim paneline bağlanın")
                .font(.subheadline)
                .foregroundStyle(.secondary)
        }
        .padding(.top, 40)
    }

    @ViewBuilder
    private func field(
        title: String,
        hint: String,
        text: Binding<String>,
        field: Field,
        systemImage: String,
        secure: Bool = false,
        keyboard: UIKeyboardType = .default,
        content: UITextContentType? = nil
    ) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title)
                .font(.footnote.weight(.medium))
                .foregroundStyle(.secondary)

            HStack(spacing: 10) {
                Image(systemName: systemImage)
                    .foregroundStyle(.secondary)
                    .frame(width: 18)

                Group {
                    if secure {
                        SecureField(hint, text: text)
                    } else {
                        TextField(hint, text: text)
                    }
                }
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .keyboardType(keyboard)
                .textContentType(content)
                .focused($focused, equals: field)
                .submitLabel(.next)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 12)
            .background(Theme.cardBackground, in: RoundedRectangle(cornerRadius: 12))
            .overlay(
                RoundedRectangle(cornerRadius: 12)
                    .stroke(focused == field ? Theme.primary : .clear, lineWidth: 2))
        }
    }

    private func submit() {
        focused = nil
        Task {
            await session.signIn(
                site: site,
                username: username,
                password: password,
                apiToken: useToken ? apiToken : "")
        }
    }
}

#Preview {
    LoginView().environmentObject(Session())
}
