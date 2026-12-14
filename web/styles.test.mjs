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

test("HarmonyOS Sans is Huawei's files byte for byte, with the licence, and the only web font (330)", async () => {
  // The HarmonyOS Sans Fonts License allows unmodified copies only: a subset
  // or a woff2 made from these would break it. The hashes are the files in
  // https://developer.huawei.com/images/download/next/HarmonyOS-Sans-v3.zip
  // (all seven weights since 331).
  const { createHash } = await import("node:crypto");
  const dir = new URL("./apps/site/public/assets/fonts/harmonyos/", import.meta.url);
  const pinned = {
    "HarmonyOS_Sans_Thin.ttf": "84e2c5c40416d5d2b7fa3d8b2e1e5d2c5c62978b063508ed0fd1d102c4d87b76",
    "HarmonyOS_Sans_Light.ttf": "9b1572256bf67cb3bea324b2b3b24de56ea49692f422887c763f14c874c62fa1",
    "HarmonyOS_Sans_Regular.ttf": "06d1418417c8b6c394cd132d658190638f02acc22f08f4eda2110760ffde6c03",
    "HarmonyOS_Sans_Medium.ttf": "082f37dd68def808e647928a1977319a2a556d7b1f679298a4d7ced4ce3b0bbf",
    "HarmonyOS_Sans_Semibold.ttf": "f4bd33a8067ceb13730701ccbc17f55f62b304b8783042799d58e99116d8faae",
    "HarmonyOS_Sans_Bold.ttf": "87a8cfc09ac0e254fa8bb4e88537ce6034567a89f15e5c4c6b7048fcb313010b",
    "HarmonyOS_Sans_Black.ttf": "d745d8c9f3c9fed2e173c49232cdb55d0850fb1aa1c3051d155fb8f9b38af71d",
    "HarmonyOS_SansSC_Thin.ttf": "cb3ca4d7110715a8d6684b49a6756bd8b27167f42d67b099ddcb15b44a9dd366",
    "HarmonyOS_SansSC_Light.ttf": "d3af7d9b87559cb550f3ea3b8d34499ec40228050cfe58c00c526aab3fad22c9",
    "HarmonyOS_SansSC_Regular.ttf": "984cf609545acee8ef060780fb70fc3099b058c0553416331b6e863fdf7c26fa",
    "HarmonyOS_SansSC_Medium.ttf": "7aa97804da2fc3802d116011b73ee25791303598718cc58dc49fedc9d63e5d2a",
    "HarmonyOS_SansSC_Semibold.ttf": "794eaca447316607a98d46b9d3269271c285a19dfd26cad608e3e52368eb855e",
    "HarmonyOS_SansSC_Bold.ttf": "c215d8ab1cb6709fec2e063f8213e9af86d7587d345b56325e36b67d6b947d98",
    "HarmonyOS_SansSC_Black.ttf": "918431d0fb1beccd850f84c0d1473dd15c439d120d21f5ca3028eac93868e5c9",
  };
  for (const [file, sha] of Object.entries(pinned)) {
    assert.equal(createHash("sha256").update(readFileSync(new URL(file, dir))).digest("hex"), sha, `${file} is not the official file`);
  }
  assert.match(readFileSync(new URL("LICENSE.txt", dir), "utf8"), /HarmonyOS Sans Fonts License Agreement/);
  for (const sheet of [css, readFileSync(new URL("./packages/styles/error.css", import.meta.url), "utf8")]) {
    const urls = [...sheet.matchAll(/url\("(\/assets\/fonts\/[^"]+)"\)/g)].map((m) => m[1]);
    // The whole family: every pinned file is declared, each weight twice (Latin + SC).
    assert.deepEqual([...new Set(urls)].map((u) => u.replace("/assets/fonts/harmonyos/", "")).sort(), Object.keys(pinned).sort());
    for (const url of urls) assert.ok(url.replace("/assets/fonts/harmonyos/", "") in pinned, `${url} is not one of the pinned files`);
    assert.equal(/Chakra Petch|\.woff2/.test(sheet.replace(/\/\*[\s\S]*?\*\//g, "")), false);
  }
  assert.match(css, /--font-body: var\(--font-harmony\), var\(--font-fallback\);/);
});

test("no side-to-side fades over art: an even veil instead (333)", () => {
  // The user (2026-12-14), pointing at a section head: 「这种地方，不要用左右的渐变」.
  const rules = css.replace(/\/\*[\s\S]*?\*\//g, "");
  assert.equal(/linear-gradient\(\s*(90deg|270deg|-90deg|to (left|right))/.test(rules), false);
  for (const sel of [".c-pagehead--stage::after", ".c-career::after", ".c-namecard::before"]) {
    const block = rules.slice(rules.indexOf(sel + " {"));
    assert.match(block.slice(0, block.indexOf("}")), /background-color: var\(--(art|card)-veil/, `${sel} lost its even veil`);
  }
});

