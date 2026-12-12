#!/usr/bin/env node
// Syncs all 55 official Overwatch 1:1 hero avatars + 24 official 16:9 posters/hero key-art
// from ow.blizzard.cn, and generates 20 authored SJTU-OW tactical event cover SVGs into
// web/apps/site/public/assets/ow/{avatars,posters,tactical}/.

import fs from "node:fs"
import path from "node:path"
import http from "node:http"
import { execFileSync, spawn } from "node:child_process"
import { fileURLToPath } from "node:url"

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(__dirname, "../../..")
const outBase = path.join(repoRoot, "web/apps/site/public/assets/ow")
const avatarsDir = path.join(outBase, "avatars")
const postersDir = path.join(outBase, "posters")
const tacticalDir = path.join(outBase, "tactical")

fs.mkdirSync(avatarsDir, { recursive: true })
fs.mkdirSync(postersDir, { recursive: true })
fs.mkdirSync(tacticalDir, { recursive: true })

const tmpDir = "/tmp/sjtu-ow-313-sync-" + Date.now()
fs.mkdirSync(path.join(tmpDir, "avatars"), { recursive: true })
fs.mkdirSync(path.join(tmpDir, "posters"), { recursive: true })

// 1. Fetch official heroConfigs JSON from ow.blizzard.cn
const HERO_CONFIG_URL = "https://ld5.res.netease.com/pc/zt/20241115153332/static/heroConfigs_2ad3a2fc.json"
const heroConfigRaw = execFileSync("curl", ["-fsSL", HERO_CONFIG_URL], { encoding: "utf8" })
const { heroConfigs } = JSON.parse(heroConfigRaw)

const heroes = [...heroConfigs].sort((a, b) => a.id.localeCompare(b.id))
console.log(`Fetched ${heroes.length} official heroes from ow.blizzard.cn`)

for (const h of heroes) {
  const ext = path.extname(new URL(h.headSrc).pathname) || ".png"
  const dest = path.join(tmpDir, "avatars", `${h.id}${ext}`)
  execFileSync("curl", ["-fsSL", h.headSrc, "-o", dest])
  h._rawFile = `${h.id}${ext}`
}

// 2. Curated 24 official text-free 16:9 posters, cinematic art & hero key-art from ow.blizzard.cn
function heroPic(id, idx = 0) {
  const h = heroes.find((x) => x.id === id)
  return h?.picList?.[idx] || null
}

const posterSources = [
  "https://ld5.res.netease.com/images/20261026/1792981778802_c4d4dab53f.png", // 战斗到底 Endgame
  "https://ld5.res.netease.com/images/20260812/1786517851486_c4e19f8c50.png", // MEKA 蜕变之痛
  "https://ld5.res.netease.com/images/20261012/1791769837441_7114a09d7c.png", // 心动先锋 Vol.2
  "https://ld5.res.netease.com/images/20260803/1785725230781_5e743e472b.png", // 雾子：自己的路
  "https://ld5.res.netease.com/images/20261026/1792981778751_31a84c531a.png", // 支离破碎
  "https://ld5.res.netease.com/images/20261012/1791769837254_e4a3096e07.png", // 最后通牒
  "https://ld5.res.netease.com/images/20261012/1791769837379_3349b8a789.png", // 试炼
  "https://ld5.res.netease.com/images/20260610/1781071212831_4a46d74f65.png", // 科学进步
  "https://ld5.res.netease.com/images/20260610/1781071212900_702e652dd4.png", // 攀上新高
  "https://ld5.res.netease.com/images/20241212/1734010462825_a8d3ddd5e8.jpeg", // 动画短片：双龙
  "https://ld5.res.netease.com/images/20241212/1734010224081_252956e323.jpeg", // 动画短片：重逢
  "https://ld5.res.netease.com/images/20241212/1734010186307_4f186a6162.webp", // 起源：破晓
  "https://ld5.res.netease.com/images/20241212/1734010109811_a20b56cc66.webp", // 起源：重生
  "https://ld5.res.netease.com/images/20241212/1734002965868_209277f9e8.webp", // 英雄故事：雾子
  "https://ld5.res.netease.com/images/20241212/1734006049659_c42409fe23.jpeg", // 英雄故事：安娜
  "https://ld5.res.netease.com/images/20241212/1734002703222_b70f64bf89.webp", // 英雄故事：伊拉锐
  heroPic("anran", 0),
  heroPic("wuyang", 0),
  heroPic("juno", 0),
  heroPic("freja", 0),
  heroPic("hudson", 0),
  heroPic("tracer", 0),
  heroPic("winston", 0),
  heroPic("dva", 0),
].filter(Boolean).slice(0, 24)

