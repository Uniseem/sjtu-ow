import { describe, expect, test } from "vitest"
import {
  isRedundantSquadRoleName,
  resolveSquadDeclaration,
  resolveSquadIdentity,
  splitBattleTag,
} from "./squad-card"
import { render } from "./entry-server"

describe("squad player card identity & declaration resolution (354)", () => {
  test("recognises redundant role/sub-role titles while preserving real player nicknames", () => {
    for (const roleWord of [
      "副奶",
      "主奶",
      "主坦",
      "副坦",
      "第二输出",
      "第一输出",
      "全能补位",
      "青训输出",
      "青训支援",
      "公开队支援",
      "教练",
      "替补辅助",
    ]) {
      expect(isRedundantSquadRoleName(roleWord), roleWord).toBe(true)
    }

    for (const nickname of ["星河", "虚构枪男", "真实选手", "夜蛾", "Zen", "Leave"]) {
      expect(isRedundantSquadRoleName(nickname), nickname).toBe(false)
    }
  })

  test("eliminates redundant sub-role labels and duplicate BattleTag stems in favour of clean BattleTag handle", () => {
    expect(splitBattleTag("Zen#3333")).toEqual({ stem: "Zen", discriminator: "#3333" })
    expect(splitBattleTag("Leave")).toEqual({ stem: "Leave", discriminator: "" })

    // Sub-role placeholder ("副奶", "主奶", "第二输出") -> dropped, BattleTag promoted
    expect(resolveSquadIdentity({ name: "副奶", game_id: "Zen#3333" })).toEqual({
      primary: "Zen",
      tag: "#3333",
      secondary: "",
    })
    expect(resolveSquadIdentity({ name: "主奶", game_id: "Mercy#2222" })).toEqual({
      primary: "Mercy",
      tag: "#2222",
      secondary: "",
    })
    expect(resolveSquadIdentity({ name: "第二输出", game_id: "Widow#0001" })).toEqual({
      primary: "Widow",
      tag: "#0001",
      secondary: "",
    })

    // Duplicate stem ("zen" + "Zen#3333") -> deduplicated into single primary handle
    expect(resolveSquadIdentity({ name: "zen", game_id: "Zen#3333" })).toEqual({
      primary: "Zen",
      tag: "#3333",
      secondary: "",
    })

    // Distinct real player nickname + BattleTag -> both preserved hierarchically
    expect(resolveSquadIdentity({ name: "星河", game_id: "Star#2077" })).toEqual({
      primary: "星河",
      tag: "",
      secondary: "Star#2077",
    })

    // Name only (no BattleTag)
    expect(resolveSquadIdentity({ name: "夜蛾", game_id: "" })).toEqual({
      primary: "夜蛾",
      tag: "",
      secondary: "",
    })
  })

  test("prioritises player personal motto over note, then Hitokoto quote, then deterministic fallback", () => {
    expect(
      resolveSquadDeclaration({
        id: 11,
        motto: "举盾向前，寸步不让。",
        note: "管理备注",
        quote: "随机名言",
      }),
    ).toEqual({
      text: "举盾向前，寸步不让。",
      isPersonal: true,
    })

    expect(
      resolveSquadDeclaration({
        id: 12,
        motto: "",
        note: "猎空专精，随时待命。",
        quote: "随机名言",
      }),
    ).toEqual({
      text: "猎空专精，随时待命。",
      isPersonal: true,
    })

    expect(
      resolveSquadDeclaration({
        id: 15,
        motto: "",
        note: "",
        quote: "功崇惟志，业广惟勤。",
      }),
    ).toEqual({
      text: "功崇惟志，业广惟勤。",
      isPersonal: false,
    })

    const fb = resolveSquadDeclaration({ id: 15, motto: "", note: "", quote: "" })
    expect(fb.isPersonal).toBe(false)
    expect(fb.text.length).toBeGreaterThanOrEqual(4)
  })

  test("SSR renders SquadCard without '副奶', placing motto and Hitokoto quote in the middle zone", async () => {
    const out = await render("/teams/", {
      apiBase: "http://api.test",
      fetch: async (input) => {
        const path = new URL(String(input)).pathname
        if (path === "/api/teams") {
          return new Response(
            JSON.stringify({
              teams: [
                {
                  id: 1,
                  slug: "sjtu-varsity",
                  name: "SJTU 校队一队",
                  badge: "校队主力",
                  tagline: "",
                  honors: [],
                  roster: [
                    {
                      id: 11,
                      user_id: 42,
                      name: "星河",
                      game_id: "RealTank#1234",
                      role: "tank",
                      captain: true,
                      heroes: ["温斯顿"],
                      avatar_image_id: null,
                      default_avatar_image_id: null,
                      note: "",
                      motto: "主坦位，欢迎来切磋。",
                      quote: "",
                    },
                    {
                      id: 15,
                      user_id: null,
                      name: "副奶",
                      game_id: "Zen#3333",
                      role: "support",
                      captain: false,
                      heroes: ["禅雅塔", "安娜"],
                      avatar_image_id: null,
                      default_avatar_image_id: null,
                      note: "",
                      motto: "",
                      quote: "体验宁静，化入瞳仁。",
                    },
                  ],
                },
              ],
            }),
            { headers: { "content-type": "application/json" } },
          )
        }
        return new Response(JSON.stringify({ user: null }), { headers: { "content-type": "application/json" } })
      },
      headers: { get: () => null },
    })

    if (out.kind !== "page") throw new Error("expected SSR page")
    expect(out.html).not.toContain("副奶")
    expect(out.html).toContain("<span>Zen</span><span class=\"c-tm-card__tag\">#3333</span>")
    expect(out.html).toContain("主坦位，欢迎来切磋。")
    expect(out.html).toContain("体验宁静，化入瞳仁。")
    expect(out.html).toContain("c-tm-card__motto-zone")
  })
})
