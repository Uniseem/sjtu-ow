// What the Vite client manifest says this page needs: the entry chunk, its
// stylesheets and the chunks to preload. Null in dev, where the entry stays
// the source module and Vite's middleware serves everything.
export type Assets = { entry: string; css: string[]; preloads: string[] } | null

export type ManifestEntry = { file: string; css?: string[]; imports?: string[]; isEntry?: boolean }

export function assetsFromManifest(manifest: Record<string, ManifestEntry>): Assets {
  // Vite keys the entry by index.html when the client build starts there (no
  // dynamic imports: entry-client lands in the same chunk), and by the source
  // module when the html is not the entry. Take either.
  const entry = manifest["src/entry-client.ts"] ?? Object.values(manifest).find((chunk) => chunk.isEntry)
  if (!entry?.file) return null
  const css = new Set((entry.css ?? []).map((href) => "/" + href))
  const imports = new Set<string>()
  const visited = new Set<string>()
  function addImport(key: string): void {
    if (visited.has(key)) return
    visited.add(key)
    const chunk = manifest[key]
    if (!chunk) return
    imports.add("/" + chunk.file)
    for (const href of chunk.css ?? []) css.add("/" + href)
    for (const child of chunk.imports ?? []) addImport(child)
  }
  for (const key of entry.imports ?? []) addImport(key)
  imports.delete("/" + entry.file)
  return { entry: "/" + entry.file, css: [...css], preloads: [...imports] }
}

export type SSRManifest = Record<string, string[]>

// Expands ssr-manifest entries at server startup using the client manifest's
// static import graph, and folds ?vue&type=script... query keys onto their bare
// .vue module IDs so every transitive sub-chunk is preloaded in <head> before
// CSS queues multi-megabyte @font-face downloads.
export function expandSSRManifest(
  ssrManifest: SSRManifest,
  clientManifest?: Record<string, ManifestEntry>,
): SSRManifest {
  const byFile = new Map<string, ManifestEntry>()
  if (clientManifest) {
    for (const entry of Object.values(clientManifest)) {
      if (entry?.file) byFile.set("/" + entry.file, entry)
    }
  }

  function collectFromChunkFile(href: string, out: Set<string>, seenKeys: Set<string>): void {
    out.add(href)
    if (!clientManifest) return
    const entry = byFile.get(href)
    if (!entry) return
    for (const css of entry.css ?? []) out.add("/" + css)
    for (const impKey of entry.imports ?? []) {
      if (seenKeys.has(impKey)) continue
      seenKeys.add(impKey)
      const child = clientManifest[impKey]
      if (!child?.file) continue
      collectFromChunkFile("/" + child.file, out, seenKeys)
    }
  }

  const expanded: Record<string, Set<string>> = {}
  const ensure = (key: string) => (expanded[key] ??= new Set<string>())

  for (const [id, files] of Object.entries(ssrManifest)) {
    const bucket = ensure(id)
    const qIdx = id.indexOf("?")
    const bareBucket = qIdx > 0 ? ensure(id.slice(0, qIdx)) : null
    for (const href of files ?? []) {
      const trans = new Set<string>()
      collectFromChunkFile(href, trans, new Set<string>())
      for (const item of trans) {
        bucket.add(item)
        bareBucket?.add(item)
      }
    }
  }

  const out: SSRManifest = {}
  for (const [key, set] of Object.entries(expanded)) out[key] = [...set]
  return out
}

export function assetsForPage(assets: Assets, modules: Set<string>, manifest?: SSRManifest): Assets {
  if (!assets || !manifest) return assets
  const css = new Set(assets.css)
  const preloads = new Set(assets.preloads)
  for (const id of modules) {
    for (const href of manifest[id] ?? []) {
      if (!href.startsWith("/assets/") || href === assets.entry) continue
      if (href.endsWith(".js")) preloads.add(href)
      if (href.endsWith(".css")) css.add(href)
    }
  }
  return { entry: assets.entry, css: [...css], preloads: [...preloads] }
}
