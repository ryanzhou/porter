import PorterKit
import SwiftUI
import UIKit

/// The games and apps the router comes with, to play on its display.
/// Everything shown here is what the router says it has, pictures
/// included.
struct AppsPage: View {
    @EnvironmentObject private var model: AppModel
    @State private var apps: [RouterApp] = []
    @State private var loaded = false
    /// The app being started or ended, until the router has answered.
    @State private var busy: String? = nil

    private let columns: [GridItem] = [GridItem(.adaptive(minimum: 150), spacing: 14)]

    private var runningID: String { model.status?.app?.id ?? "" }

    private var running: RouterApp? { apps.first(where: { $0.id == runningID }) }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                if let running {
                    RunningApp(app: running, url: model.status?.app?.link, busy: busy != nil) { stop() }
                } else {
                    Text("Pick one and it starts on the router's display. Your children then play on any phone or tablet by scanning the code it shows, without this app and without internet.")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }
                LazyVGrid(columns: columns, spacing: 14) {
                    ForEach(Array(apps.enumerated()), id: \.element.id) { item in
                        Button {
                            start(item.element)
                        } label: {
                            AppCard(app: item.element, tint: AppCard.tints[item.offset % AppCard.tints.count], starting: busy == item.element.id)
                        }
                        .buttonStyle(.plain)
                        .disabled(busy != nil || item.element.id == runningID)
                    }
                }
                if loaded && apps.isEmpty {
                    Text("The router's games could not be loaded. Pull down to try again.")
                        .foregroundStyle(.secondary)
                }
            }
            .padding()
        }
        .background(Color(uiColor: .systemGroupedBackground))
        .navigationTitle("Games & apps")
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        let found: [RouterApp]? = await model.fetchQuietly { try await $0.apps() }
        if let found {
            apps = found
        }
        loaded = true
    }

    private func start(_ app: RouterApp) {
        busy = app.id
        Task {
            await model.attempt { connection in
                try await connection.startApp(id: app.id)
            }
            await model.refreshStatus()
            busy = nil
        }
    }

    private func stop() {
        busy = runningID
        Task {
            await model.attempt { connection in
                try await connection.stopApp()
            }
            await model.refreshStatus()
            busy = nil
        }
    }
}

/// An app in the gallery.
private struct AppCard: View {
    let app: RouterApp
    let tint: Color
    let starting: Bool

    static let tints: [Color] = [
        Color(red: 1.0, green: 0.82, blue: 0.43),
        Color(red: 0.56, green: 0.84, blue: 0.91),
        Color(red: 0.97, green: 0.66, blue: 0.72),
        Color(red: 0.68, green: 0.87, blue: 0.56),
    ]

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            ZStack {
                RoundedRectangle(cornerRadius: 16)
                    .fill(tint)
                if starting {
                    ProgressView()
                } else {
                    AppIcon(app: app)
                        .padding(18)
                }
            }
            .aspectRatio(1, contentMode: .fit)
            Text(app.name)
                .font(.headline)
            Text(app.about)
                .font(.footnote)
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.leading)
            Spacer(minLength: 0)
        }
        .padding(12)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 22))
        .accessibilityElement(children: .combine)
    }
}

/// An app's picture, black on whatever is behind it.
private struct AppIcon: View {
    let app: RouterApp

    var body: some View {
        if let data = app.iconData, let image = UIImage(data: data) {
            Image(uiImage: image)
                .resizable()
                .scaledToFit()
                .blendMode(.multiply)
                .accessibilityHidden(true)
        }
    }
}

/// What is on the display now, and how to get at it.
private struct RunningApp: View {
    let app: RouterApp
    let url: URL?
    let busy: Bool
    let stop: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(app.name + " is on the display")
                .font(.title3.weight(.semibold))
            Text("Scan the code on the display with a phone or tablet that is on your Wi-Fi. Several can play together. The display goes back to the status when nobody has played for ten minutes.")
                .font(.subheadline)
                .foregroundStyle(.secondary)
            if let url {
                Link(destination: url) {
                    Label("Play on this phone", systemImage: "play.fill")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.large)
            }
            Button {
                stop()
            } label: {
                Text("Stop")
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.bordered)
            .controlSize(.large)
            .disabled(busy)
        }
        .padding(16)
        .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 22))
    }
}
