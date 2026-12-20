import PorterKit
import SwiftUI
import UIKit

/// The status display on the router: the picture on it, and how it shows
/// things.
struct DisplayPage: View {
    @EnvironmentObject private var model: AppModel
    @State private var picture: UIImage? = nil
    @State private var refreshing = false

    private var settings: DisplaySettings {
        model.config?.system.display ?? DisplaySettings()
    }

    private var flipped: Binding<Bool> {
        Binding(
            get: { self.settings.isFlipped },
            set: { value in self.change { $0.flip = value } }
        )
    }

    private var showsJoin: Binding<Bool> {
        Binding(
            get: { self.settings.showsJoin },
            set: { value in self.change { $0.join = value } }
        )
    }

    /// Under the picture: when it last changed, or what went wrong.
    private var pictureNote: String {
        guard let display = model.status?.display else { return "" }
        if let error = display.error, !error.isEmpty {
            return error
        }
        guard let refreshed = display.refreshed, refreshed > 0 else {
            return "This is what the display shows."
        }
        return "This is what the display shows. It last changed " + relativeTimeInline(refreshed) + "."
    }

    var body: some View {
        Form {
            Section {
                DisplayPicture(image: picture)
                    .listRowInsets(EdgeInsets(top: 12, leading: 12, bottom: 12, trailing: 12))
            } footer: {
                Text(pictureNote)
            }
            Section {
                Toggle("Upside down", isOn: flipped)
            } footer: {
                Text("For a display mounted with its cable on the other side.")
            }
            Section {
                Toggle("Show how to join your Wi-Fi", isOn: showsJoin)
            } footer: {
                Text("The display shows a code to scan, the name of your Wi-Fi and its password. Anyone who can see the router can then join your Wi-Fi.")
            }
            Section {
                Button("Refresh now") { refresh() }
                    .disabled(refreshing)
            } footer: {
                Text("This clears faint traces of earlier pictures. The display flashes black and white for a few seconds while it does.")
            }
        }
        .navigationTitle("Display")
        .navigationBarTitleDisplayMode(.inline)
        .task { await loadPicture() }
        .onChange(of: model.status?.display?.refreshed) { _, _ in
            Task { await loadPicture() }
        }
        .refreshable { await loadPicture() }
    }

    private func change(_ edit: @escaping (inout DisplaySettings) -> Void) {
        Task {
            let ok: Bool = await model.update { cfg in
                var display: DisplaySettings = cfg.system.display ?? DisplaySettings()
                edit(&display)
                cfg.system.display = display
            }
            if ok {
                await loadPicture()
            }
        }
    }

    private func refresh() {
        refreshing = true
        Task {
            await model.attempt { connection in
                try await connection.refreshDisplay()
            }
            refreshing = false
        }
    }

    private func loadPicture() async {
        let found: DisplayPreview? = await model.fetchQuietly { try await $0.displayPreview() }
        if let data = found?.data, let image = UIImage(data: data) {
            picture = image
        }
    }
}

/// The display's picture pixel for pixel: scaled up without smoothing,
/// so that it looks as the panel does.
private struct DisplayPicture: View {
    let image: UIImage?

    var body: some View {
        ZStack {
            Rectangle()
                .fill(Color.white)
            if let image {
                Image(uiImage: image)
                    .interpolation(.none)
                    .resizable()
            } else {
                ProgressView()
            }
        }
        .aspectRatio(480.0 / 280.0, contentMode: .fit)
        .overlay(Rectangle().stroke(Color.secondary.opacity(0.4), lineWidth: 1))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text("The picture on the router's display"))
    }
}
