import { createServer, type Server } from "node:http"
import type { AddressInfo } from "node:net"
import { afterAll, beforeAll, expect, test } from "vitest"
import { forwardApi } from "../forward-api"

// 334: the standalone server dropped request bodies on the way to Go, so
// every save through it came back 「请求体是空的」.
let go: Server
let site: Server
let base = ""
beforeAll(async () => {
  go = createServer((req, res) => {
    const chunks: Buffer[] = []
    req.on("data", (c: Buffer) => chunks.push(c))
    req.on("end", () => {
      res.setHeader("set-cookie", ["a=1; Path=/", "b=2; Path=/"])
      res.writeHead(200, { "content-type": "application/json" })
      res.end(JSON.stringify({ method: req.method, url: req.url, type: req.headers["content-type"] ?? null, body: Buffer.concat(chunks).toString("utf8") }))
    })
  })
  await new Promise<void>((done) => go.listen(0, "127.0.0.1", done))
  const goBase = `http://127.0.0.1:${(go.address() as AddressInfo).port}`
  site = createServer((req, res) => forwardApi(req, res, goBase))
  await new Promise<void>((done) => site.listen(0, "127.0.0.1", done))
  base = `http://127.0.0.1:${(site.address() as AddressInfo).port}`
})
afterAll(() => { go.close(); site.close() })

test("a write through the standalone server reaches Go with its body", async () => {
  const sent = JSON.stringify({ base_version: 3, changes: { flex_roles: "damage,support", main_role: "" } })
  const res = await fetch(base + "/api/me/profile?x=1", { method: "PATCH", headers: { "content-type": "application/json" }, body: sent })
  expect(res.status).toBe(200)
  expect(await res.json()).toEqual({ method: "PATCH", url: "/api/me/profile?x=1", type: "application/json", body: sent })
  expect(res.headers.getSetCookie()).toEqual(["a=1; Path=/", "b=2; Path=/"])
})

test("a read goes through without a body", async () => {
  const res = await fetch(base + "/api/members")
  expect(await res.json()).toEqual({ method: "GET", url: "/api/members", type: null, body: "" })
})
