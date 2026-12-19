<template>
  <span
    class="lang-glyph"
    :class="{ single: glyph.length === 1 }"
    :style="{
      width: `${size}px`,
      height: `${size}px`,
      fontSize: `${glyph.length === 1 ? Math.round(size * 0.62) : Math.round(size * 0.5)}px`,
      borderRadius: size >= 18 ? '4px' : '3px',
    }"
    aria-hidden="true"
  >{{ glyph }}</span>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  lang: string
  size?: number
}>(), { size: 14 })

// Short language glyphs shown in the language menu (e.g. 简 / 繁 / En).
const GLYPHS: Record<string, string> = {
  'zh-CN': '简',
  'zh-TW': '繁',
  en: 'EN',
  ja: '日',
  ko: '한',
  de: 'DE',
  es: 'ES',
  fr: 'FR',
  ru: 'RU',
  pt: 'PT',
  vi: 'VI',
  tr: 'TR',
}

const glyph = computed(() => GLYPHS[props.lang] || props.lang.slice(0, 2).toUpperCase())
</script>

<style scoped>
.lang-glyph {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  box-sizing: border-box;
  border: 1px solid var(--border-subtle);
  border-radius: 3px;
  background: var(--bg-active);
  color: var(--text-secondary);
  font-family: var(--font-ui);
  font-size: 0.4375rem;
  font-weight: 600;
  line-height: 1;
  letter-spacing: -0.02em;
  user-select: none;
}

.lang-glyph.single {
  font-size: 0.5625rem;
  font-weight: 500;
}
</style>
