import AppKit

/// The oct logo (docs/images/logo.svg on main) drawn as a menubar template
/// image. It is drawn in code rather than shipped as a resource for the same
/// reason as ProviderLogo: the release tarball carries only the bare
/// OctMenubarApp executable, so a Bundle.module lookup would miss.
///
/// Template adaptation of the 128x128 SVG: colors collapse to one ink that
/// macOS tints per appearance; the gauge's gray "remaining" segments become
/// translucent, and the octagon outline is thickened so it survives the
/// downscale to menubar size.
enum OctStatusIcon {
    static let pointSize: CGFloat = 18

    static let image = makeImage(pointSize: pointSize, template: true)
    static let headerImage = makeImage(pointSize: 28, template: false)

    private static func makeImage(pointSize: CGFloat, template: Bool) -> NSImage {
        let size = NSSize(width: pointSize, height: pointSize)
        let image = NSImage(size: size, flipped: true) { rect in
            draw(in: rect, template: template)
            return true
        }
        image.isTemplate = template
        image.accessibilityDescription = "oct"
        return image
    }

    // Provider icon tuning, in viewBox units / color factors.
    private static let logoWidth: CGFloat = 72
    private static let trackAlpha: CGFloat = 0.3
    /// Dark menu bar: lift + scale * c per channel.
    private static let darkBarLift: CGFloat = 0.2
    private static let darkBarScale: CGFloat = 0.8
    /// Light menu bar: scale * c per channel.
    private static let lightBarScale: CGFloat = 0.7

    /// Provider variant: the provider's logo inside the octagon, whose outline
    /// gauges the remaining quota percentage (plain frame when unknown). A nil
    /// color yields a template image that macOS tints.
    static func providerImage(logo: NSImage, color: NSColor?, remaining: Double?, isDark: Bool) -> NSImage {
        let tint = color?.usingColorSpace(.sRGB).map { base in
            func channel(_ value: CGFloat) -> CGFloat {
                isDark ? darkBarLift + darkBarScale * value : lightBarScale * value
            }
            return NSColor(
                srgbRed: channel(base.redComponent),
                green: channel(base.greenComponent),
                blue: channel(base.blueComponent),
                alpha: 1
            )
        }
        let size = NSSize(width: pointSize, height: pointSize)
        let image = NSImage(size: size, flipped: true) { rect in
            drawProvider(in: rect, logo: logo, ink: tint ?? .black, remaining: remaining)
            return true
        }
        image.isTemplate = tint == nil
        image.accessibilityDescription = "oct"
        return image
    }

    private static func drawProvider(in rect: NSRect, logo: NSImage, ink: NSColor, remaining: Double?) {
        let scale = rect.width / viewBox
        let transform = AffineTransform(scale: scale)
        func stroke(_ path: NSBezierPath, _ color: NSColor) {
            path.lineWidth = outlineWidth * scale
            path.lineJoinStyle = .round
            path.transform(using: transform)
            color.setStroke()
            path.stroke()
        }

        if let remaining {
            stroke(polygon(octagon), ink.withAlphaComponent(trackAlpha))
            let points = trimmedPath(gaugeLoop, fraction: CGFloat(remaining) / 100)
            if let first = points.first {
                let gauge = NSBezierPath()
                gauge.move(to: first)
                for point in points.dropFirst() {
                    gauge.line(to: point)
                }
                stroke(gauge, ink)
            }
        } else {
            stroke(polygon(octagon), ink)
        }

        guard logo.size.width > 0, logo.size.height > 0,
              let context = NSGraphicsContext.current?.cgContext
        else { return }
        let fit = logoWidth * scale / max(logo.size.width, logo.size.height)
        let width = logo.size.width * fit
        let height = logo.size.height * fit
        let logoRect = NSRect(x: rect.midX - width / 2, y: rect.midY - height / 2, width: width, height: height)
        // Tint inside a transparency layer: the shared cached logo is only
        // drawn, never modified, and sourceIn cannot touch the outline.
        context.beginTransparencyLayer(auxiliaryInfo: nil)
        logo.draw(in: logoRect, from: .zero, operation: .sourceOver, fraction: 1, respectFlipped: true, hints: nil)
        ink.set()
        logoRect.fill(using: .sourceIn)
        context.endTransparencyLayer()
    }

    /// The octagon as a closed clockwise (on screen) loop from top center.
    static let gaugeLoop: [NSPoint] = {
        let top = NSPoint(x: 64, y: 13.2)
        // octagon[6] is the top edge's right end.
        return [top] + octagon[6...] + octagon[..<6] + [top]
    }()

