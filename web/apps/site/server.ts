import { createServer } from "node:http"
import { createReadStream, existsSync, readFileSync, statSync } from "node:fs"
import { extname, join, resolve, sep } from "node:path"
import { fileURLToPath, pathToFileURL } from "node:url"
import { render, type Rendered, type RenderOpts } from "./src/entry-server"
import { assetsForPage, assetsFromManifest, type Assets, type ManifestEntry, type SSRManifest } from "./assets"
import { ERROR_CSS, errorDocument, type ErrorStatus } from "./src/error-page"

export { assetsForPage, assetsFromManifest, type Assets } from "./assets"

const LOGIN = "/accounts/login/?next="
// 12-architecture 6.9, verbatim. Caddy sends this on every page; the
// standalone server sends it when STRICT_CSP=1.
export const CSP =
  "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; frame-src 'self' https://player.bilibili.com; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"

// 12-architecture 3.4: fixed addresses (icons, share images, old mail), one day.
export const STATIC_IMG = "/static/img/"
export const STATIC_IMG_CACHE = "public, max-age=86400"

let cachedImgRoot: [string, string] | null = null
export function staticImgRoot(): string {
  const cwd = process.cwd()
  if (cachedImgRoot?.[0] === cwd) return cachedImgRoot[1]
  // Source lives in web/apps/site (three levels under the repo). The built
  // file is web/apps/site/dist/server (five). The process is started in the
  // site directory, so cwd is a third place to look.
  const starts = [fileURLToPath(new URL(".", import.meta.url)), cwd]
  const rels = ["../../../static/img", "../../../../static/img", "../../../../../static/img"]
  for (const start of starts) {
    for (const rel of rels) {
      const dir = resolve(start, rel)
      if (existsSync(join(dir, "placeholders", "cover-07.svg"))) return (cachedImgRoot = [cwd, dir])[1]
    }
  }
  return ""
}

// The error pages' stylesheet (design-next 328): the new stack's own
// web/packages/styles/error.css. In the image it sits at
// /app/static/css/error.css (deploy/Dockerfile.web), the old place.
export function errorCssFile(imgRoot: string): string {
  const starts = [fileURLToPath(new URL(".", import.meta.url)), process.cwd()]
  for (const start of starts) {
    for (const rel of ["../../packages/styles/error.css", "../../../packages/styles/error.css", "../../../../packages/styles/error.css"]) {
      const file = resolve(start, rel)
      if (existsSync(file)) return file
    }
  }
  return imgRoot ? resolve(imgRoot, "../css/error.css") : ""
}

export function staticImgPath(urlPath: string, root: string): string | null {
  if (!root) return null
  let pathname: string
  try {
    pathname = new URL(urlPath, "http://site").pathname
  } catch {
    return null
  }
  if (!pathname.startsWith(STATIC_IMG)) return null
  let rel: string
  try {
    rel = decodeURIComponent(pathname.slice(STATIC_IMG.length))
  } catch {
    return null
  }
  if (rel.includes("\0")) return null
  const file = resolve(root, rel)
  const base = resolve(root)
  if (file !== base && !file.startsWith(base + sep)) return null
  if (!existsSync(file) || !statSync(file).isFile()) return null
  return file
}

export function escapeState(value: unknown): string {
  return JSON.stringify(value)
    .replaceAll("<", "\\u003c")
    .replaceAll("\u2028", "\\u2028")
    .replaceAll("\u2029", "\\u2029")
}

export function documentHTML(parts: { head: string; html: string; state: unknown | null; assets: Assets }): string {
  const links = parts.assets
    ? [
        ...parts.assets.css.map((href) => `<link rel="stylesheet" href="${href}">`),
        ...parts.assets.preloads.map((href) => `<link rel="modulepreload" href="${href}">`),
      ].join("")
    : ""
  // state null marks the script-less pages (errors): no data block, no
  // entry script, no noscript banner — nothing to activate.
  const script =
    parts.state === null
      ? ""
      : `<script type="application/json" id="ow-state">${escapeState(parts.state)}</script>
${
  parts.assets
    ? `<script type="module" src="${parts.assets.entry}"></script>`
    : `<script type="module" src="/src/entry-client.ts"></script>`
}
<p class="c-nojs">页面脚本没有加载成功，部分按钮暂时用不了，请刷新</p>`
  return `<!doctype html>
<html lang="zh-Hans" class="ow-front" data-theme="light">
<head>
${parts.head}
${links}</head>
<body class="flex min-h-screen flex-col">
<div id="app" class="flex flex-1 flex-col">${parts.html}</div>
${script}
</body>
</html>
`
}

