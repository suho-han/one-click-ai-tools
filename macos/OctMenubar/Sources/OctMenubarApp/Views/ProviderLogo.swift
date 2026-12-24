import AppKit

/// Provider service logos shown where the status dot used to sit on each
/// provider card. Each PNG (128x128, alpha) is embedded as base64 in source
/// rather than declared as SwiftPM resources: the release tarball ships the
/// bare OctMenubarApp executable with no sidecar resource bundle (see the
/// Swift menubar helper step in .github/workflows/release.yml), so a
/// Bundle.module lookup would silently miss in production. Source mirrors the
/// source assets at internal/ui/assets/icons; from kimi on, they are the icons
/// inside docs/images/logos, rendered black-with-alpha.
enum ProviderLogo {
    /// Decoded logo for a provider display name, or nil when the provider has
    /// no logo asset (callers fall back to the status dot). Matching follows
    /// the same lowercase-substring rules as ProviderCard.compactLabel so
    /// account rows like "codex:personal" resolve like their parent provider.
    static func image(for providerName: String) -> NSImage? {
        guard let asset = asset(for: providerName) else {
            return nil
        }
        return image(for: asset)
    }

    private static func asset(for providerName: String) -> LogoAsset? {
        let name = providerName.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if name.contains("claude") {
            return .claudecode
        }
        if name.contains("commandcode") || name.contains("command code") {
            return .commandcode
        }
        if name.contains("codex") || name.contains("openai") {
            return .codex
        }
        if name.contains("antigravity") || name.contains("gemini") || name == "agy" {
            return .geminicli
        }
        if name.contains("cursor") {
            return .cursor
        }
        if name.contains("copilot") || name.contains("github") {
            return .githubcopilot
        }
        if name.contains("opencode") {
            return .opencode
        }
        if name.contains("kimi") {
            return .kimi
        }
        if name.contains("qwen") {
            return .qwen
        }
        if name.contains("minimax") || name == "mmx" {
            return .minimax
        }
        if name.contains("zai") || name.contains("z.ai") {
            return .zai
        }
        if name.contains("deepseek") {
            return .deepseek
        }
        if name.contains("openrouter") {
            return .openrouter
        }
        if name.contains("grok") {
            return .grok
        }
        return nil
    }

    private enum LogoAsset: String, CaseIterable {
        case claudecode, commandcode, codex, cursor, geminicli, githubcopilot, opencode, kimi, qwen, minimax
        case zai, deepseek, openrouter, grok
    }

    /// Images decode once into an immutable map: card bodies re-evaluate on
    /// every refresh, and NSImage(data:) would re-decode the PNG each call
    /// otherwise. The payloads together are ~30 KB, so eager decoding is
    /// free — and a `let` keeps the cache concurrency-safe under Swift 6.
    /// Source PNGs are black-with-alpha (matching the existing icon assets),
    /// so they're marked template: macOS re-tints them per appearance, keeping
    /// the logos visible on the card in dark mode.
    private static let images: [LogoAsset: NSImage] = {
        var map: [LogoAsset: NSImage] = [:]
        for asset in LogoAsset.allCases {
            let data = Data(base64Encoded: pngData(for: asset)) ?? Data()
            let image = NSImage(data: data) ?? NSImage()
            image.isTemplate = true
            map[asset] = image
        }
        return map
    }()

    private static func image(for asset: LogoAsset) -> NSImage {
        images[asset] ?? NSImage()
    }

    private static func pngData(for asset: LogoAsset) -> String {
        switch asset {
        case .claudecode: return claudecodePNG
        case .commandcode: return commandcodePNG
        case .codex: return codexPNG
        case .cursor: return cursorPNG
        case .geminicli: return geminicliPNG
        case .githubcopilot: return githubcopilotPNG
        case .opencode: return opencodePNG
        case .kimi: return kimiPNG
        case .qwen: return qwenPNG
        case .minimax: return minimaxPNG
        case .zai: return zaiPNG
        case .deepseek: return deepseekPNG
        case .openrouter: return openrouterPNG
        case .grok: return grokPNG
        }
    }

    private static let claudecodePNG =
        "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" +
        "a/7b/gfLsWJNYUTRYgAAAABJRU5ErkJggg=="

    private static let codexPNG =
        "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" +
        "rAAAAABJRU5ErkJggg=="

