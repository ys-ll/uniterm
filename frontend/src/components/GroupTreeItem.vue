<template>
  <!-- Group header -->
  <div
    class="group-header"
    :class="{
      focused: focusedId === 'group:' + node.group.id,
      'drag-over': dragOverId === node.group.id,
      'drop-before': dropIndicator?.id === node.group.id && dropIndicator?.position === 'before',
      'drop-after': dropIndicator?.id === node.group.id && dropIndicator?.position === 'after',
    }"
    :style="{ paddingLeft: (4 + depth * 16) + 'px' }"
    draggable="true"
    @click="onToggle"
    @contextmenu.prevent="onCtxMenu"
    @dragstart.stop="onGrpDragStart"
    @dragover.prevent="onGrpDragOver"
    @dragleave="onGrpDragLeave"
    @drop.prevent="onGrpDrop"
  >
    <span class="group-arrow">
      <el-icon size="0.875rem" v-if="expanded.has(node.group.id)"><ChevronDown /></el-icon>
      <el-icon size="0.875rem" v-else><ChevronRight /></el-icon>
    </span>
    <span class="group-folder" :style="{ color: connectionGroupColor(node.group.color) }">
      <component :is="resolveGroupIcon(node.group, expanded.has(node.group.id))" :size="'0.875rem'" />
    </span>
    <!-- Inline rename (issue #1732): the header turns into an edit field; the
         folder stays clickable-toggled around it since RenameInput stops
         clicks. -->
    <RenameInput
      v-if="groupRename?.isRenamingGroup(node.group.id)"
      class="group-name"
      :initial="node.group.name"
      @commit="groupRename.commitGroup(node.group, $event)"
      @cancel="groupRename.cancelGroup()"
    />
    <span v-else class="group-name">{{ node.group.name }}</span>
    <span v-if="totalCount > 0" class="group-count">{{ totalCount }}</span>
  </div>

  <!-- Children (when expanded): child groups first, then connections -->
  <template v-if="expanded.has(node.group.id)">
    <!-- Child groups (recursive) -->
    <GroupTreeItem
      v-for="child in node.children"
      :key="child.group.id"
      :node="child"
      :depth="depth + 1"
    />

    <!-- Connections -->
    <div
      v-for="conn in node.connections"
      :key="conn.id"
      class="connection-item indented"
      :data-conn-id="conn.id"
      :class="{
        active: selected.has(conn.id),
        'has-session': openConns.has(conn.id),
        'current-session': activeTabConnId === conn.id,
        'drop-before': dropIndicator?.id === conn.id && dropIndicator?.position === 'before',
        'drop-after': dropIndicator?.id === conn.id && dropIndicator?.position === 'after',
      }"
      :style="{ paddingLeft: (35 + depth * 16) + 'px' }"
      draggable="true"
      @dragstart="onConnDragStart($event, conn)"
      @dragend="onConnDragEnd"
      @dragover.prevent="onConnDragOver($event, conn)"
      @drop.prevent="onConnDrop($event, conn)"
      @click="onItemClick($event, conn)"
      @dblclick="onItemDblClick(conn)"
      @contextmenu.prevent="onConnCtxMenu($event, conn)"
    >
      <span class="conn-icon" :style="{ '--conn-color': connectionBrandColor(conn) ?? (openConns.has(conn.id) ? 'var(--accent)' : connectionTypeColor(conn)) }"><el-icon size="0.875rem"><component :is="connIcon(conn)" /></el-icon></span>
      <div class="conn-details">
        <RenameInput
          v-if="groupRename?.isRenamingConn(conn.id)"
          class="name"
          :initial="conn.name"
          @commit="groupRename.commitConn(conn, $event)"
          @cancel="groupRename.cancelConn()"
        />
        <span v-else class="name">{{ conn.name }}</span>
        <span class="conn-meta">
          <span class="host">{{ getSubtitle(conn) }}</span>
        </span>
      </div>
      <button
        v-if="showHostRowButtons"
        class="conn-fav-btn"
        :class="{ on: favoriteStore.isFavorite(conn.id) }"
        :title="favoriteStore.isFavorite(conn.id) ? t('sidebar.removeFromFavorites') : t('sidebar.addToFavorites')"
        @click.stop="favoriteStore.toggle(conn.id)"
      >
        <Star :size="'0.75rem'" />
      </button>
      <button v-if="showHostRowButtons" class="conn-more-btn" @click.stop="onMoreClick($event, conn)" :title="t('common.more')">
        <MoreHorizontal :size="'0.875rem'" />
      </button>
    </div>
  </template>
</template>

<script setup lang="ts">
import { inject, computed, type Ref } from 'vue'
import { ChevronDown, ChevronRight, MoreHorizontal, Star } from '@lucide/vue'
import type { ConnectionConfig, ConnectionGroup } from '../types/session'
import type { GroupTreeNode } from '../stores/connectionStore'
import RenameInput from './RenameInput.vue'
import { useFavoriteStore } from '../stores/favoriteStore'
import { useSettingsStore } from '../stores/settingsStore'
import { connectionBrandColor, connectionGroupColor, connectionTypeColor, resolveGroupIcon } from '../utils/connectionTypes'

