import type { IncomingMessage, ServerResponse } from "node:http"

// The standalone server's pass-through to Go (in production Caddy sends
// /api/* to Go itself). The body goes along: 334 found every write through
// it reaching Go empty (「请求体是空的」). Hop-by-hop headers stay here.
const HOP_BY_HOP = new Set(["connection", "keep-alive", "transfer-encoding", "upgrade", "proxy-connection", "te", "trailer"])
export function forwardApi(req: IncomingMessage, res: ServerResponse, apiBase: string): void {
  const chunks: Buffer[] = []
  req.on("data", (chunk: Buffer) => chunks.push(chunk))
  req.on("error", () => { res.writeHead(400); res.end() })
  req.on("end", () => {
    const method = (req.method ?? "GET").toUpperCase()
    const headers = new Headers()
    for (const [name, value] of Object.entries(req.headers)) {
      if (value === undefined || HOP_BY_HOP.has(name)) continue
      for (const v of Array.isArray(value) ? value : [value]) headers.append(name, v)
    }
    const body = method === "GET" || method === "HEAD" ? undefined : Buffer.concat(chunks)
    fetch(apiBase + req.url, { method, headers, body, redirect: "manual" }).then(async (apiRes) => {
      const h: Record<string, string | string[]> = {}
      apiRes.headers.forEach((v, k) => { if (!HOP_BY_HOP.has(k) && k !== "content-encoding" && k !== "content-length" && k !== "set-cookie") h[k] = v })
      const cookies = apiRes.headers.getSetCookie()
      if (cookies.length) h["set-cookie"] = cookies
      const out = Buffer.from(await apiRes.arrayBuffer())
      res.writeHead(apiRes.status, { ...h, "content-length": String(out.byteLength) })
      res.end(method === "HEAD" ? undefined : out)
    }).catch(() => {
      res.writeHead(502)
      res.end()
    })
  })
}