const rawPosters = []
for (let i = 0; i < posterSources.length; i++) {
  const url = posterSources[i]
  const slug = `poster-${String(i + 1).padStart(2, "0")}`
  const ext = path.extname(new URL(url).pathname) || ".jpg"
  const rawName = `${slug}${ext}`
  execFileSync("curl", ["-fsSL", url, "-o", path.join(tmpDir, "posters", rawName)])
  rawPosters.push({ slug, rawName })
}
console.log(`Downloaded ${heroes.length} avatars and ${rawPosters.length} official posters`)

// 3. Generate 20 authored SJTU-OW tactical event cover SVGs (1600x900)
const TACTICAL_SVGS = [
  // 01: 5v5 Campus Mixer
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#111a29"/><stop offset="0.52" stop-color="#213049"/><stop offset="1" stop-color="#5d2222"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><g stroke="#f59e36" stroke-opacity="0.24" stroke-width="3" fill="none"><polygon points="800,90 1110,270 1110,630 800,810 490,630 490,270"/><polygon points="800,184 1024,316 1024,584 800,716 576,584 576,316"/></g><line x1="150" y1="790" x2="550" y2="190" stroke="#a2352f" stroke-width="36" stroke-opacity="0.48"/><line x1="220" y1="790" x2="620" y2="190" stroke="#f59e36" stroke-width="12" stroke-opacity="0.82"/><g fill="#f59e36"><circle cx="800" cy="184" r="10"/><circle cx="1024" cy="316" r="10"/><circle cx="1024" cy="584" r="10"/><circle cx="576" cy="316" r="10"/><circle cx="576" cy="584" r="10"/></g><text x="800" y="472" text-anchor="middle" font-family="ui-sans-serif,system-ui,sans-serif" font-weight="800" font-size="132" fill="#ffffff" fill-opacity="0.94">5V5</text><text x="800" y="544" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="30" letter-spacing="8" fill="#f59e36">SJTU CAMPUS MIXER</text></svg>`,
  // 02: 99:99 Control Overtime
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#1b1319"/><stop offset="0.56" stop-color="#572023"/><stop offset="1" stop-color="#101826"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><circle cx="1130" cy="384" r="276" fill="none" stroke="#f59e36" stroke-opacity="0.28" stroke-width="5"/><circle cx="1130" cy="384" r="224" fill="none" stroke="#ffffff" stroke-opacity="0.12" stroke-width="20" stroke-dasharray="36 20"/><path d="M 910 264 A 252 252 0 0 1 1350 264" fill="none" stroke="#f59e36" stroke-width="14" stroke-linecap="round"/><polygon points="0,900 0,668 370,668 452,536 760,536 832,668 1600,668 1600,900" fill="#0b111b" fill-opacity="0.76"/><rect x="488" y="448" width="236" height="88" fill="#a2352f" fill-opacity="0.75"/><polygon points="436,452 606,376 776,452" fill="#f59e36" fill-opacity="0.85"/><text x="1130" y="412" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="800" font-size="92" fill="#ffffff" fill-opacity="0.94">99:99</text><text x="1130" y="472" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="28" letter-spacing="7" fill="#f59e36">CONTROL OVERTIME</text></svg>`,
  // 03: Escort Payload Route
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#0f1c2e"/><stop offset="0.55" stop-color="#193352"/><stop offset="1" stop-color="#2b1e16"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><g stroke="#ffffff" stroke-opacity="0.06" stroke-width="2"><line x1="0" y1="225" x2="1600" y2="225"/><line x1="0" y1="450" x2="1600" y2="450"/><line x1="0" y1="675" x2="1600" y2="675"/><line x1="400" y1="0" x2="400" y2="900"/><line x1="800" y1="0" x2="800" y2="900"/><line x1="1200" y1="0" x2="1200" y2="900"/></g><path d="M 190 670 C 460 670, 480 330, 810 330 C 1110 330, 1130 570, 1410 420" fill="none" stroke="#ffffff" stroke-opacity="0.18" stroke-width="28" stroke-linecap="round"/><path d="M 190 670 C 460 670, 480 330, 810 330 C 970 330, 1040 424, 1130 472" fill="none" stroke="#f59e36" stroke-width="16" stroke-linecap="round"/><circle cx="510" cy="490" r="18" fill="#0f1c2e" stroke="#f59e36" stroke-width="8"/><circle cx="810" cy="330" r="18" fill="#0f1c2e" stroke="#f59e36" stroke-width="8"/><polygon points="1130,428 1174,472 1130,516 1086,472" fill="#f59e36"/><circle cx="1410" cy="420" r="22" fill="none" stroke="#ffffff" stroke-opacity="0.55" stroke-width="6"/><text x="1130" y="376" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="800" font-size="52" fill="#ffffff">87.4M</text><text x="190" y="176" font-family="ui-monospace,monospace" font-weight="700" font-size="28" letter-spacing="6" fill="#f59e36">ESCORT PAYLOAD · CHECKPOINT 02</text></svg>`,
  // 04: Push Barricade
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#112233"/><stop offset="0.5" stop-color="#1c2434"/><stop offset="1" stop-color="#491d22"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><rect x="180" y="424" width="1240" height="52" rx="26" fill="#0c121c" stroke="#ffffff" stroke-opacity="0.16" stroke-width="4"/><rect x="380" y="434" width="420" height="32" rx="16" fill="#38bdf8" fill-opacity="0.8"/><rect x="800" y="434" width="496" height="32" rx="16" fill="#f59e36" fill-opacity="0.92"/><line x1="800" y1="260" x2="800" y2="640" stroke="#ffffff" stroke-opacity="0.3" stroke-width="4" stroke-dasharray="12 12"/><polygon points="1296,352 1328,400 1264,400" fill="#f59e36"/><text x="1296" y="320" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="800" font-size="60" fill="#ffffff">+42.8M</text><text x="410" y="320" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="44" fill="#93c5fd">28.1M</text><text x="800" y="730" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="28" letter-spacing="8" fill="#f59e36">TS-1 PUSH BARRICADE TELEMETRY</text></svg>`,
  // 05: Flashpoint 5-Zone
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#17162b"/><stop offset="0.58" stop-color="#2f2144"/><stop offset="1" stop-color="#141e2e"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><g stroke="#ffffff" stroke-opacity="0.18" stroke-width="4" fill="none"><rect x="310" y="156" width="220" height="220" rx="28"/><rect x="1070" y="156" width="220" height="220" rx="28"/><rect x="310" y="524" width="220" height="220" rx="28"/><rect x="1070" y="524" width="220" height="220" rx="28"/></g><g transform="translate(800 450) rotate(45)"><rect x="-132" y="-132" width="264" height="264" rx="32" fill="#a2352f" fill-opacity="0.44" stroke="#f59e36" stroke-width="8"/><rect x="-88" y="-88" width="176" height="176" rx="20" fill="none" stroke="#ffffff" stroke-opacity="0.45" stroke-width="4"/></g><text x="800" y="472" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="800" font-size="68" fill="#ffffff">PT-C</text><text x="420" y="284" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="48" fill="#ffffff" fill-opacity="0.38">A</text><text x="1180" y="284" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="48" fill="#f59e36">B</text><text x="420" y="652" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="48" fill="#93c5fd">D</text><text x="1180" y="652" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="48" fill="#ffffff" fill-opacity="0.38">E</text><text x="800" y="820" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="28" letter-spacing="7" fill="#f59e36">FLASHPOINT · SCORE 2 : 1</text></svg>`,
  // 06: SJTU Cup Double-Elimination Bracket
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#281216"/><stop offset="0.52" stop-color="#5c1f22"/><stop offset="1" stop-color="#151c29"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><g stroke="#ffffff" stroke-opacity="0.26" stroke-width="6" fill="none" stroke-linejoin="round"><path d="M 220 230 H 430 V 350 H 630"/><path d="M 220 470 H 430 V 350"/><path d="M 1380 230 H 1170 V 350 H 970"/><path d="M 1380 470 H 1170 V 350"/><path d="M 220 590 H 430 V 670 H 630"/><path d="M 1380 590 H 1170 V 670 H 970"/></g><g stroke="#f59e36" stroke-width="8" fill="none"><path d="M 430 350 H 650"/><path d="M 1170 350 H 950"/></g><circle cx="800" cy="410" r="116" fill="#141b27" fill-opacity="0.86" stroke="#f59e36" stroke-width="7"/><path d="M 748 444 L 800 352 L 852 444" fill="none" stroke="#ffffff" stroke-width="12" stroke-linecap="round" stroke-linejoin="round"/><text x="800" y="650" text-anchor="middle" font-family="ui-sans-serif,system-ui,sans-serif" font-weight="800" font-size="56" letter-spacing="4" fill="#ffffff">SJTU CUP</text><text x="800" y="710" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="26" letter-spacing="8" fill="#f59e36">DOUBLE ELIMINATION FINALS</text></svg>`,
  // 07: Teamfight Tempo ECG
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#0d232a"/><stop offset="0.58" stop-color="#153c48"/><stop offset="1" stop-color="#111824"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><path d="M 130 570 L 430 570 L 530 350 L 650 656 L 790 250 L 924 530 L 1080 530 L 1170 410 L 1260 530 L 1470 530" fill="none" stroke="#f59e36" stroke-width="11" stroke-linecap="round" stroke-linejoin="round"/><g fill="#ffffff" fill-opacity="0.16"><rect x="1250" y="156" width="56" height="184" rx="8"/><rect x="1186" y="220" width="184" height="56" rx="8"/></g><text x="190" y="204" font-family="ui-monospace,monospace" font-weight="700" font-size="30" letter-spacing="7" fill="#7dd3fc">VOD REVIEW &amp; TEMPO TELEMETRY</text></svg>`,
  // 08: Tank / Damage / Support Triad
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#171d2b"/><stop offset="0.52" stop-color="#2c2235"/><stop offset="1" stop-color="#4a201f"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><g transform="translate(420 430)"><circle r="124" fill="#0f172a" fill-opacity="0.56" stroke="#60a5fa" stroke-width="5"/><path d="M0 -56 L-44 -36 V4 C-44 36 -24 62 0 72 C24 62 44 36 44 4 V-36 Z" fill="#93c5fd"/></g><g transform="translate(800 430)"><circle r="136" fill="#0f172a" fill-opacity="0.56" stroke="#f59e36" stroke-width="6"/><rect x="-42" y="-48" width="20" height="84" rx="4" fill="#fcd34d"/><rect x="-10" y="-56" width="20" height="104" rx="4" fill="#f59e36"/><rect x="22" y="-48" width="20" height="84" rx="4" fill="#fcd34d"/></g><g transform="translate(1180 430)"><circle r="124" fill="#0f172a" fill-opacity="0.56" stroke="#34d399" stroke-width="5"/><path d="M-18 -52 H18 V-18 H52 V18 H18 V52 H-18 V18 H-52 V-18 H-18 Z" fill="#6ee7b7"/></g><text x="800" y="724" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="30" letter-spacing="8" fill="#f59e36">TANK · DAMAGE · SUPPORT TRIAD</text></svg>`,
  // 09: Hybrid Assault (Point A -> Payload)
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#141828"/><stop offset="0.55" stop-color="#282a48"/><stop offset="1" stop-color="#4e231c"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><rect x="240" y="310" width="280" height="280" rx="28" fill="#a2352f" fill-opacity="0.34" stroke="#f59e36" stroke-width="8"/><text x="380" y="474" text-anchor="middle" font-family="ui-sans-serif,system-ui,sans-serif" font-weight="800" font-size="88" fill="#ffffff">A</text><path d="M 520 450 H 1260" fill="none" stroke="#f59e36" stroke-width="14" stroke-dasharray="28 16"/><polygon points="1310,450 1246,410 1246,490" fill="#f59e36"/><circle cx="920" cy="450" r="24" fill="#141828" stroke="#ffffff" stroke-width="8"/><text x="380" y="730" font-family="ui-monospace,monospace" font-weight="700" font-size="28" letter-spacing="7" fill="#f59e36">HYBRID · CAPTURE &amp; ESCORT</text></svg>`,
  // 10: Clash 5-Point Linear Tug
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="0.8"><stop offset="0" stop-color="#11263c"/><stop offset="0.5" stop-color="#1e1c30"/><stop offset="1" stop-color="#561c24"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><line x1="240" y1="450" x2="1360" y2="450" stroke="#ffffff" stroke-opacity="0.22" stroke-width="8"/><g transform="translate(260 450) rotate(45)"><rect x="-46" y="-46" width="92" height="92" rx="12" fill="#0e1726" stroke="#60a5fa" stroke-width="6"/></g><g transform="translate(530 450) rotate(45)"><rect x="-54" y="-54" width="108" height="108" rx="14" fill="#1e3a5f" stroke="#60a5fa" stroke-width="6"/></g><g transform="translate(800 450) rotate(45)"><rect x="-82" y="-82" width="164" height="164" rx="20" fill="#f59e36" fill-opacity="0.28" stroke="#f59e36" stroke-width="9"/></g><g transform="translate(1070 450) rotate(45)"><rect x="-54" y="-54" width="108" height="108" rx="14" fill="#4c1d24" stroke="#f87171" stroke-width="6"/></g><g transform="translate(1340 450) rotate(45)"><rect x="-46" y="-46" width="92" height="92" rx="12" fill="#0e1726" stroke="#f87171" stroke-width="6"/></g><text x="800" y="468" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="800" font-size="52" fill="#ffffff">C</text><text x="800" y="730" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="28" letter-spacing="8" fill="#f59e36">CLASH · LINEAR FIVE-POINT FRONT</text></svg>`,
  // 11: Minhang x Xuhui Dual Campus Derby
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#2b1218"/><stop offset="0.5" stop-color="#192030"/><stop offset="1" stop-color="#10293d"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><circle cx="480" cy="450" r="210" fill="none" stroke="#a2352f" stroke-width="8" stroke-opacity="0.8"/><circle cx="480" cy="450" r="145" fill="none" stroke="#f59e36" stroke-width="3" stroke-dasharray="14 10"/><circle cx="1120" cy="450" r="210" fill="none" stroke="#38bdf8" stroke-width="8" stroke-opacity="0.72"/><circle cx="1120" cy="450" r="145" fill="none" stroke="#ffffff" stroke-opacity="0.28" stroke-width="3" stroke-dasharray="14 10"/><line x1="480" y1="450" x2="1120" y2="450" stroke="#f59e36" stroke-width="8"/><text x="480" y="466" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="800" font-size="52" fill="#ffffff">MH</text><text x="1120" y="466" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="800" font-size="52" fill="#ffffff">XH</text><text x="800" y="760" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="28" letter-spacing="8" fill="#f59e36">MINHANG × XUHUI CAMPUS DERBY</text></svg>`,
  // 12: Gibraltar Orbital Launch Telemetry
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#091326"/><stop offset="0.65" stop-color="#1b355c"/><stop offset="1" stop-color="#4e2e1e"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><path d="M -100 840 Q 800 560 1700 840" fill="none" stroke="#60a5fa" stroke-opacity="0.38" stroke-width="6"/><path d="M 280 740 Q 740 160 1290 250" fill="none" stroke="#f59e36" stroke-width="10" stroke-linecap="round"/><polygon points="1320,255 1265,222 1274,280" fill="#ffffff"/><circle cx="280" cy="740" r="16" fill="#f59e36"/><text x="240" y="190" font-family="ui-monospace,monospace" font-weight="700" font-size="30" letter-spacing="7" fill="#93c5fd">WATCHPOINT · ORBITAL ASCENT</text></svg>`,
  // 13: Ilios Aegean Well Radar
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#0d2a47"/><stop offset="0.55" stop-color="#154d75"/><stop offset="1" stop-color="#111e30"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><circle cx="800" cy="450" r="280" fill="none" stroke="#ffffff" stroke-opacity="0.16" stroke-width="4"/><circle cx="800" cy="450" r="200" fill="none" stroke="#38bdf8" stroke-opacity="0.45" stroke-width="8"/><circle cx="800" cy="450" r="118" fill="#091829" stroke="#f59e36" stroke-width="10"/><line x1="800" y1="130" x2="800" y2="290" stroke="#ffffff" stroke-opacity="0.25" stroke-width="4"/><line x1="800" y1="610" x2="800" y2="770" stroke="#ffffff" stroke-opacity="0.25" stroke-width="4"/><text x="800" y="810" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="28" letter-spacing="8" fill="#fcd34d">AEGEAN CONTROL · POINT CAPTURE</text></svg>`,
  // 14: Dorado Night Ziggurat Contour
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#141326"/><stop offset="0.55" stop-color="#2a2042"/><stop offset="1" stop-color="#4d2b18"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><polygon points="360,740 800,220 1240,740" fill="#f59e36" fill-opacity="0.12" stroke="#f59e36" stroke-width="8"/><polygon points="480,740 800,360 1120,740" fill="none" stroke="#ffffff" stroke-opacity="0.24" stroke-width="4"/><polygon points="600,740 800,500 1000,740" fill="#a2352f" fill-opacity="0.4"/><circle cx="800" cy="220" r="18" fill="#fcd34d"/><text x="800" y="820" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="28" letter-spacing="8" fill="#f59e36">NIGHT ESCORT · LUMÉRICO GRID</text></svg>`,
  // 15: Ultimate Economy 100% Ready
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#19151e"/><stop offset="0.5" stop-color="#3b1d24"/><stop offset="1" stop-color="#151e2d"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><circle cx="800" cy="430" r="228" fill="none" stroke="#f59e36" stroke-width="22" stroke-dasharray="58 14"/><circle cx="800" cy="430" r="176" fill="#121824" fill-opacity="0.72" stroke="#ffffff" stroke-opacity="0.3" stroke-width="4"/><text x="800" y="458" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="800" font-size="96" fill="#ffffff">100%</text><text x="800" y="756" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="28" letter-spacing="8" fill="#f59e36">ULTIMATE READY · ENGAGE NOW</text></svg>`,
  // 16: 1v1 Mystery Duel Arena Lock
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#4e1920"/><stop offset="0.5" stop-color="#171d2b"/><stop offset="1" stop-color="#132e4f"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><polygon points="0,0 730,0 610,900 0,900" fill="#a2352f" fill-opacity="0.22"/><polygon points="990,0 1600,0 1600,900 870,900" fill="#38bdf8" fill-opacity="0.16"/><line x1="860" y1="110" x2="740" y2="790" stroke="#f59e36" stroke-width="10"/><text x="430" y="485" text-anchor="middle" font-family="ui-sans-serif,system-ui,sans-serif" font-weight="800" font-size="112" fill="#ffffff">1</text><text x="800" y="476" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="800" font-size="56" fill="#f59e36">VS</text><text x="1170" y="485" text-anchor="middle" font-family="ui-sans-serif,system-ui,sans-serif" font-weight="800" font-size="112" fill="#ffffff">1</text><text x="800" y="790" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="28" letter-spacing="8" fill="#f59e36">ARENA DUEL · MIRROR MATCHUP</text></svg>`,
  // 17: Rookie Bootcamp Tactical Drill
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#112224"/><stop offset="0.55" stop-color="#1a383b"/><stop offset="1" stop-color="#29211b"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><g stroke="#5eead4" stroke-opacity="0.24" stroke-width="3" fill="none"><circle cx="800" cy="430" r="240"/><circle cx="800" cy="430" r="160"/><circle cx="800" cy="430" r="80"/><line x1="480" y1="430" x2="1120" y2="430"/><line x1="800" y1="110" x2="800" y2="750"/></g><circle cx="800" cy="430" r="16" fill="#f59e36"/><text x="800" y="770" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="28" letter-spacing="8" fill="#5eead4">CAMPUS BOOTCAMP &amp; AIM WORKSHOP</text></svg>`,
  // 18: Shanghai Varsity Invitational
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#23121a"/><stop offset="0.52" stop-color="#481d28"/><stop offset="1" stop-color="#132238"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><path d="M 800 150 L 1040 245 V 470 C 1040 620 936 726 800 774 C 664 726 560 620 560 470 V 245 Z" fill="#121824" fill-opacity="0.72" stroke="#f59e36" stroke-width="9"/><path d="M 730 510 L 800 375 L 870 510" fill="none" stroke="#ffffff" stroke-width="14" stroke-linecap="round" stroke-linejoin="round"/><text x="800" y="612" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="800" font-size="42" letter-spacing="6" fill="#f59e36">SHANGHAI</text><text x="800" y="842" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="26" letter-spacing="8" fill="#ffffff" fill-opacity="0.8">INTER-UNIVERSITY INVITATIONAL</text></svg>`,
  // 19: Season Finale Grand Stage
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#2c1614"/><stop offset="0.55" stop-color="#191d2b"/><stop offset="1" stop-color="#0d111a"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><polygon points="240,0 440,0 760,680 580,680" fill="#f59e36" fill-opacity="0.14"/><polygon points="1360,0 1160,0 840,680 1020,680" fill="#a2352f" fill-opacity="0.22"/><rect x="440" y="680" width="720" height="24" rx="12" fill="#f59e36"/><text x="800" y="480" text-anchor="middle" font-family="ui-sans-serif,system-ui,sans-serif" font-weight="800" font-size="92" letter-spacing="6" fill="#ffffff">GRAND FINALS</text><text x="800" y="556" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="28" letter-spacing="8" fill="#f59e36">SJTU OVERWATCH CHAMPIONSHIP</text></svg>`,
  // 20: Late-Night Custom Scrim 5v5 Lobby Matrix
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#101827"/><stop offset="0.5" stop-color="#1c273c"/><stop offset="1" stop-color="#3a1c22"/></linearGradient></defs><rect width="1600" height="900" fill="url(#g)"/><g fill="#38bdf8" fill-opacity="0.26" stroke="#38bdf8" stroke-width="3"><rect x="250" y="250" width="420" height="58" rx="10"/><rect x="250" y="330" width="420" height="58" rx="10"/><rect x="250" y="410" width="420" height="58" rx="10"/><rect x="250" y="490" width="420" height="58" rx="10"/><rect x="250" y="570" width="420" height="58" rx="10"/></g><g fill="#f59e36" fill-opacity="0.24" stroke="#f59e36" stroke-width="3"><rect x="930" y="250" width="420" height="58" rx="10"/><rect x="930" y="330" width="420" height="58" rx="10"/><rect x="930" y="410" width="420" height="58" rx="10"/><rect x="930" y="490" width="420" height="58" rx="10"/><rect x="930" y="570" width="420" height="58" rx="10"/></g><text x="800" y="462" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="800" font-size="64" fill="#ffffff">VS</text><text x="800" y="748" text-anchor="middle" font-family="ui-monospace,monospace" font-weight="700" font-size="28" letter-spacing="8" fill="#f59e36">CUSTOM LOBBY · 5V5 SCRIM NIGHT</text></svg>`,
]