const props = defineProps<{
  node: GroupTreeNode
  depth: number
}>()

// Recursive count of all connections in this subtree
const totalCount = computed(() => {
  function count(node: GroupTreeNode): number {
    let n = node.connections.length
    for (const child of node.children) n += count(child)
    return n
  }
  return count(props.node)
})

// Injected from Sidebar
const expanded = inject<Set<string>>('expandedGroups')!
const selected = inject<Set<string>>('selectedIds')!
// Keyboard focus ref; group headers use `group:<id>` pseudo-ids (#1717).
const focusedId = inject<Ref<string>>('focusedId')!
const openConns = inject<Set<string>>('openPanelConnIds')!
const activeTabConnId = inject<Ref<string | null>>('activeTabConnId')!
const dragOverId = inject<any>('dragOverGroupId')!
const dropIndicator = inject<any>('dropIndicator')!
const handlers = inject<any>('groupHandlers')!
const utils = inject<any>('utils')!
// Inline-rename state + commit handlers, provided by SidebarPanels (#1732).
const groupRename = inject<any>('connRename', null)

const { connIcon, getSubtitle, t } = utils

const favoriteStore = useFavoriteStore()
const settingsStore = useSettingsStore()
// Folder icon pair + color come from the connectionTypes registry ('group').
// Mirrors Sidebar: "right-click menu" host-list mode hides the hover
// star/⋯ buttons; the menu itself stays reachable via right-click (#934).
const showHostRowButtons = computed(() => settingsStore.settings.hostListMenuStyle !== 'rightclick')

function onToggle() {
  // Click selects the header (keyboard focus) and toggles it (#1717).
  handlers.onGroupHeaderClick(props.node.group)
}

function onCtxMenu(e: MouseEvent) {
  handlers.onGroupContextMenu(e, props.node.group)
}

function onGrpDragStart(e: DragEvent) {
  e.dataTransfer!.setData('text/plain', JSON.stringify({ type: 'group', id: props.node.group.id }))
  e.dataTransfer!.effectAllowed = 'move'
}

function onGrpDragOver(e: DragEvent) {
  handlers.onGroupDragOver(props.node.group.id, e)
}

function onGrpDragLeave() {
  handlers.onGroupDragLeave(props.node.group.id)
}

function onGrpDrop(e: DragEvent) {
  handlers.onGroupDrop(props.node.group.id, e)
}

function onConnDragStart(e: DragEvent, conn: ConnectionConfig) {
  handlers.onDragStart(e, conn)
}

function onConnDragEnd() {
  handlers.onDragEnd()
}

function onConnDragOver(e: DragEvent, conn: ConnectionConfig) {
  handlers.onConnDragOver(e, conn)
}

function onConnDrop(e: DragEvent, conn: ConnectionConfig) {
  handlers.onConnDrop(e, conn)
}

function onItemClick(e: MouseEvent, conn: ConnectionConfig) {
  handlers.onItemClick(e, conn)
}

function onItemDblClick(conn: ConnectionConfig) {
  handlers.onItemDblClick(conn)
}

function onConnCtxMenu(e: MouseEvent, conn: ConnectionConfig) {
  handlers.onContextMenu(e, conn)
}

function onMoreClick(e: MouseEvent, conn: ConnectionConfig) {
  handlers.onConnMoreClick(e, conn)
}
</script>

<style scoped>
.group-header {
  display: flex;
  align-items: center;
  /* Same icon→text spacing as connection rows (0.375rem); the folder's
     -0.125rem margin pulls it back toward the chevron. */
  gap: 0.375rem;
  padding: 0.5rem 0.625rem 0.5rem 0;
  user-select: none;
  border-radius: var(--radius-sm);
  transition: background 0.12s ease;
  font-family: var(--font-ui);
  font-size: 0.75rem;
  color: var(--text-secondary);
}
.group-header:hover {
  background: var(--bg-hover);
}
.group-header.drag-over {
  background: var(--accent-subtle);
  box-shadow: inset 0 0 0 1px var(--accent);
}
/* Keyboard focus (#1717 #3/#4): same wash as the sidebar's virtual group
   headers; the drag-over ring stays distinct. */
.group-header.focused {
  background: var(--accent-subtle);
}
.group-header.focused .group-name {
  /* Same accent text as a selected connection row. */
  color: var(--accent);
}
/* Selected ring only in background-image mode (see SidebarPanels). */
.app-container.has-bg .group-header.focused {
  box-shadow: inset 0 0 0 1px var(--accent);
}
/* Insertion line for reordering (siblings) */
.group-header,
.connection-item {
  position: relative;
}
.group-header.drop-before::before,
.connection-item.drop-before::before,
.group-header.drop-after::after,
.connection-item.drop-after::after {
  content: '';
  position: absolute;
  left: 0.375rem;
  right: 0.375rem;
  height: 0.125rem;
  background: var(--accent);
  border-radius: var(--radius-sm);
  z-index: 2;
  pointer-events: none;
}
.group-header.drop-before::before,
.connection-item.drop-before::before {
  top: -1px;
}
.group-header.drop-after::after,
.connection-item.drop-after::after {
  bottom: -1px;
}
/* Chevron column fits the 0.875rem glyph exactly (no dead space), and the
   folder's -0.125rem margin keeps ~4px from the chevron. */
