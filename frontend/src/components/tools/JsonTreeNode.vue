<template>
  <div v-if="visible && isContainer" class="jt-node" :data-json-path="path">
    <div class="jt-line" :class="{ 'is-clickable': collapsible, 'is-current': isActive }" @click="toggle">
      <span v-if="collapsible" class="jt-caret">{{ isCollapsed ? '▸' : '▾' }}</span>
      <span v-else class="jt-caret jt-caret-empty"></span>
      <span v-if="name !== null" class="tok-key" v-html="keyHtml"></span>
      <span v-if="name !== null" class="jt-colon">:</span>
      <span class="jt-brace">{{ isArray ? '[' : '{' }}</span>
      <template v-if="isCollapsed">
        <span class="jt-summary">{{ isArray ? '[…]' : '{…}' }} {{ summary }}</span>
        <span v-if="!isLast" class="jt-comma">,</span>
      </template>
      <span class="jt-actions">
        <button
          type="button"
          class="jt-action-btn"
          :title="t('tools.jsonCopyValue')"
          :aria-label="t('tools.jsonCopyValue')"
          @click.stop="copyValue"
        >
          <Copy :size="12" />
        </button>
        <button
          type="button"
          class="jt-action-btn"
          :title="t('tools.jsonCopyPath')"
          :aria-label="t('tools.jsonCopyPath')"
          @click.stop="copyPath"
        >
          <Link :size="12" />
        </button>
      </span>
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
          :query="query"
          :matched-paths="matchedPaths"
          :expand-paths="expandPaths"
          :active-path="activePath"
        />
      </div>
      <div class="jt-line">
        <span class="jt-caret jt-caret-empty"></span>
        <span class="jt-brace">{{ isArray ? ']' : '}' }}</span>
        <span v-if="!isLast" class="jt-comma">,</span>
      </div>
    </template>
  </div>
  <div v-else-if="visible" class="jt-node" :data-json-path="path">
    <div class="jt-line" :class="{ 'is-current': isActive }">
      <span class="jt-caret jt-caret-empty"></span>
      <span v-if="name !== null" class="tok-key" v-html="keyHtml"></span>
      <span v-if="name !== null" class="jt-colon">:</span>
      <span :class="tokenClass" class="jt-value" v-html="valueHtml"></span>
      <span v-if="!isLast" class="jt-comma">,</span>
      <span class="jt-actions">
        <button
          type="button"
          class="jt-action-btn"
          :title="t('tools.jsonCopyValue')"
          :aria-label="t('tools.jsonCopyValue')"
          @click.stop="copyValue"
        >
          <Copy :size="12" />
        </button>
        <button
          type="button"
          class="jt-action-btn"
          :title="t('tools.jsonCopyPath')"
          :aria-label="t('tools.jsonCopyPath')"
          @click.stop="copyPath"
        >
          <Link :size="12" />
        </button>
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { Copy, Link } from '@lucide/vue'
import { useI18n } from '../../i18n'
import { useCopyText } from '../../composables/useCopyText'
import { markMatchHtml } from '../../utils/jsonFormat'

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
  /** Active search query; empty/undefined disables filtering and marking. */
  query?: string
  /** Paths whose key or value matched the query (kept visible). */
  matchedPaths?: Set<string>
  /** Strict ancestors of matches (rendered expanded while searching). */
  expandPaths?: Set<string>
  /** Path of the current hit, highlighted as the active match. */
  activePath?: string | null
}>()

const { t } = useI18n()
const copy = useCopyText()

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

const queryActive = computed(() => (props.query ?? '').trim().length > 0)
const visible = computed(() => {
  if (!queryActive.value) return true
  return (props.matchedPaths?.has(props.path) ?? false) || (props.expandPaths?.has(props.path) ?? false)
})
// While searching, ancestors of matches stay expanded so hits are reachable.
const isCollapsed = computed(() =>
  props.collapsed.has(props.path) && !(queryActive.value && (props.expandPaths?.has(props.path) ?? false)),
)
const isActive = computed(() => queryActive.value && props.activePath === props.path)

function toggle() {
  if (!collapsible.value) return
  // Do not collapse/expand when the click ended a text selection drag.
  if ((window.getSelection?.()?.toString() ?? '') !== '') return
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

const keyHtml = computed(() =>
  props.name === null ? '' : markMatchHtml(JSON.stringify(props.name), props.query ?? '', isActive.value),
)
const valueHtml = computed(() => markMatchHtml(displayValue.value, props.query ?? '', isActive.value))

const summary = computed(() =>
  isArray.value
    ? t('tools.items', { n: children.value.length })
    : t('tools.keys', { n: children.value.length }),
)

function copyValue() {
  const v = props.value
  let text: string
  if (typeof v === 'string') text = v
  else if (v !== null && typeof v === 'object') text = JSON.stringify(v)
  else text = String(v)
  void copy(text)
}

function copyPath() {
  void copy(props.path)
}
</script>