    private static let cursorPNG =
        "iVBORw0KGgoAAAANSUhEUgAAAIAAAACACAYAAADDPmHLAAAC10lEQVR4nO3cMW7bQBBG4SWQQl2czi7lVFET3SD2jXKU3MjK" +
        "DeRGqWKVchencxGAmYU6ewANtVjv0v/7AGK38EAA/ahCBDkkSCMAcQQgjgDEEYA4AhBHAOIIQBwBiCMAcQQgjgDEEYA4AhBH" +
        "AOIIQFxxALuHx9GWGRh/rq6vblLA7uGwsVPzLc3A6vpysOVsRcMZAbRFAGEE4CkazgigLQIIIwBP0XBGAG0RQBgBeIqGMwJo" +
        "iwDCCMBTNJwRQFtzCuCv/RO2trYxDtvV58vvtjtp9/vxRxrGtW0bGfJnf7TjpBkFEL8C1U35BiKAd4gAxBGAOAIQRwDiCEAc" +
        "AYgjAHEEII4AxBGAOAIQRwDiCEAcATj2+z8Xz+nfV9t2b5E+3C+Xn55sexYCcPzaH27GcbizbfeGYbz9srzapDMRgIMAfATQ" +
        "IQJwEUAUATgIwEcAHSIAFwFEEYCDAHwE0CECcBFAFAE4CMBHAB0iABcBRBGAgwB8BNAhsQAOmxQx4fl8j1QAE95PUHJRZYMd" +
        "s6AUwFsigAoIoAICqIMAKiCACgigDgKogAAqIIA6CKACAqiAAOoggAqkArB7AXe2nDame34Kjjn+FJxCj8HZvYBbW8422FHE" +
        "AhhtCeBmUNTx/spsbgYRwEsE4CKAKAJwEICPADpEAC4CiCIABwH4CKBDBOAigCgCcBCAjwA6RAAuAogiAAcB+AigQwTgIoAo" +
        "AnAcXxX7vLZt9xZpseVVsa+UBaCEAMQRgDgCEEcA4ghAHAGIIwBxBCCOAMQRgDgCEEcA4ghAHAGIe5cB2B892YdtbdvGhPcT" +
        "THk+vwY7V2s7Vxe2PWk2AbQX/waacgW2RgBhBOApGs4IoC0CCCMAT9FwRgBtEUAYAXiKhjMCaIsAwgjAUzScEUBbBBBGAJ6i" +
        "YcwfAYgjAHEEII4AxBGAOAIQRwDiCEAcAYgjAHEEII4AxBGAOAIQRwDi/gMYvsO9wWcFOAAAAABJRU5ErkJggg=="

    private static let geminicliPNG =
        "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" +
        "UCMAAAAASUVORK5CYII="

    private static let githubcopilotPNG =
        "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"

    private static let opencodePNG =
        "iVBORw0KGgoAAAANSUhEUgAAAIAAAACACAYAAADDPmHLAAACaElEQVR4nO3dMU4bURhF4Rl5DxEpQ6QUbsIOQnaUnYQdATuA" +
        "xkhI4BIEDfTA4wELYJDmavg555PQvMrC16eyLc84CM0A4AwAzgDgDADOAOAMAM4A4AwAzgDgDADOAOAMAM4A4AwAzgDgDADO" +
        "AOAMAM4A4AwAzgDgDADOAOAMAM4A4AwAzgDgDADOAOAMAM4A4AwAzgDgDADOAOAMAC4SwObi+qA/8u9+/PTWuzt/++Vd59ub" +
        "vYf29L8fl9GG0/XPnX/9NKux/81uc3l11B/6z1BAD2Dsl3edba/2WxsP+3Eh7Xi9+31/mNmkJ/9RBpBgABEGEGAACQYQYQAB" +
        "BpBgABEGEGAACQYQYQABBpDwRQOY+gIoIzK+AdQRGd8A6oiMbwB1RMY3gDoi4xtAHZHxDaCOyPgGUEdkfAOoIzK+AdQRGb9S" +
        "AGfb20n/59JWQ7v/9ePbST/OKjJ+pQA2l9etXwrws4AIAwgwgAQDiDCAAANIMIAIAwgwgAQDiDCAAANIMIAIAwioFMDLt32H" +
        "AlbD6s63gjW7yPgGUEdkfAOoIzK+AdQRGd8A6oiMbwB1RMY3gDoi4xtAHZHxDaCOyPgGUEdk/I8EsLSpAb68ZewPRExkAAkG" +
        "EGEAAQaQYAARBhBgAAkGEGEAAQaQYAARBhBgAAmVAni9aVTb68dPb+qobzeNejzox2W08aTMTaNUhwHAGQCcAcAZAJwBwBkA" +
        "nAHAGQCcAcAZAJwBwBkAnAHAGQCcAcAZAJwBwBkAnAHAGQCcAcAZAJwBwBkAnAHAGQCcAcAZAJwBwBkAnAHAGQCcAcAZAJwB" +
        "wBkA3DNZdNKQZKxebAAAAABJRU5ErkJggg=="

