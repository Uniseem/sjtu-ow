// SJTU-OW 战队展示静态数据（不走后台数据库）。
// 后续更新校队阵容、新增战队或增补战绩荣誉，直接修改本文件即可。

export type SquadRole = "tank" | "damage" | "support" | "flex" | "coach"

export type SquadMember = {
  /** 队员昵称 / 位置名称 */
  name: string
  /** 可选游戏 ID（不需要强制带 #数字） */
  gameId?: string
  /** 位置：tank / damage / support / flex / coach */
  role: SquadRole
  /** 是否队长 */
  captain?: boolean
  /** 常用英雄（可选） */
  heroes?: string[]
  /** 一句话备注（可选） */
  note?: string
}

export type Squad = {
  /** 唯一标识，用于锚点 */
  id: string
  /** 队标短代号（如 I / II） */
  monogram: string
  /** 战队名称 */
  name: string
  /** 类别标签（如 校队主力 / 校队青训） */
  badge: string
  /** 战队简介 */
  tagline: string
  /** 主要战绩与荣誉（可选） */
  honors: string[]
  /** 成员阵容 */
  roster: SquadMember[]
}

export const SQUAD_ROLE_LABEL: Record<SquadRole, string> = {
  tank: "坦克",
  damage: "输出",
  support: "支援",
  flex: "全能",
  coach: "教练",
}

export const SQUADS: Squad[] = [
  {
    id: "sjtu-varsity",
    monogram: "I",
    name: "SJTU 校队一队",
    badge: "校队主力",
    tagline: "代表上海交通大学出征全国高校守望先锋赛事与沪上高校联赛。",
    honors: ["高校联赛代表队", "沪上高校邀请赛"],
    roster: [
      { name: "主坦位", role: "tank", captain: true, heroes: ["温斯顿", "D.Va", "拉玛刹"] },
      { name: "机动输出", role: "damage", heroes: ["猎空", "源氏", "回声"] },
      { name: "长枪输出", role: "damage", heroes: ["索杰恩", "艾什", "卡西迪"] },
      { name: "主支援", role: "support", heroes: ["安娜", "雾子", "朱诺"] },
      { name: "副支援", role: "support", heroes: ["卢西奥", "布里吉塔"] },
    ],
  },
  {
    id: "sjtu-academy",
    monogram: "II",
    name: "SJTU 校队二队",
    badge: "校队青训",
    tagline: "面向校内玩家的进阶训练梯队，日常参与约训、校内赛与高校交流赛。",
    honors: ["日常训练梯队", "常驻选拔"],
    roster: [
      { name: "坦克位", role: "tank", heroes: ["西格玛", "莱因哈特"] },
      { name: "输出位", role: "damage", heroes: ["士兵：76", "美", "法老之鹰"] },
      { name: "支援位", role: "support", heroes: ["巴蒂斯特", "伊拉锐", "禅雅塔"] },
      { name: "全能位", role: "flex", heroes: ["多位置补位"] },
    ],
  },
]
