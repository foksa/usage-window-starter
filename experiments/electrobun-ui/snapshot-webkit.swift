// WebKit reference screenshot for the fidelity comparison: renders a page in a
// WKWebView, 340x320, and writes a PNG at 2x. screenshots.sh builds the page from
// the panel body as the webview variant rendered it (panel-rendered.html) and the
// real src/panel/index.css and logos.
//
//   swiftc -O snapshot-webkit.swift -o <scratch>/snapshot-webkit
//   <scratch>/snapshot-webkit <page.html> <out.png> light|dark
import AppKit
import WebKit

let args = CommandLine.arguments
guard args.count == 4 else {
    FileHandle.standardError.write("usage: snapshot-webkit <page.html> <out.png> light|dark\n".data(using: .utf8)!)
    exit(2)
}
let page = URL(fileURLWithPath: args[1])
let out = URL(fileURLWithPath: args[2])
let dark = args[3] == "dark"

final class Shooter: NSObject, WKNavigationDelegate {
    let view: WKWebView
    init(_ view: WKWebView) { self.view = view }
    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        // let the mask images load and a frame be drawn
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) {
            let config = WKSnapshotConfiguration()
            config.rect = CGRect(x: 0, y: 0, width: 340, height: 320)
            config.snapshotWidth = 680
            webView.takeSnapshot(with: config) { image, error in
                guard let image, let tiff = image.tiffRepresentation, let rep = NSBitmapImageRep(data: tiff),
                      let png = rep.representation(using: .png, properties: [:]) else {
                    FileHandle.standardError.write("snapshot failed: \(String(describing: error))\n".data(using: .utf8)!)
                    exit(1)
                }
                try! png.write(to: out)
                exit(0)
            }
        }
    }
}

let app = NSApplication.shared
app.setActivationPolicy(.prohibited)
let window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 340, height: 320), styleMask: [.borderless], backing: .buffered, defer: false)
window.isOpaque = false
window.backgroundColor = .clear
let web = WKWebView(frame: NSRect(x: 0, y: 0, width: 340, height: 320))
web.setValue(false, forKey: "drawsBackground")
web.appearance = NSAppearance(named: dark ? .darkAqua : .aqua)
window.contentView = web
let shooter = Shooter(web)
web.navigationDelegate = shooter
web.loadFileURL(page, allowingReadAccessTo: page.deletingLastPathComponent())
DispatchQueue.main.asyncAfter(deadline: .now() + 15) {
    FileHandle.standardError.write("timeout\n".data(using: .utf8)!)
    exit(1)
}
app.run()