export type Incoming = { method: string; url: string; headers: { get(name: string): string | null } }

export async function handle(
  req: Incoming,
  opts: Pick<RenderOpts, "apiBase" | "fetch" | "load"> & { assets?: Assets; ssrManifest?: SSRManifest },
): Promise<{ status: number; headers: Record<string, string>; body: string }> {
  const method = req.method.toUpperCase()
  if (method !== "GET" && method !== "HEAD") {
    return { status: 405, headers: { allow: "GET, HEAD" }, body: "" }
  }
  let out: { status: number; headers: Record<string, string>; body: string }
  try {
    const rendered = await render(req.url, { ...opts, headers: req.headers })
    const assets = opts.assets ?? null
    out = toResponse(rendered, rendered.kind === "page" ? assetsForPage(assets, rendered.modules, opts.ssrManifest) : assets, req)
  } catch (err) {
    // A bug while rendering: the 500 page, never a hanging request.
    console.error("render failed", req.url, err)
    out = errorResponse(500, req)
  }
  if (method === "HEAD") out.body = ""
  return out
}

function errorResponse(status: ErrorStatus, req: Incoming) {
  const body = errorDocument(status, req.headers.get("x-request-id"))
  return { status, headers: { "content-type": "text/html; charset=utf-8", "cache-control": "no-store", "content-security-policy": CSP }, body }
}

function toResponse(rendered: Rendered, assets: Assets, req: Incoming): { status: number; headers: Record<string, string>; body: string } {
  if (rendered.kind === "document" && rendered.contentType === 'text/plain') return {
    status: 200,
    headers: { 'content-type': 'text/plain; charset=utf-8', 'cache-control': 'private, no-store', vary: 'Cookie', 'x-content-type-options': 'nosniff', 'x-robots-tag': 'noindex', 'referrer-policy': 'no-referrer' },
    body: rendered.html,
  }
  if (rendered.kind === "document") return {
    status: 200,
    headers: {
      "content-type": "text/html; charset=utf-8", "cache-control": "private, no-store",
      "content-security-policy": "default-src 'none'; style-src 'unsafe-inline'; img-src data:; frame-ancestors 'self'; base-uri 'none'; form-action 'none'; sandbox",
      "x-frame-options": "SAMEORIGIN", "x-content-type-options": "nosniff", "referrer-policy": "no-referrer",
    },
    body: rendered.html,
  }
  if (rendered.kind === "slash") return { status: 301, headers: { location: rendered.location }, body: "" }
  if (rendered.kind === "redirect") return { status: rendered.status, headers: { location: rendered.location, "cache-control": "no-store" }, body: "" }
  if (rendered.kind === "login") {
    return { status: 302, headers: { location: LOGIN + encodeURIComponent(rendered.next) }, body: "" }
  }
  if (rendered.kind === "error") return errorResponse(rendered.status, req)
  const cache =
    rendered.status === 200 ? (rendered.viewer.user !== null ? "private, no-store" : "no-cache") : "no-store"
  return {
    status: rendered.status,
    headers: { "content-type": "text/html; charset=utf-8", "cache-control": cache, vary: "Cookie" },
    body: documentHTML({ head: rendered.head, html: rendered.html, state: rendered.state, assets }),
  }
}

const MIME: Record<string, string> = {
  ".js": "text/javascript",
  ".mjs": "text/javascript",
  ".css": "text/css",
  ".json": "application/json",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".webp": "image/webp",
  ".jpg": "image/jpeg",
  ".jpeg": "image/jpeg",
  ".ico": "image/x-icon",
  ".woff2": "font/woff2",
  ".ttf": "font/ttf",
}

