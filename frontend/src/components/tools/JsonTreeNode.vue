<template>
  <div v-if="isContainer" class="jt-node">
    <div class="jt-line" :class="{ 'is-clickable': collapsible }" @click="toggle">
      <span v-if="collapsible" class="jt-caret">{{ isCollapsed ? '▸' : '▾' }}</span>
      <span v-else class="jt-caret jt-caret-empty"></span>
      <span v-if="name !== null" class="tok-key">"{{ name }}"</span>
      <span v-if="name !== null" class="jt-colon">:</span>
      <span class="jt-brace">{{ isArray ? '[' : '{' }}</span>
      <template v-if="isCollapsed">
        <span class="jt-summary">{{ isArray ? '[…]' : '{…}' }} {{ summary }}</span>
        <span v-if="!isLast" class="jt-comma">,</span>
      </template>
    </div>
    <template v-if="!isCollapsed">
      <div class="jt-children">
        <JsonTreeNode
          v-for="child in children"
          :key="child.path"
          :name="child.name"
          :value="child.value"
          :path="child.path"
          :is-last="child.isLast"
          :collapsed="collapsed"
        />
      </div>
      <div class="jt-line">
        <span class="jt-caret jt-caret-empty"></span>
        <span class="jt-brace">{{ isArray ? ']' : '}' }}</span>
        <span v-if="!isLast" class="jt-comma">,</span>
      </div>
    </template>
  </div>
  <div v-else class="jt-line">
    <span class="jt-caret jt-caret-empty"></span>
    <span v-if="name !== null" class="tok-key">"{{ name }}"</span>
    <span v-if="name !== null" class="jt-colon">:</span>
    <span :class="tokenClass" class="jt-value">{{ displayValue }}</span>
    <span v-if="!isLast" class="jt-comma">,</span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from '../../i18n'

// Recursive node of the collapsible JSON tree rendered by JsonTool. Lines are
// laid out with flex so the rendered structure matches standard JSON output
// (keys quoted, strings re-escaped, trailing commas) without relying on
// whitespace-sensitive text nodes.
const props = defineProps<{
  name: string | null
  value: unknown
  path: string
  isLast?: boolean
  collapsed: Set<string>
}>()

const { t } = useI18n()

const isArray = computed(() => Array.isArray(props.value))
const isObject = computed(() => !isArray.value && typeof props.value === 'object' && props.value !== null)
const isContainer = computed(() => isArray.value || isObject.value)

const children = computed(() => {
  if (isArray.value) {
    const arr = props.value as unknown[]
    return arr.map((v, i) => ({ name: null as string | null, value: v, path: `${props.path}[${i}]`, isLast: i === arr.length - 1 }))
  }
  if (isObject.value) {
    const entries = Object.entries(props.value as Record<string, unknown>)
    return entries.map(([k, v], i) => ({ name: k, value: v, path: `${props.path}.${k}`, isLast: i === entries.length - 1 }))
  }
  return [] as { name: string | null; value: unknown; path: string; isLast: boolean }[]
})

const collapsible = computed(() => isContainer.value && children.value.length > 0)
const isCollapsed = computed(() => props.collapsed.has(props.path))

function toggle() {
  if (!collapsible.value) return
  if (props.collapsed.has(props.path)) props.collapsed.delete(props.path)
  else props.collapsed.add(props.path)
}

const tokenClass = computed(() => {
  const v = props.value
  if (typeof v === 'string') return 'tok-string'
  if (typeof v === 'number') return 'tok-number'
  if (typeof v === 'boolean') return 'tok-bool'
  return 'tok-null'
})

const displayValue = computed(() => {
  const v = props.value
  if (typeof v === 'string') return JSON.stringify(v)
  if (v === null) return 'null'
  return String(v)
})

const summary = computed(() =>
  isArray.value
    ? t('tools.items', { n: children.value.length })
    : t('tools.keys', { n: children.value.length }),
)
</script>
