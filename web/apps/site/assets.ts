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