    private static let commandcodePNG =
        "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" +
        "RK5CYII="

    private static let kimiPNG =
        "iVBORw0KGgoAAAANSUhEUgAAAIAAAACACAQAAABpN6lAAAAE+klEQVR42u2dfYgVVRiHn7vfrrRRYETSB4VipFRSUhEFBlsZWmZb" +
        "mmUflqu1WZssrpWstqnYtpS0hWUsxaKSSRZruUm4UCRWRoWJFCFRaZJurG3tuh93pj9U9qu9d965M2fmnnN+71/33rPvzO+5M3fO" +
        "eeecWdBdl1LDHtrpo52vWMlEDNJYmnBwB4XDZs43w/61/DHE/On4k+v1t38F/45g38Wli6v1tl/Crynsu7gc4iydAaxOY9/F5SV9" +
        "7Y9Oefj3nwYlkKMlgJsp9tCqiGm6ApjqvZ2eAC7y3k5PAMUe2xXoCsCr/jIdwHemA2g2G8D3fGs2gGowGcAbtOhrblfabvB28k82" +
        "NfEIcKhjBr0nX+Slbd5AaYpPj3E7R0PYycU87vnL2cucIe8cH7FtNx9Rww/9byTSpk+m2ZGZfBC4/SpeFPb8uga9vpB5FAz73v/m" +
        "J1r5R7oz6c6mWYHbX+phKDswVod7xqgGUC20vzbsnwy1AJ4R2l8T/m+mSgDPCe2vUnHRUAdgudB+rZqrpioAK4T2n1fVbVADoFZo" +
        "v0Zdv0kFgFVC+8tVdhzDB7BGaP9ZtT3nsAGsFdpfpnroEC6AOqH9perHTmECqBfar4pi8BgegJeF9pdEM3oOC8A6of3KqMoH4QB4" +
        "VWj/yejqJ8EDSNAgtP9ElAWkoAEkeF1ovyLaClqwABKsF5l3eCzqEmKQABK8KbS/MPoaanAAErwltL8gDkXkoADk0Ci0/0g8qujB" +
        "AMjhbaH9h+NyGyEIADm8I7Kf5CHQB0AuTUL7D4A+AHLZKLR/P+gDIJfNIvt9zAV9AOTxrtD+vaAPgDy2CO3PBn0A5LFVZL+Xu0Ef" +
        "APm8L7RfBvoAyGeb0P4s0AdAAR+K7PcwE/QBUECz0P4doA+AQraL7HczA/QBUMjHQvvTQR8ARewQ2T/BbaAPgCI+Edq/FfQBMIqd" +
        "Ivtd3AJ6ALgLKOZT4XW/FHQB0ECJh6mpg6MZ9AHgDludmz5+51ydAPiJI9lzErghhUPd6RnbZgJwcdnLOLMBuHTEqwCqHoCLyyZK" +
        "zAbgcpBrzAbg0suyuK5ecZXFLsaaDcDlWByrA67iaKDIbAAu+7jMbAAunXGYGZI5gGom8Lnvv97G2dkNoPLUzdEXSPrM8Bs3Zi+A" +
        "pxj4pI7DPrMkqfWwtDOGABYPyTFGWC4dGLs9PxEkNgAq/neGWBU9PhG0c0/2AEg1sXEKB30fB42MzgYADotS5jpTOGNgYPzI5LgD" +
        "cCj3kK+cTp8Iunnaw2LvyAA4POox40T2+z4OdnBOPAE4zEey3H1DBuXUO+MHIOljXudsjvuG0KKylujF/oO+Ml/C1xkUUJqYFA8A" +
        "Seb5zp1PvY/bKv3RSjljogaQ6RL2aRzNaOTYx5esYw5nRHlzNDOdR2sAQ+gt/jYeh0LkYW5iBckMs1yQvQDAYSVTORTFpuNTiv6M" +
        "y9luMgBoYzqV9JgLAOAVruNnkwHAN0xmk8kAoIO5zKfTXAAAjVzFPpMBwAGmsN5kAHCCRZTRbi4AgK1cyRcmA4BfuIEKOswFAA6v" +
        "MZ4NGY8WshYAwBEWMImNwUPIpoeqHuA+xlNPG7GbLK1WhZTx3rDi+p6wNtedBkBUaz5GUUodu+k6tR87/aVJf6NhYcr/19DGElWd" +
        "VkZaoDmBcVxMC/uxsrKysrKysrKysrKysrKysrKysrJKrf8AK8Df01eBzPkAAAAASUVORK5CYII="

