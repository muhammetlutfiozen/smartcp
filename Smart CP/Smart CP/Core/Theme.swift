import SwiftUI

/// StatusTone is the small palette every badge in the app draws from, so a
/// status reads the same wherever it appears.
enum StatusTone {
    case success, warning, danger, info, neutral

    var color: Color {
        switch self {
        case .success: return Theme.success
        case .warning: return Theme.warning
        case .danger: return Theme.danger
        case .info: return Theme.primary
        case .neutral: return Theme.muted
        }
    }
}

/// Theme mirrors the web panel's tokens so the two products look related.
enum Theme {
    static let primary = Color(red: 0.15, green: 0.39, blue: 0.92)   // #2563EB
    static let accent = Color(red: 0.92, green: 0.35, blue: 0.05)    // #EA580C
    static let success = Color(red: 0.09, green: 0.64, blue: 0.29)
    static let warning = Color(red: 0.85, green: 0.55, blue: 0.05)
    static let danger = Color(red: 0.86, green: 0.20, blue: 0.27)
    static let muted = Color.secondary

    static let cardBackground = Color(.secondarySystemGroupedBackground)
    static let groupBackground = Color(.systemGroupedBackground)
}

/// Badge is the pill used for statuses and priorities.
struct Badge: View {
    let text: String
    let tone: StatusTone

    var body: some View {
        Text(text)
            .font(.caption2.weight(.semibold))
            .padding(.horizontal, 8)
            .padding(.vertical, 4)
            .background(tone.color.opacity(0.15), in: Capsule())
            .foregroundStyle(tone.color)
    }
}

/// Card wraps content in the app's standard surface.
struct Card<Content: View>: View {
    @ViewBuilder var content: Content

    var body: some View {
        content
            .padding(16)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Theme.cardBackground, in: RoundedRectangle(cornerRadius: 16))
    }
}

/// StatTile is one headline figure on the dashboard.
struct StatTile: View {
    let label: String
    let value: String
    let systemImage: String
    var tone: StatusTone = .info

    var body: some View {
        Card {
            VStack(alignment: .leading, spacing: 8) {
                HStack {
                    Image(systemName: systemImage)
                        .font(.footnote.weight(.semibold))
                        .foregroundStyle(tone.color)
                    Spacer()
                }
                Text(value)
                    .font(.title2.weight(.semibold))
                    .monospacedDigit()
                    .lineLimit(1)
                    .minimumScaleFactor(0.6)
                Text(label)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
    }
}

/// LoadFailure is the shared error state: one message and one retry.
struct LoadFailure: View {
    let message: String
    let retry: () -> Void

    var body: some View {
        VStack(spacing: 12) {
            Image(systemName: "exclamationmark.triangle")
                .font(.largeTitle)
                .foregroundStyle(Theme.warning)
            Text(message)
                .font(.subheadline)
                .multilineTextAlignment(.center)
                .foregroundStyle(.secondary)
            Button("Tekrar dene", action: retry)
                .buttonStyle(.borderedProminent)
        }
        .padding(32)
        .frame(maxWidth: .infinity)
    }
}

/// EmptyHint is shown when a list legitimately has nothing in it.
struct EmptyHint: View {
    let title: String
    var subtitle: String?
    var systemImage: String = "tray"

    var body: some View {
        VStack(spacing: 8) {
            Image(systemName: systemImage)
                .font(.largeTitle)
                .foregroundStyle(.tertiary)
            Text(title).font(.subheadline.weight(.medium))
            if let subtitle {
                Text(subtitle)
                    .font(.caption)
                    .multilineTextAlignment(.center)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(32)
        .frame(maxWidth: .infinity)
    }
}