const staticMem = new Map<string, { body: Buffer; type: string; cache: string; etag: string }>()
function sendStaticFile(req: import("node:http").IncomingMessage, res: import("node:http").ServerResponse, file: string, type: string, cache: string): boolean {
  let hit = staticMem.get(file)
  if (!hit) {
    if (!existsSync(file)) return false
    const st = statSync(file)
    if (!st.isFile()) return false
    const etag = `W/"${st.size.toString(16)}-${Math.trunc(st.mtimeMs).toString(16)}"`
    if (st.size > 2 * 1024 * 1024) {
      res.writeHead(200, { "content-type": type, "cache-control": cache, etag })
      if (req.method === "HEAD") res.end()
      else createReadStream(file).pipe(res)
      return true
    }
    if (staticMem.size >= 128) staticMem.clear()
    hit = { body: readFileSync(file), type, cache, etag }
    staticMem.set(file, hit)
  }
  if (req.headers["if-none-match"] === hit.etag) {
    res.writeHead(304, { "cache-control": hit.cache, etag: hit.etag })
    res.end()
    return true
  }
  res.writeHead(200, { "content-type": hit.type, "cache-control": hit.cache, "content-length": String(hit.body.byteLength), etag: hit.etag })
  res.end(req.method === "HEAD" ? undefined : hit.body)
  return true
}

// The standalone server also hands out the client build (in production
// Caddy does, from the assets volume; 12-architecture 3.4).
function serveStatic(req: import("node:http").IncomingMessage, res: import("node:http").ServerResponse, dist: string): boolean {
  if (req.method !== "GET" && req.method !== "HEAD") return false
  let pathname: string
  try {
    pathname = new URL(req.url ?? "/", "http://site").pathname
  } catch {
    return false
  }
  const imgRoot = (pathname.startsWith(STATIC_IMG) || pathname === ERROR_CSS) ? staticImgRoot() : ""
  if (imgRoot) {
    const imgFile = staticImgPath(req.url ?? "/", imgRoot)
    if (imgFile) return sendStaticFile(req, res, imgFile, MIME[extname(imgFile)] ?? "application/octet-stream", STATIC_IMG_CACHE)
    if (pathname === ERROR_CSS) return sendStaticFile(req, res, errorCssFile(imgRoot), "text/css", STATIC_IMG_CACHE)
  }
  if (pathname !== "/theme.js" && !pathname.startsWith("/assets/")) return false
  const file = resolve(join(dist, decodeURIComponent(pathname.slice(1))))
  if (!file.startsWith(resolve(dist) + "/")) return false
  return sendStaticFile(req, res, file, MIME[extname(file)] ?? "application/octet-stream", pathname.startsWith("/assets/") ? "public, max-age=31536000, immutable" : "no-cache")
}

const isMain = process.argv[1] !== undefined && import.meta.url === pathToFileURL(process.argv[1]).href
if (isMain) {
  const port = Number(process.env.PORT ?? 5173)
  const apiBase = process.env.API_BASE ?? "http://127.0.0.1:8080"
  const dist = join(process.cwd(), "dist/client")
  const manifestPath = join(dist, ".vite/manifest.json")
  const assets =
    process.env.NODE_ENV === "production" && existsSync(manifestPath)
      ? assetsFromManifest(JSON.parse(readFileSync(manifestPath, "utf8")) as Record<string, ManifestEntry>)
      : null
  const ssrManifestPath = join(dist, ".vite/ssr-manifest.json")
  const ssrManifest = assets && existsSync(ssrManifestPath)
    ? JSON.parse(readFileSync(ssrManifestPath, "utf8")) as SSRManifest
    : undefined
  const strict = process.env.STRICT_CSP === "1"
  console.log(`site ssr on :${port} (api ${apiBase}, ${assets ? "built assets" : "dev entry"})`)
  createServer((req, res) => {
    if (serveStatic(req, res, dist)) return
    if (req.url?.startsWith("/api/")) {
      fetch(apiBase + req.url, {
        method: req.method,
        headers: req.headers as HeadersInit,
      }).then(async (apiRes) => {
        const h: Record<string, string> = {}
        apiRes.headers.forEach((v, k) => { h[k] = v })
        res.writeHead(apiRes.status, h)
        res.end(Buffer.from(await apiRes.arrayBuffer()))
      }).catch(() => {
        res.writeHead(502)
        res.end()
      })
      return
    }
    const headers = {
      get(name: string) {
        const value = req.headers[name.toLowerCase()]
        return Array.isArray(value) ? (value[0] ?? null) : (value ?? null)
      },
    }
    handle({ method: req.method ?? "GET", url: req.url ?? "/", headers }, { apiBase, fetch, assets, ssrManifest }).then((out) => {
      if (strict && (out.headers["content-type"] ?? "").startsWith("text/html")) {
        out.headers["content-security-policy"] ??= CSP
      }
      res.writeHead(out.status, out.headers)
      res.end(out.body)
    })
  }).listen(port)
}