.group-arrow {
  display: inline-flex;
  align-items: center;
  width: 0.875rem;
  color: var(--text-disabled);
  flex-shrink: 0;
}
/* Folders stand apart from connections: the amber folder color comes inline
   from the connectionTypes registry ('group' entry) — this rule is only the
   favorites-star fallback. The negative left margin tucks the folder close
   to the collapse chevron (against the header's 0.375rem gap). */
.group-folder {
  display: inline-flex;
  align-items: center;
  color: var(--warning);
  flex-shrink: 0;
  margin-left: -0.125rem;
}
.group-header {
  color: var(--text-primary);
  /* Same size as the connection rows below. */
  font-size: 0.75rem;
}
.group-name {
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  /* Tight line box: the inherited ~1.5 line-height centers the span box but
     leaves descender space below the glyphs, so the text reads ~1-2px lower
     than the precisely-centered folder icon. */
  line-height: 1;
}

.group-count {
  margin-left: auto;
  font-size: 0.625rem;
  color: var(--text-disabled);
  background: var(--bg-subtle);
  padding: 0 0.3125rem;
  border-radius: var(--radius-sm);
  flex-shrink: 0;
}

/* Connection item styles (mirror Sidebar.vue) */
.connection-item {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.375rem 0.625rem;
  border-radius: var(--radius-sm);
  transition: all 0.12s ease;
  margin-bottom: 0.125rem;
  user-select: none;
}
.connection-item.indented {
  /* Glyph column aligns with the folder-icon column one level deeper
     (folder glyph at 22px per level → children at 38px). The 1.25rem chip
     centers the 0.875rem glyph, so padding is 38 - 3 = 35px. */
  padding-left: 2.1875rem;
}
.connection-item:hover {
  background: var(--bg-hover);
}
.connection-item.active {
  background: var(--accent-subtle);
}
.connection-item.active .name {
  color: var(--accent);
}

:global(.connection-list:not(:focus-within)) .connection-item.active:not(.current-session) {
  background: var(--bg-hover);
}

:global(.connection-list:not(:focus-within)) .connection-item.active:not(.current-session) .name {
  color: var(--text-primary);
}

.connection-item.current-session {
  box-shadow: inset 2px 0 0 var(--accent);
  background: var(--accent-subtle);
}

.connection-item.current-session .name {
  color: var(--accent);
}

/* Open session: highlight the icon's chip with the row's hover background. */
.connection-item.has-session .conn-icon {
  background: var(--bg-hover);
}

.conn-more-btn {
  display: none;
  align-items: center;
  justify-content: center;
  /* 20px square (icon-chip width) and a -0.25rem pull toward the favorite
     button: kills the row gap plus most of the buttons' dead space so the
     two glyphs sit ~9px apart instead of ~17px. */
  width: 1.25rem;
  height: 1.5rem;
  border: none;
  background: transparent;
  color: var(--text-muted);
  border-radius: var(--radius-sm);
  flex-shrink: 0;
  margin-left: -0.25rem;
  padding: 0;
}
.connection-item:hover .conn-more-btn {
  display: flex;
}
.conn-more-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

/* Favorite toggle: always reserves its slot and sits at the right edge so
   rows align; revealed on hover and while favorited */
.conn-fav-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 1.25rem;
  height: 1.5rem;
  border: none;
  background: transparent;
  color: var(--text-muted);
  border-radius: var(--radius-sm);
  flex-shrink: 0;
  margin-left: auto;
  padding: 0;
  opacity: 0;
  pointer-events: none;
}
.connection-item:hover .conn-fav-btn,
.conn-fav-btn.on {
  opacity: 1;
  pointer-events: auto;
}
.conn-fav-btn.on {
  color: var(--warning);
}
.conn-fav-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

.conn-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  /* Constant-size chip so rows with and without sessions align; invisible
     (transparent) until a session lights it up. */
  width: 1.25rem;
  height: 1.25rem;
  border-radius: var(--radius-sm);
  flex-shrink: 0;
  transition: background 0.12s ease;
  /* Category color from the connectionTypes registry via --conn-color;
     --text-muted when the type is unknown. */
  color: var(--conn-color, var(--text-muted));
}

.conn-details {
  display: flex;
  flex-direction: column;
  flex: 1;
  gap: 0.125rem;
  min-width: 0;
  /* The icon chip centers its glyph with 3px side padding; pull the text
     back so glyph→text spacing is the plain 6px gap, same as folders. */
  margin-left: -0.1875rem;
}

.name {
  font-family: var(--font-ui);
  font-size: 0.75rem;
  font-weight: 500;
  color: var(--text-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  line-height: 1.4;
}

.host {
  font-family: var(--font-ui);
  font-size: 0.6875rem;
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  line-height: 1.4;
}

.conn-meta {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  min-width: 0;
}
</style>
