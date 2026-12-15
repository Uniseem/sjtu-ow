import { describe, expect, test } from "vitest"
import { NAV } from "./sections"
import {
  consumeSeamSnapshot,
  hasNightTopCurtain,
  isViewportAtTop,
  seamOf,
  writeSeamSnapshot,
  type StoredSeamSnapshot,
} from "./seams"
import { render } from "./entry-server"

function memoryStorage() {
  const map = new Map<string, string>()
  return {
    getItem: (k: string) => map.get(k) ?? null,
    setItem: (k: string, v: string) => {
      map.set(k, v)
    },
    removeItem: (k: string) => {
      map.delete(k)
    },
  }
}

describe("route diagonal seams & top-of-page continuous morph (352/353)", () => {
  test("adjacent main navigation sections strictly alternate direction and shift seam colour", () => {
    const sections = NAV.filter((item) => item.to !== "/")
    expect(sections.length).toBeGreaterThanOrEqual(4)
    const specs = sections.map((item) => seamOf(item.to))

    for (const spec of specs) {
      expect(spec.dir === "a" || spec.dir === "b").toBe(true)
      expect(spec.seamColor).toMatch(/^#[0-9a-f]{6}$/i)
      expect(spec.glintColor).toMatch(/^#[0-9a-f]{6}$/i)
      expect(spec.surfaceColor).toMatch(/^#[0-9a-f]{6}$/i)
      if (spec.dir === "a") {
        expect(spec.leftRem).toBeGreaterThan(0)
        expect(spec.rightRem).toBe(0)
      } else {
        expect(spec.leftRem).toBe(0)
        expect(spec.rightRem).toBeGreaterThan(0)
      }
    }

    for (let i = 1; i < specs.length; i += 1) {
      expect(specs[i]!.dir, `${sections[i - 1]!.to} -> ${sections[i]!.to}`).not.toBe(specs[i - 1]!.dir)
      expect(specs[i]!.seamColor, `${sections[i - 1]!.to} -> ${sections[i]!.to} colour`).not.toBe(specs[i - 1]!.seamColor)
    }
  })

  test("same-direction main sections have distinct heights so same-direction jumps still ease", () => {
    const sections = NAV.filter((item) => item.to !== "/").map((item) => seamOf(item.to))
    const aHeights = sections.filter((s) => s.dir === "a").map((s) => s.leftRem)
    const bHeights = sections.filter((s) => s.dir === "b").map((s) => s.rightRem)
    expect(new Set(aHeights).size).toBe(aHeights.length)
    expect(new Set(bHeights).size).toBe(bHeights.length)
  })

  test("detail routes reverse direction and shift colour relative to their parent list route", () => {
    expect(seamOf("/tournaments/42/").dir).not.toBe(seamOf("/tournaments/").dir)
    expect(seamOf("/tournaments/42/signup/").dir).not.toBe(seamOf("/tournaments/42/").dir)
    expect(seamOf("/news/match-report/").dir).not.toBe(seamOf("/news/").dir)
    expect(seamOf("/news/match-report/").seamColor).not.toBe(seamOf("/news/").seamColor)
    expect(seamOf("/members/12/").dir).not.toBe(seamOf("/members/").dir)
    expect(seamOf("/members/12/").seamColor).not.toBe(seamOf("/members/").seamColor)
  })

  test("sibling tab groups (about/terms/privacy and personal centre) alternate direction and colour", () => {
    const standardTabs = ["/about/", "/terms/", "/privacy/"].map(seamOf)
    expect(standardTabs[0]!.dir).not.toBe(standardTabs[1]!.dir)
    expect(standardTabs[1]!.dir).not.toBe(standardTabs[2]!.dir)
    expect(standardTabs[0]!.seamColor).not.toBe(standardTabs[1]!.seamColor)
    expect(standardTabs[1]!.seamColor).not.toBe(standardTabs[2]!.seamColor)

    const meTabs = ["/me/", "/me/registrations/", "/me/delete/"].map(seamOf)
    expect(meTabs[0]!.dir).not.toBe(meTabs[1]!.dir)
    expect(meTabs[1]!.dir).not.toBe(meTabs[2]!.dir)
  })

  test("query parameters and trailing slashes keep the exact same seam key", () => {
    expect(seamOf("/news/?category=guides&page=2")).toEqual(seamOf("/news/"))
    expect(seamOf("/news")).toEqual(seamOf("/news/"))
    expect(seamOf("/members/7#ranks")).toEqual(seamOf("/members/7/"))
  })

  test("top-of-page threshold and dynamic night-top detection distinguish states accurately", () => {
    expect(isViewportAtTop(0)).toBe(true)
    expect(isViewportAtTop(8)).toBe(true)
    expect(isViewportAtTop(9)).toBe(false)
    expect(isViewportAtTop(320)).toBe(false)

    expect(
      hasNightTopCurtain("/tournaments/", {
        tournaments: { groups: [{ phase: "open", tournaments: [{ id: 1 }] }] },
      }),
    ).toBe(true)
    expect(
      hasNightTopCurtain("/tournaments/", {
        tournaments: { groups: [{ phase: "finished", tournaments: [{ id: 1 }] }] },
      }),
    ).toBe(false)
    expect(
      hasNightTopCurtain("/news/", {
        tournaments: { groups: [{ phase: "open", tournaments: [{ id: 1 }] }] },
      }),
    ).toBe(false)
  })

  test("cross-document snapshot handoff preserves top-morph colour/height metadata and suppresses refreshes", () => {
    const store = memoryStorage()
    const snap: StoredSeamSnapshot = {
      key: "news",
      left: "0px",
      right: "52px",
      seamColor: "rgb(88, 166, 255)",
      glintColor: "rgb(212, 232, 255)",
      surfaceColor: "rgb(237, 240, 245)",
      atTop: true,
      hasCurtain: true,
      headHeight: 354,
      ts: 1_000,
    }

    writeSeamSnapshot(snap, store)
    expect(consumeSeamSnapshot("news", 1_500, store)).toBeNull()

    writeSeamSnapshot(snap, store)
    expect(consumeSeamSnapshot("teams", 2_000, store)).toEqual(snap)
    expect(consumeSeamSnapshot("teams", 2_100, store)).toBeNull()

    writeSeamSnapshot(snap, store)
    expect(consumeSeamSnapshot("teams", 20_000, store)).toBeNull()
  })

  test("SSR paints the route stage seam class and foreground curtain without inline styles", async () => {
    const out = await render("/teams/", {
      apiBase: "http://api.test",
      fetch: async (input) => {
        const path = new URL(String(input)).pathname
        if (path === "/api/teams") {
          return new Response(JSON.stringify({ teams: [] }), { headers: { "content-type": "application/json" } })
        }
        return new Response(JSON.stringify({ user: null }), { headers: { "content-type": "application/json" } })
      },
      headers: { get: () => null },
    })
    if (out.kind !== "page") throw new Error("expected SSR page")
    expect(out.html).toContain('class="c-route-stage--teams c-route-stage flex flex-1 flex-col"')
    expect(out.html).toContain('data-seam-dir="a"')
    expect(out.html).toContain('class="c-curtain c-curtain--flush c-curtain--arena"')
    expect(out.html).not.toContain("c-seam--")
    expect(out.html).not.toMatch(/\sstyle=/)
  })
})
