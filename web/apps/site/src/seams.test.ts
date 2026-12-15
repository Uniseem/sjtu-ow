import { describe, expect, test } from "vitest"
import { NAV } from "./sections"
import { consumeSeamSnapshot, seamOf, writeSeamSnapshot, type StoredSeamSnapshot } from "./seams"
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

describe("route diagonal seams (352)", () => {
  test("adjacent main navigation sections strictly alternate diagonal direction", () => {
    const sections = NAV.filter((item) => item.to !== "/")
    expect(sections.length).toBeGreaterThanOrEqual(4)
    const specs = sections.map((item) => seamOf(item.to))

    for (const spec of specs) {
      expect(spec.dir === "a" || spec.dir === "b").toBe(true)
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
    }
  })

  test("same-direction main sections have distinct heights so same-direction jumps still ease", () => {
    const sections = NAV.filter((item) => item.to !== "/").map((item) => seamOf(item.to))
    const aHeights = sections.filter((s) => s.dir === "a").map((s) => s.leftRem)
    const bHeights = sections.filter((s) => s.dir === "b").map((s) => s.rightRem)
    expect(new Set(aHeights).size).toBe(aHeights.length)
    expect(new Set(bHeights).size).toBe(bHeights.length)
  })

  test("detail routes reverse direction relative to their parent list route", () => {
    expect(seamOf("/tournaments/42/").dir).not.toBe(seamOf("/tournaments/").dir)
    expect(seamOf("/tournaments/42/signup/").dir).not.toBe(seamOf("/tournaments/42/").dir)
    expect(seamOf("/news/match-report/").dir).not.toBe(seamOf("/news/").dir)
    expect(seamOf("/members/12/").dir).not.toBe(seamOf("/members/").dir)
  })

  test("sibling tab groups (about/terms/privacy and personal centre) alternate direction", () => {
    const standardTabs = ["/about/", "/terms/", "/privacy/"].map(seamOf)
    expect(standardTabs[0]!.dir).not.toBe(standardTabs[1]!.dir)
    expect(standardTabs[1]!.dir).not.toBe(standardTabs[2]!.dir)

    const meTabs = ["/me/", "/me/registrations/", "/me/delete/"].map(seamOf)
    expect(meTabs[0]!.dir).not.toBe(meTabs[1]!.dir)
    expect(meTabs[1]!.dir).not.toBe(meTabs[2]!.dir)
  })

  test("query parameters and trailing slashes keep the exact same seam key", () => {
    expect(seamOf("/news/?category=guides&page=2")).toEqual(seamOf("/news/"))
    expect(seamOf("/news")).toEqual(seamOf("/news/"))
    expect(seamOf("/members/7#ranks")).toEqual(seamOf("/members/7/"))
  })

  test("cross-document snapshot handoff bridges different routes but ignores refreshes and stale entries", () => {
    const store = memoryStorage()
    const snap: StoredSeamSnapshot = { key: "news", left: "0px", right: "52px", ts: 1_000 }

    // Same route (refresh or category filter): consumed and suppressed.
    writeSeamSnapshot(snap, store)
    expect(consumeSeamSnapshot("news", 1_500, store)).toBeNull()

    // Different route within window: returns snapshot once and clears storage.
    writeSeamSnapshot(snap, store)
    expect(consumeSeamSnapshot("article-detail", 2_000, store)).toEqual(snap)
    expect(consumeSeamSnapshot("article-detail", 2_100, store)).toBeNull()

    // Expired snapshot (> 12s old): ignored.
    writeSeamSnapshot(snap, store)
    expect(consumeSeamSnapshot("article-detail", 20_000, store)).toBeNull()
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