    /// The leading part of a polyline covering `fraction` (clamped to 0...1)
    /// of its length; empty at zero so nothing gets stroked.
    static func trimmedPath(_ points: [NSPoint], fraction: CGFloat) -> [NSPoint] {
        guard fraction > 0, let first = points.first else { return [] }
        if fraction >= 1 { return points }
        let edges = zip(points, points.dropFirst()).map { start, end in
            (start: start, end: end, length: hypot(end.x - start.x, end.y - start.y))
        }
        var remaining = edges.reduce(0) { $0 + $1.length } * fraction
        var result = [first]
        for edge in edges {
            if remaining >= edge.length {
                result.append(edge.end)
                remaining -= edge.length
                continue
            }
            if remaining > 0 {
                let t = remaining / edge.length
                result.append(NSPoint(
                    x: edge.start.x + (edge.end.x - edge.start.x) * t,
                    y: edge.start.y + (edge.end.y - edge.start.y) * t
                ))
            }
            break
        }
        return result
    }

    private static let viewBox: CGFloat = 128
    private static let center = NSPoint(x: 64, y: 64)
    private static let ringRadius: CGFloat = 33
    private static let ringWidth: CGFloat = 16
    private static let outlineWidth: CGFloat = 9
    private static let remainingAlpha: CGFloat = 0.35

    private static let octagon: [NSPoint] = [
        NSPoint(x: 114.8, y: 85.0), NSPoint(x: 85.0, y: 114.8),
        NSPoint(x: 43.0, y: 114.8), NSPoint(x: 13.2, y: 85.0),
        NSPoint(x: 13.2, y: 43.0), NSPoint(x: 43.0, y: 13.2),
        NSPoint(x: 85.0, y: 13.2), NSPoint(x: 114.8, y: 43.0),
    ]

    private static let star: [NSPoint] = [
        NSPoint(x: 64.0, y: 47.0), NSPoint(x: 67.3, y: 60.7),
        NSPoint(x: 81.0, y: 64.0), NSPoint(x: 67.3, y: 67.3),
        NSPoint(x: 64.0, y: 81.0), NSPoint(x: 60.7, y: 67.3),
        NSPoint(x: 47.0, y: 64.0), NSPoint(x: 60.7, y: 60.7),
    ]

    /// Gauge segments as SVG (y-down) center angles in degrees; each spans
    /// ~40 degrees with a ~5 degree gap. The first five are "used" (teal in
    /// the SVG), the last three "remaining" (gray).
    private static let usedSegmentCenters: [CGFloat] = [67.5, 112.5, 157.5, 202.5, 247.5]
    private static let remainingSegmentCenters: [CGFloat] = [292.5, 337.5, 22.5]
    private static let segmentHalfSpan: CGFloat = 20.1

    private static func draw(in rect: NSRect, template: Bool) {
        let scale = rect.width / viewBox
        let transform = AffineTransform(scale: scale)
        let ink = template ? NSColor.black : NSColor(srgbRed: 56/255, green: 225/255, blue: 198/255, alpha: 1)
        let remaining = template ? ink.withAlphaComponent(remainingAlpha)
            : NSColor(srgbRed: 70/255, green: 83/255, blue: 106/255, alpha: 1)

        let outline = polygon(octagon)
        // transform(using:) moves points only, so widths are scaled by hand.
        outline.lineWidth = (template ? outlineWidth : 5) * scale
        outline.lineJoinStyle = .round
        outline.transform(using: transform)
        ink.setStroke()
        outline.stroke()

        for centerAngle in usedSegmentCenters {
            strokeSegment(centerAngle: centerAngle, color: ink, scale: scale, transform: transform)
        }
        for centerAngle in remainingSegmentCenters {
            strokeSegment(centerAngle: centerAngle, color: remaining, scale: scale, transform: transform)
        }

        let spark = polygon(star)
        spark.transform(using: transform)
        (template ? ink : NSColor.white).setFill()
        spark.fill()
    }

    /// Arcs are sampled as polylines in SVG coordinates so the y-down
    /// (flipped) drawing needs no arc-direction bookkeeping.
    private static func strokeSegment(centerAngle: CGFloat, color: NSColor, scale: CGFloat, transform: AffineTransform) {
        let path = NSBezierPath()
        let steps = 16
        let start = centerAngle - segmentHalfSpan
        let span = segmentHalfSpan * 2
        for step in 0...steps {
            let radians = (start + span * CGFloat(step) / CGFloat(steps)) * .pi / 180
            let point = NSPoint(x: center.x + ringRadius * cos(radians), y: center.y + ringRadius * sin(radians))
            if step == 0 {
                path.move(to: point)
            } else {
                path.line(to: point)
            }
        }
        path.lineWidth = ringWidth * scale
        path.lineCapStyle = .butt
        path.transform(using: transform)
        color.setStroke()
        path.stroke()
    }

    private static func polygon(_ points: [NSPoint]) -> NSBezierPath {
        let path = NSBezierPath()
        guard let first = points.first else { return path }
        path.move(to: first)
        for point in points.dropFirst() {
            path.line(to: point)
        }
        path.close()
        return path
    }
}
