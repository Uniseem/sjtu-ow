export type ToneEdge = "bottom" | "left" | "all"
export type RGB = [number, number, number]
export type TonePalette = { bg: RGB; mid: RGB }

const SAMPLE_SIZE = 48
const MAX_LUMINANCE = 0.095
const MIN_LUMINANCE = 0.045
const TONE_KEY_RE = /^[a-z0-9-]+$/

function clamp(n: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, n))
}

function rgbToHsl(r: number, g: number, b: number): [number, number, number] {
  const rn = r / 255
  const gn = g / 255
  const bn = b / 255
  const max = Math.max(rn, gn, bn)
  const min = Math.min(rn, gn, bn)
  const l = (max + min) / 2
  const d = max - min
  if (d === 0) return [0, 0, l]
  const s = l > 0.5 ? d / (2 - max - min) : d / (max + min)
  let h = 0
  if (max === rn) h = (gn - bn) / d + (gn < bn ? 6 : 0)
  else if (max === gn) h = (bn - rn) / d + 2
  else h = (rn - gn) / d + 4
  return [h / 6, s, l]
}

function hslToRgb(h: number, s: number, l: number): RGB {
  if (s === 0) {
    const v = Math.round(clamp(l, 0, 1) * 255)
    return [v, v, v]
  }
  const q = l < 0.5 ? l * (1 + s) : l + s - l * s
  const p = 2 * l - q
  const hue2rgb = (t: number): number => {
    let x = t
    if (x < 0) x += 1
    if (x > 1) x -= 1
    if (x < 1 / 6) return p + (q - p) * 6 * x
    if (x < 1 / 2) return q
    if (x < 2 / 3) return p + (q - p) * (2 / 3 - x) * 6
    return p
  }
  return [
    Math.round(clamp(hue2rgb(h + 1 / 3), 0, 1) * 255),
    Math.round(clamp(hue2rgb(h), 0, 1) * 255),
    Math.round(clamp(hue2rgb(h - 1 / 3), 0, 1) * 255),
  ]
}

function linearChannel(c: number): number {
  const n = c / 255
  return n <= 0.03928 ? n / 12.92 : ((n + 0.055) / 1.055) ** 2.4
}

export function relativeLuminance(rgb: RGB): number {
  return 0.2126 * linearChannel(rgb[0]) + 0.7152 * linearChannel(rgb[1]) + 0.0722 * linearChannel(rgb[2])
}

export function buildTonePalette(h: number, s: number, l = 0.23): TonePalette {
  const deepS = s < 0.08 ? Math.min(s, 0.08) : clamp(s * 1.15, 0.34, 0.68)
  let deepL = clamp(l, 0.16, 0.27)
  let bg = hslToRgb(h, deepS, deepL)
  for (let i = 0; i < 10 && relativeLuminance(bg) > MAX_LUMINANCE; i++) {
    deepL *= 0.89
    bg = hslToRgb(h, deepS, deepL)
  }
  for (let i = 0; i < 6 && relativeLuminance(bg) < MIN_LUMINANCE; i++) {
    deepL *= 1.1
    bg = hslToRgb(h, deepS, deepL)
  }
  const midS = deepS < 0.08 ? deepS : clamp(deepS + 0.12, 0.42, 0.76)
  const mid = hslToRgb(h, midS, clamp(deepL * 1.72, 0.24, 0.42))
  return { bg, mid }
}

/**
 * Clamp any sampled RGB colour into a jewel-toned deep shade with WCAG AAA
 * contrast against white text (relative luminance <= 0.095, contrast >= 7.2:1).
 */
export function normalizeDeepTone(r: number, g: number, b: number): RGB {
  const [h, s, l] = rgbToHsl(clamp(r, 0, 255), clamp(g, 0, 255), clamp(b, 0, 255))
  return buildTonePalette(h, s, l).bg
}

