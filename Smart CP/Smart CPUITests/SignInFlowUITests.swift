import XCTest

/// Walks the app the way an operator does: connect, read the dashboard, open a
/// pending order, open a ticket. It needs a Smart CP instance on
/// localhost:8099 and skips when one is not running.
final class SignInFlowUITests: XCTestCase {
    private let site = "http://localhost:8099"
    private let username = "admin@smartcp.local"
    private let password = "SmokeTest!2026"

    override func setUpWithError() throws {
        continueAfterFailure = false
        try XCTSkipUnless(serverIsUp(), "localhost:8099 üzerinde sunucu yok")
    }

    private func serverIsUp() -> Bool {
        guard let url = URL(string: "\(site)/api/v1/health") else { return false }
        var request = URLRequest(url: url)
        request.timeoutInterval = 3
        let done = XCTestExpectation(description: "health")
        var ok = false
        URLSession.shared.dataTask(with: request) { _, response, _ in
            ok = (response as? HTTPURLResponse)?.statusCode == 200
            done.fulfill()
        }.resume()
        _ = XCTWaiter().wait(for: [done], timeout: 5)
        return ok
    }

    private func capture(_ app: XCUIApplication, _ name: String) {
        let shot = XCTAttachment(screenshot: app.screenshot())
        shot.name = name
        shot.lifetime = .keepAlways
        add(shot)
    }

    /// iOS offers to save the password after a sign-in. The sheet is drawn by
    /// another process but appears inside the app's element tree, and it blocks
    /// every tap underneath it until dismissed.
    private func dismissPasswordSheet(_ app: XCUIApplication) {
        let sheet = app.sheets.firstMatch
        guard sheet.waitForExistence(timeout: 10) else { return }
        for label in ["Sonra", "Not Now", "Şimdi Değil"] {
            let button = sheet.buttons[label]
            if button.exists {
                button.tap()
                break
            }
        }
        // Taps made while the sheet animates away are swallowed.
        _ = sheet.waitForNonExistence(timeout: 5)
    }

    /// Switching tabs can lose a tap to an in-flight animation, so it is
    /// confirmed by the destination's own navigation title.
    @discardableResult
    private func switchTab(_ app: XCUIApplication, _ tab: String, title: String) -> Bool {
        for _ in 0..<3 {
            app.tabBars.buttons[tab].tap()
            if app.navigationBars[title].waitForExistence(timeout: 8) { return true }
        }
        return false
    }

    func testSignsInAndOpensRecords() throws {
        let app = XCUIApplication()
        app.launch()

        // A previous run may have left a stored session; disconnect so the
        // flow always starts at the login form.
        let settingsTab = app.tabBars.buttons["Ayarlar"]
        if settingsTab.waitForExistence(timeout: 5) {
            settingsTab.tap()
            app.buttons["Bağlantıyı kes"].tap()
            let confirm = app.sheets.buttons["Bağlantıyı kes"]
            if confirm.waitForExistence(timeout: 5) { confirm.tap() }
        }

        let siteField = app.textFields["panel.ornek.com"]
        XCTAssertTrue(siteField.waitForExistence(timeout: 10), "giriş formu açılmadı")
        capture(app, "01-giris")

        siteField.tap()
        siteField.typeText(site)

        let userField = app.textFields["kullanıcı adı veya e-posta"]
        userField.tap()
        userField.typeText(username)

        let passwordField = app.secureTextFields.firstMatch
        passwordField.tap()
        passwordField.typeText(password)

        app.buttons["Giriş yap"].tap()

        dismissPasswordSheet(app)

        let panelTab = app.tabBars.buttons["Panel"]
        XCTAssertTrue(panelTab.waitForExistence(timeout: 20), "panel açılmadı")
        // The dashboard's own heading proves data arrived, not just the shell.
        XCTAssertTrue(app.staticTexts["Bugünkü tahsilat"].waitForExistence(timeout: 15))
        capture(app, "02-panel")

        XCTAssertTrue(switchTab(app, "Siparişler", title: "Siparişler"))
        let orders = app.cells.firstMatch
        XCTAssertTrue(orders.waitForExistence(timeout: 15), "sipariş listesi boş kaldı")
        capture(app, "03-siparisler")

        orders.tap()
        XCTAssertTrue(app.navigationBars.firstMatch.waitForExistence(timeout: 10))
        capture(app, "04-siparis-detay")
        app.navigationBars.buttons.element(boundBy: 0).tap()

        XCTAssertTrue(switchTab(app, "Destek", title: "Destek"))
        let tickets = app.cells.firstMatch
        XCTAssertTrue(tickets.waitForExistence(timeout: 15), "talep listesi boş kaldı")
        capture(app, "05-talepler")

        tickets.tap()
        XCTAssertTrue(app.navigationBars.firstMatch.waitForExistence(timeout: 10))
        capture(app, "06-talep-detay")
        app.navigationBars.buttons.element(boundBy: 0).tap()

        XCTAssertTrue(switchTab(app, "Müşteriler", title: "Müşteriler"))
        XCTAssertTrue(app.cells.firstMatch.waitForExistence(timeout: 15))
        capture(app, "07-musteriler")

        XCTAssertTrue(switchTab(app, "Ayarlar", title: "Ayarlar"))
        XCTAssertTrue(app.staticTexts["Bağlantı"].waitForExistence(timeout: 10))
        capture(app, "08-ayarlar")
    }
}
