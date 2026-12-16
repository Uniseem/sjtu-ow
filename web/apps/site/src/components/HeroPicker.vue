<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from "vue"
import {
  HERO_ROLE_GROUPS,
  HERO_ROSTER,
  heroEntry,
  normalizeHeroList,
  type HeroRole,
  type HeroRosterEntry,
} from "@sjtu-ow/shared/pictures"

const props = defineProps<{
  value: readonly string[]
  disabled?: boolean
}>()

const emit = defineEmits<{
  choose: [heroes: string[]]
}>()

const activeRole = ref<"all" | HeroRole>("all")
const limitNotice = ref(false)
let noticeTimer: ReturnType<typeof setTimeout> | null = null

const selectedNames = computed<string[]>(() => normalizeHeroList(props.value, 3))

const selectedSlots = computed<(HeroRosterEntry | null)[]>(() => {
  const entries = selectedNames.value.map((name) => heroEntry(name)).filter((item): item is HeroRosterEntry => item !== null)
  return [entries[0] ?? null, entries[1] ?? null, entries[2] ?? null]
})

const roleFilterTabs = computed(() => [
  { code: "all" as const, label: "全部", count: HERO_ROSTER.length },
  ...HERO_ROLE_GROUPS.map((g) => ({
    code: g.code,
    label: g.label,
    count: HERO_ROSTER.filter((h) => h.role === g.code).length,
  })),
])

const visibleDivisions = computed(() =>
  HERO_ROLE_GROUPS
    .filter((g) => activeRole.value === "all" || activeRole.value === g.code)
    .map((g) => ({
      ...g,
      heroes: HERO_ROSTER.filter((h) => h.role === g.code),
    })),
)

function selectedIndex(name: string): number {
  return selectedNames.value.indexOf(name)
}

function flashLimit(): void {
  limitNotice.value = true
  if (noticeTimer) clearTimeout(noticeTimer)
  noticeTimer = setTimeout(() => {
    limitNotice.value = false
    noticeTimer = null
  }, 2400)
}

function toggleHero(name: string): void {
  if (props.disabled) return
  const current = selectedNames.value
  const idx = current.indexOf(name)
  if (idx >= 0) {
    limitNotice.value = false
    emit("choose", current.filter((item) => item !== name))
    return
  }
  if (current.length >= 3) {
    flashLimit()
    return
  }
  limitNotice.value = false
  emit("choose", [...current, name])
}

function removeHero(name: string): void {
  if (props.disabled) return
  limitNotice.value = false
  emit("choose", selectedNames.value.filter((item) => item !== name))
}

function clearAll(): void {
  if (props.disabled || !selectedNames.value.length) return
  limitNotice.value = false
  emit("choose", [])
}

onBeforeUnmount(() => {
  if (noticeTimer) clearTimeout(noticeTimer)
})
</script>

<template>
  <div class="c-heropick" data-hero-picker>
    <div class="c-heropick__hud">
      <div class="c-heropick__loadout">
        <div class="c-heropick__status">
          <span class="c-heropick__kicker">HERO SELECT</span>
          <span class="c-heropick__count">已选 <b>{{ selectedNames.length }}</b> / 3（非必填）</span>
          <button
            v-if="selectedNames.length"
            type="button"
            class="c-heropick__clear"
            :disabled="disabled"
            data-hero-clear
            @click="clearAll"
          >
            清空
          </button>
        </div>
        <div class="c-heropick__slots" role="list" aria-label="已选常用英雄槽位">
          <template v-for="(slot, idx) in selectedSlots" :key="idx">
            <button
              v-if="slot"
              type="button"
              role="listitem"
              class="c-heropick__slot is-filled"
              :class="`is-role-${slot.role}`"
              :disabled="disabled"
              :aria-label="`取消选择常用英雄 ${slot.name}`"
              :data-hero-slot="slot.slug"
              @click="removeHero(slot.name)"
            >
              <span class="c-heropick__slot-avatar">
                <img :src="slot.avatar" :alt="slot.name" width="96" height="96" decoding="async">
              </span>
              <span class="c-heropick__slot-meta">
                <span class="c-heropick__slot-index">#{{ idx + 1 }}</span>
                <span class="c-heropick__slot-name">
                  <span :class="['c-roleicon', `c-roleicon--${slot.role}`]" aria-hidden="true"></span>
                  {{ slot.name }}
                </span>
              </span>
              <span class="c-heropick__slot-remove" aria-hidden="true">×</span>
            </button>
            <div v-else role="listitem" class="c-heropick__slot is-empty" data-hero-slot-empty>
              <span class="c-heropick__slot-placeholder" aria-hidden="true">{{ idx + 1 }}</span>
              <span class="c-heropick__slot-meta">
                <span class="c-heropick__slot-index">槽位 0{{ idx + 1 }}</span>
                <span class="c-heropick__slot-hint">未选择 · 选填</span>
              </span>
            </div>
          </template>
        </div>
        <p v-if="limitNotice" class="c-heropick__limit" role="status" data-hero-limit>
          最多选择 3 位常用英雄，点击上方槽位或已点亮的英雄头像即可更换。
        </p>
      </div>

      <div class="c-heropick__filters" role="tablist" aria-label="按职责筛选英雄">
        <button
          v-for="tab in roleFilterTabs"
          :key="tab.code"
          type="button"
          role="tab"
          class="c-heropick__filter"
          :class="{ 'is-active': activeRole === tab.code }"
          :aria-selected="activeRole === tab.code"
          :data-hero-filter="tab.code"
          @click="activeRole = tab.code"
        >
          <span v-if="tab.code !== 'all'" :class="['c-roleicon', `c-roleicon--${tab.code}`]" aria-hidden="true"></span>
          <span>{{ tab.label }}</span>
          <small>{{ tab.count }}</small>
        </button>
      </div>
    </div>

    <div class="c-heropick__deck" :class="{ 'is-single': activeRole !== 'all' }">
      <section
        v-for="division in visibleDivisions"
        :key="division.code"
        class="c-heropick__division"
        :class="`is-role-${division.code}`"
        :aria-label="`${division.label}英雄`"
      >
        <header class="c-heropick__divhead">
          <span :class="['c-roleicon', `c-roleicon--${division.code}`]" aria-hidden="true"></span>
          <h3>{{ division.label }}</h3>
          <span class="c-heropick__divline" aria-hidden="true"></span>
        </header>
        <div class="c-heropick__grid">
          <button
            v-for="hero in division.heroes"
            :key="hero.slug"
            type="button"
            class="c-heropick__tile"
            :class="[
              `is-role-${hero.role}`,
              {
                'is-selected': selectedIndex(hero.name) >= 0,
                'is-dimmed': selectedNames.length >= 3 && selectedIndex(hero.name) < 0,
              },
            ]"
            :disabled="disabled"
            :aria-pressed="selectedIndex(hero.name) >= 0"
            :title="hero.name"
            :data-hero-tile="hero.slug"
            @click="toggleHero(hero.name)"
          >
            <span class="c-heropick__portrait">
              <img :src="hero.avatar" :alt="hero.name" width="128" height="128" loading="lazy" decoding="async">
              <span v-if="selectedIndex(hero.name) >= 0" class="c-heropick__badge" aria-hidden="true">
                {{ selectedIndex(hero.name) + 1 }}
              </span>
            </span>
            <span class="c-heropick__label">{{ hero.name }}</span>
          </button>
        </div>
      </section>
    </div>
  </div>
</template>