export function samplePalette(
  data: Uint8ClampedArray,
  width: number,
  height: number,
  edge: ToneEdge,
): TonePalette | null {
  if (width <= 0 || height <= 0 || data.length < width * height * 4) return null
  const xStart = 0
  const xEnd = edge === "left" ? Math.max(1, Math.ceil(width * 0.45)) : width
  const yStart = edge === "bottom" ? Math.min(height - 1, Math.floor(height * 0.55)) : 0
  const yEnd = height

  let cosSum = 0
  let sinSum = 0
  let satSum = 0
  let weightSum = 0

  for (let y = yStart; y < yEnd; y++) {
    for (let x = xStart; x < xEnd; x++) {
      const idx = (y * width + x) * 4
      const a = data[idx + 3]
      if (a < 110) continue
      const r = data[idx]
      const g = data[idx + 1]
      const b = data[idx + 2]
      const [h, s, l] = rgbToHsl(r, g, b)
      const chroma = (Math.max(r, g, b) - Math.min(r, g, b)) / 255
      // Dampen pale peach skin tones (moderate chroma in warm peach hue) so hero armor/visors lead.
      const isPaleSkin = h > 0.015 && h < 0.12 && chroma < 0.56 && l > 0.3
      const skinFactor = isPaleSkin ? 0.08 : 1
      const lFactor = 1 - Math.min(0.75, Math.abs(l - 0.5) * 0.9)
      const weight = (0.08 + Math.pow(s, 1.45) * 3.4 * lFactor) * skinFactor
      const angle = h * Math.PI * 2
      cosSum += Math.cos(angle) * weight
      sinSum += Math.sin(angle) * weight
      satSum += s * weight
      weightSum += weight
    }
  }

  if (weightSum === 0) return null
  let h = Math.atan2(sinSum, cosSum) / (Math.PI * 2)
  if (h < 0) h += 1
  const meanS = satSum / weightSum
  return buildTonePalette(h, meanS, 0.23)
}

export function samplePixels(
  data: Uint8ClampedArray,
  width: number,
  height: number,
  edge: ToneEdge,
): RGB | null {
  return samplePalette(data, width, height, edge)?.bg ?? null
}

export function rgbCss(rgb: RGB): string {
  return `rgb(${rgb[0]} ${rgb[1]} ${rgb[2]})`
}

export function toneAttr(prefix: string, id: number): string {
  return `${prefix}-${id}`
}

const sampleCache = new Map<string, TonePalette>()
const toneRules = new Map<string, CSSStyleDeclaration>()
let siteSheet: CSSStyleSheet | null = null

function findSiteStylesheet(): CSSStyleSheet | null {
  if (siteSheet) return siteSheet
  if (typeof document === "undefined") return null
  const found = [...document.styleSheets].find((candidate) => {
    const owner = candidate.ownerNode
    try {
      return Boolean(
        candidate.href &&
          new URL(candidate.href).origin === location.origin &&
          owner instanceof HTMLLinkElement &&
          !owner.hasAttribute("data-site-font-css"),
      )
    } catch {
      return false
    }
  })
  if (found) siteSheet = found
  return found ?? null
}

function setToneRule(key: string, palette: TonePalette): void {
  if (!TONE_KEY_RE.test(key)) return
  const existing = toneRules.get(key)
  if (existing) {
    existing.setProperty("--tone-bg", rgbCss(palette.bg))
    existing.setProperty("--tone-mid", rgbCss(palette.mid))
    return
  }
  const sheet = findSiteStylesheet()
  if (!sheet) return
  try {
    const index = sheet.insertRule(`[data-tone="${key}"]{}`, sheet.cssRules.length)
    const decl = (sheet.cssRules[index] as CSSStyleRule).style
    decl.setProperty("--tone-bg", rgbCss(palette.bg))
    decl.setProperty("--tone-mid", rgbCss(palette.mid))
    toneRules.set(key, decl)
  } catch {
    // Keep the SSR fallback hue if the stylesheet rejects rule insertion.
  }
}

/**
 * Sample an avatar's dominant colour into a jewel-toned deep palette and write
 * `[data-tone="key"] { --tone-bg: ...; --tone-mid: ... }` into the same-origin
 * stylesheet via CSSOM (strict-CSP safe: zero inline styles).
 */
export function applyImageTone(img: HTMLImageElement | null, key: string, edge: ToneEdge = "all"): void {
  if (typeof window === "undefined" || typeof document === "undefined" || !img || !TONE_KEY_RE.test(key)) return

  const extract = () => {
    const src = img.currentSrc || img.getAttribute("src") || ""
    if (!src || !img.naturalWidth || !img.naturalHeight) return
    const cacheKey = `${src}|${edge}`
    const cached = sampleCache.get(cacheKey)
    if (cached) {
      setToneRule(key, cached)
      return
    }
    try {
      const canvas = document.createElement("canvas")
      canvas.width = SAMPLE_SIZE
      canvas.height = SAMPLE_SIZE
      const ctx = canvas.getContext("2d", { willReadFrequently: true })
      if (!ctx) return
      ctx.drawImage(img, 0, 0, SAMPLE_SIZE, SAMPLE_SIZE)
      const pixels = ctx.getImageData(0, 0, SAMPLE_SIZE, SAMPLE_SIZE)
      const sampled = samplePalette(pixels.data, SAMPLE_SIZE, SAMPLE_SIZE, edge)
      if (!sampled) return
      sampleCache.set(cacheKey, sampled)
      setToneRule(key, sampled)
    } catch {
      // Unreadable or tainted canvas falls back to SSR hue class silently.
    }
  }

  if (img.complete && img.naturalWidth > 0) extract()
  else img.addEventListener("load", extract, { once: true })
}
