import SwiftUI

@main
struct SerpentmasterApp: App {
    @StateObject private var model = AppModel()

    var body: some Scene {
        WindowGroup { RootView().environmentObject(model) }
    }
}