for (let i = 0; i < TACTICAL_SVGS.length; i++) {
  const fname = `event-${String(i + 1).padStart(2, "0")}.svg`
  fs.writeFileSync(path.join(tacticalDir, fname), TACTICAL_SVGS[i], "utf8")
}
console.log(`Generated ${TACTICAL_SVGS.length} tactical event cover SVGs`)

// 4. Transcode all 55 avatars (256x256 WebP with alpha) and 24 posters (960x540 WebP) via headless Chrome Canvas
const server = http.createServer((req, res) => {
  if (req.url === "/worker.html") {
    res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" })
    res.end(`<!doctype html><script>
      async function loadImg(src) {
        const img = new Image();
        img.crossOrigin = "anonymous";
        img.src = src;
        await img.decode();
        return img;
      }
      window.encodeBatch = async function(items, w, h, q, preserveSquare) {
        const out = [];
        for (const item of items) {
          const img = await loadImg(item.url);
          const c = document.createElement("canvas");
          c.width = w; c.height = h;
          const ctx = c.getContext("2d");
          if (preserveSquare) {
            ctx.drawImage(img, 0, 0, w, h);
          } else {
            const targetRatio = w / h;
            const srcRatio = img.naturalWidth / img.naturalHeight;
            let sx = 0, sy = 0, sw = img.naturalWidth, sh = img.naturalHeight;
            if (srcRatio > targetRatio) {
              sw = sh * targetRatio;
              sx = (img.naturalWidth - sw) / 2;
            } else {
              sh = sw / targetRatio;
              sy = (img.naturalHeight - sh) * 0.22;
            }
            ctx.drawImage(img, sx, sy, sw, sh, 0, 0, w, h);
          }
          out.push({ id: item.id, b64: c.toDataURL("image/webp", q).split(",")[1] });
        }
        return out;
      };
    <\/script>`)
    return
  }
  const fp = path.join(tmpDir, decodeURIComponent(req.url))
  if (fs.existsSync(fp) && fs.statSync(fp).isFile()) {
    res.writeHead(200)
    fs.createReadStream(fp).pipe(res)
  } else {
    res.writeHead(404)
    res.end()
  }
})