    private static let qwenPNG =
        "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"

    private static let minimaxPNG =
        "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" +
        "RU5ErkJggg=="

    private static let zaiPNG =
        "iVBORw0KGgoAAAANSUhEUgAAAIAAAACACAQAAABpN6lAAAAEOElEQVR42u2d52+OURjGL7PUCq1YIUbUjlEkDcqHJmYiYkdCzRgN" +
        "FUQJFZsYIcSIWTG/WEVCKBJCEaskqK21WpvGqPIHyLl94DrnTs65+vF8uO7rvc/9Pk9/75PnAEFBQUFBQUFBQX6qmLhaEr1RnFzB" +
        "dWQb11oihuz+SV5ehF/kv8eobHSvhXy6/zApfgJ+ku1/IM7oXgJn6fG3S/Gr4QW9gBTBfwHd/R7KS98NJ+gFHBe+gbrQd99XtJb6" +
        "n0KP/wLVjO5VkUv3Hy/Fj8MPsv1PJAi77xg9/kEpfmU8phewUPCfTnd/iirSB7CfXsA5lDC6t8d3snshOkjxJ9Djv0Fto3slPHR6" +
        "7UFLfKUX0Fvw30d3Pynd25bDHXoBq4X44+jur1Bd6n8avYCriDC6N0cB2b0IXaX4Q+nxP6Kh0T0St51eexCDT/QChgj+2+juF1DS" +
        "bB+Ba/QCtgrxB9Hd36GuxANihDuz/6NfSEOBYa0hrqAi2b8v9muFMqVxmd7/NZqp1Gp6/Bsoozd+L3r8z2isN74N7JWoN74N7JWm" +
        "efrnu8VersXHXt9k7OVW0Raw1wTNP8gcpcc/pHn6p7nGXm7VzgL26qg3fkU8oPd/hubtv5ce/xT9J91/0FjX2MutmrnGXm5VFrfo" +
        "/V+sefq30ONflLCXaznDXjrUAB/oH0A/vfFLWcBeazVP/yp6/JuasVdPFJHjf9GNvfLcPu3lGnudocffqXn659HjZ6OC3vidLWCv" +
        "Nn5jryTN2OuI39hrKj3+s4C9vMZeMwP2Uqsx9PivUcNv7NXNb+y1RPP0b7aAvUrpjT+QHv+9ZuxV33fsdYkef53m6V/pN/bqYQF7" +
        "NdEbv6YF7JWoN35xC9hrl+bpn+s79ir0G3vl0Ps/0W/sdVjz9E+xgL2i9MZvi2907NVJM/a6T+//LM3bfw89foZm7DXab+zVNGAv" +
        "dv+Xap7+TfT4mZqx1wAL2Kue39irv9/Ya73m6V9Bj5+FsgF7eYy9hmvGXqfp8Xdrnv45fmOveAvYK1Zv/CgL2GuS5u2f7jf2mhyw" +
        "Fxt7xeuNX8EC9pqtefvv9ht7jbKAvWpqxl5f6Niru2bslUXv/zLN07/RD+xVzIi99pGdP6A1HhnWWtAfg/4oP29QD+/p/R8A80td" +
        "n9DdB8vYK5NewAbB/wDdfbO8PZY7xV5JdPfbiJTid7eAvZoa3VvRX+pagOYy9npN78BIo3t53KW7j5GxV4ZT7LWD7v6Xa1sqvYD7" +
        "Avbiv9T1ISrpxV6N8Jns/h3tZez1jN6BZLh8qesU19grXXBfS3c/Jh8ok0wvIEfAXn3o7rmIluLHOsVedfAW7OMcusjYK5vegVSY" +
        "zzI6T3ef6xp7nRawF/8so7PCcQ4ARtALyBOwVwL9xjsftSAepvVS+Mf0/+gOnhvXCjGQ7p6LoKCgoKCgoKCgoD/0GxCn1s0fBIJZ" +
        "AAAAAElFTkSuQmCC"

    private static let deepseekPNG =
        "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"

    private static let openrouterPNG =
        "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" +
        "FhYWFhb+wn8lbY5KZumEwAAAAABJRU5ErkJggg=="

    private static let grokPNG =
        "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" +
        "eAAAAABJRU5ErkJggg=="
}
