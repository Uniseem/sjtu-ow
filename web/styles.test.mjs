import { readFileSync } from "node:fs";
import { test } from "vitest";
import assert from "node:assert/strict";

const css = readFileSync(new URL("./packages/styles/input.css", import.meta.url), "utf8");
const compiled = readFileSync(new URL("./packages/styles/dist/site.css", import.meta.url), "utf8");

const HEX = /--color-([a-z0-9-]+):\s*(#[0-9a-fA-F]{6})/g;
const DARK_HEAD = ":root {\n  @variant dark {";

function light(text) {
  const block = text.match(/@theme \{(.*?)\n\}/s);
  assert.ok(block, "input.css 没有 @theme");
  return Object.fromEntries([...block[1].matchAll(HEX)].map((m) => [m[1], m[2]]));
}

function darkBlock(text) {
  const start = text.indexOf(DARK_HEAD);
  assert.ok(start >= 0, "没有深色变体块");
  const rest = text.slice(start);
  const end = rest.indexOf("\n}\n");
  assert.ok(end > 0);
  return rest.slice(0, end);
}

test("only our palette exists", () => {
  assert.ok(css.includes("--color-*: initial;"));
  assert.equal(compiled.includes("--color-orange-500"), false);
  assert.ok(compiled.replaceAll(" ", "").includes("--color-primary:#a2352f"));
});

test("every palette colour has a dark value", () => {
  const values = light(css);
  const fixed = new Set(["white", "black", ...Object.keys(values).filter((name) => name.startsWith("night"))]);
  const dark = new Set([...darkBlock(css).matchAll(HEX)].map((m) => m[1]));
  const missing = [...Object.keys(values)].filter((name) => !fixed.has(name) && !dark.has(name));
  assert.deepEqual(missing, []);
});

test("dark values follow the visitor or the system, not a raw media query", () => {
  assert.equal(css.split("prefers-color-scheme").length - 1, 1);
  assert.ok(css.indexOf("@custom-variant dark {") < css.indexOf("prefers-color-scheme"));
  const flat = compiled.replace(/[\s"]/g, "");
  const darkBg = "{color-scheme:dark;--color-bg:#0c1018;";
  const system = "(?::root|&):not\\(\\[data-theme=light\\],\\[data-theme=light\\]\\*\\)";
  const chosen = "(?::root|&):is\\(\\[data-theme=dark\\],\\[data-theme=dark\\]\\*\\)";
  assert.match(flat, new RegExp("@media\\(prefers-color-scheme:dark\\)\\{" + system + darkBg));
  assert.match(flat, new RegExp(chosen + darkBg));
});

test("decorative images use fixed absolute addresses", () => {
  assert.equal(css.includes('url("../img/'), false);
  // 325: the ridge silhouette is gone; any picture the stylesheet still names
  // is an absolute address or inline data, never a path relative to the CSS.
  const pictures = [...compiled.matchAll(/url\(\s*["']?([^"')]+\.(?:svg|png|webp|jpe?g))["']?\s*\)/g)].map((m) => m[1]);
  assert.deepEqual(pictures.filter((src) => !/^(?:\/static\/img\/|\/assets\/|data:)/.test(src)), []);
});

test("the stylesheet does not load daisyUI", () => {
  assert.equal(css.includes("daisyui"), false);
  const flat = compiled.replaceAll(" ", "");
  assert.equal(flat.includes(".btn{"), false);
  assert.equal(compiled.includes("--color-base-100"), false);
});

test("the production SSR shell keeps the viewport minimum height", () => {
  assert.match(compiled, /\.min-h-screen\{min-height:100vh\}/);
});

test("button arrows are found by the icons' own first stroke (326)", () => {
  // input.css nudges an arrow on hover by matching its path; if the icon is
  // redrawn the selector must follow, or the arrows silently stop moving.
  const icons = readFileSync(new URL("./packages/ui/src/icons.ts", import.meta.url), "utf8");
  for (const [name, start] of [["arrow-right", "M4 12h15"], ["arrow-left", "M20 12H5"]]) {
    assert.match(icons, new RegExp(`"${name}": \\["${start}`));
    assert.ok(css.includes(`svg:has(> path[d^="${start}"])`), name);
  }
});

test("the new stack's maintenance page carries error.css, less the web font (328)", () => {
  const error = readFileSync(new URL("./packages/styles/error.css", import.meta.url), "utf8");
  const page = readFileSync(new URL("../deploy/error_pages_new/maintenance.html", import.meta.url), "utf8");
  const rules = (text) => text.replace(/\/\*[\s\S]*?\*\//g, "").replace(/@font-face\s*\{[^}]*\}/g, "").replace(/\s+/g, " ").trim();
  const inline = page.match(/<style>([\s\S]*?)<\/style>/);
  assert.ok(inline, "maintenance.html has no <style>");
  assert.equal(rules(inline[1]), rules(error));
  assert.equal(inline[1].includes("@font-face"), false);
  // The old site's frozen sheet is not the one the new image ships.
  const dockerfile = readFileSync(new URL("../deploy/Dockerfile.web", import.meta.url), "utf8");
  assert.ok(dockerfile.includes("/app/web/packages/styles/error.css /app/static/css/error.css"));
  assert.equal(/COPY static\/css\/error\.css/.test(dockerfile), false);
});

test("the wing edge is drawn only from 768px up; phones keep straight joins (329)", () => {
  const css = readFileSync(new URL("./packages/styles/input.css", import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
  const stack = [];
  let prelude = "";
  const found = [];
  for (const ch of css) {
    if (ch === "{") { stack.push(prelude.trim()); prelude = ""; }
    else if (ch === "}") { stack.pop(); prelude = ""; }
    else if (ch === ";") prelude = "";
    else prelude += ch;
    if (ch === "{" && /\.c-wings\b/.test(stack.at(-1))) found.push(stack.slice(0, -1).join(" > "));
  }
  assert.ok(found.length >= 2, "no .c-wings rules found");
  for (const at of found) assert.match(at, /@media \(min-width: (768|1024)px\)/, `.c-wings outside a wide-screen query: ${at}`);
});