server.listen(0, "127.0.0.1", async () => {
  const port = server.address().port
  const cdpPort = 9500 + Math.floor(Math.random() * 400)
  const profileDir = "/tmp/ow-313-cdp-" + Date.now()
  const chrome = spawn("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", [
    "--headless=new", "--disable-gpu", "--no-first-run",
    "--user-data-dir=" + profileDir, "--remote-debugging-port=" + cdpPort,
    `http://127.0.0.1:${port}/worker.html`,
  ])

  let wsUrl = null
  for (let i = 0; i < 40; i++) {
    await new Promise((r) => setTimeout(r, 150))
    try {
      const list = await fetch(`http://127.0.0.1:${cdpPort}/json/list`).then((r) => r.json())
      const page = list.find((x) => x.url.includes("/worker.html"))
      if (page?.webSocketDebuggerUrl) { wsUrl = page.webSocketDebuggerUrl; break }
    } catch {}
  }
  const ws = new WebSocket(wsUrl)
  await new Promise((r) => ws.addEventListener("open", r))
  await new Promise((r) => setTimeout(r, 400))

  let msgId = 1
  const call = (method, params) => new Promise((resolve) => {
    const id = msgId++
    const handler = (ev) => {
      const msg = JSON.parse(ev.data)
      if (msg.id === id) { ws.removeEventListener("message", handler); resolve(msg.result) }
    }
    ws.addEventListener("message", handler)
    ws.send(JSON.stringify({ id, method, params }))
  })

  const avatarInputs = heroes.map((h) => ({ id: h.id, url: `/avatars/${h._rawFile}` }))
  const encAvatars = (await call("Runtime.evaluate", {
    expression: `window.encodeBatch(${JSON.stringify(avatarInputs)}, 256, 256, 0.86, true)`,
    awaitPromise: true,
    returnByValue: true,
  })).result.value

  for (const a of encAvatars) {
    fs.writeFileSync(path.join(avatarsDir, `${a.id}.webp`), Buffer.from(a.b64, "base64"))
  }

  const posterInputs = rawPosters.map((p) => ({ id: p.slug, url: `/posters/${p.rawName}` }))
  const encPosters = (await call("Runtime.evaluate", {
    expression: `window.encodeBatch(${JSON.stringify(posterInputs)}, 960, 540, 0.80, false)`,
    awaitPromise: true,
    returnByValue: true,
  })).result.value

  for (const p of encPosters) {
    fs.writeFileSync(path.join(postersDir, `${p.id}.webp`), Buffer.from(p.b64, "base64"))
  }

  console.log(`Saved ${encAvatars.length} WebP avatars and ${encPosters.length} WebP posters!`)
  console.log("Hero slugs:", JSON.stringify(heroes.map((h) => h.id)))

  ws.close()
  chrome.kill("SIGTERM")
  server.close()
  await new Promise((r) => setTimeout(r, 450))
  try { fs.rmSync(profileDir, { recursive: true, force: true }) } catch {}
  try { fs.rmSync(tmpDir, { recursive: true, force: true }) } catch {}
})
