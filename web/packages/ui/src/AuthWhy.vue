<script setup lang="ts">
import CIcon from "./CIcon.vue"
</script>
<template>
  <aside class="c-why hidden lg:block" aria-label="注册以后可以">
    <p class="c-why__title">注册以后可以</p>
    <ul>
      <li><span class="c-why__icon c-quick__tile--butter"><CIcon name="calendar" class="size-5" /></span><span><span class="font-semibold">报名活动</span><span class="mt-1 block text-sm text-fg-2">绑定游戏 ID 和联系方式，选能打的位置即可报名社区活动。</span></span></li>
      <li><span class="c-why__icon c-quick__tile--lilac"><CIcon name="users" class="size-5" /></span><span><span class="font-semibold">认识同好</span><span class="mt-1 block text-sm text-fg-2">在成员墙展示常用位置与游戏 ID，并按需公开段位和联系方式。</span></span></li>
      <li><span class="c-why__icon c-quick__tile--blush"><CIcon name="pen" class="size-5" /></span><span><span class="font-semibold">评论和投稿</span><span class="mt-1 block text-sm text-fg-2">在文章下面讨论，把攻略、战报、心得投到新闻里。</span></span></li>
    </ul>
    <p class="mt-4 text-sm text-fg-2">注册要验证邮箱。交大邮箱和其他邮箱都可以。</p>
  </aside>
</template>
