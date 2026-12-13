<template>
  <!-- Left-dock panel bodies: the connection tree, every dockable view's
       body (DockHost tree) and the sidebar dialogs. Rendered into the
       Sidebar shell's slot (App instantiates Sidebar dock="sidebar"); the
       display:contents wrapper keeps the shell's flex layout untouched. -->
  <div ref="panelsEl" class="sidebar-panels">
    <!-- Each view body teleports into the bottom panel's #bottom-panel-body
         when the view is docked there (uiLayout panelLocations); DockHost
         renders it in place otherwise, i.e. the normal sidebar layout. The
         bottom panel is always mounted, so the target exists whenever a
         docked view renders. -->
    <DockHost :location="uiLayout.effectiveLocation('connections')">
    <template v-if="uiLayout.isViewActive('connections')">
      <div class="search-box">
        <el-input
          ref="searchInputRef"
          v-model="searchQuery"
          :placeholder="t('sidebar.searchPlaceholder')"
          clearable
          @keydown="onListKeydown"
        >
          <template #suffix>
            <span class="filter-trigger" :class="{ active: selectedTypeFilter !== 'all' }" @click.stop="filterMenuRef?.toggle($event.currentTarget)">
              <el-icon size="0.875rem"><Filter /></el-icon>
            </span>
            <TypeFilterMenu ref="filterMenuRef" align="end" v-model="selectedTypeFilter" />
          </template>
        </el-input>
        <button class="sb-icon-btn" :title="allGroupsExpanded ? t('sidebar.collapseAll') : t('sidebar.expandAll')" @click.stop="setAllGroupsExpanded(!allGroupsExpanded)">
          <ChevronsDownUp v-if="allGroupsExpanded" :size="'0.9375rem'" />
          <ChevronsUpDown v-else :size="'0.9375rem'" />
        </button>
        <button class="sb-icon-btn" :title="t('header.newConnection')" @click.stop="newConnMenuRef?.toggle($event.currentTarget)">
          <Plus :size="'0.9375rem'" />
        </button>
        <!-- New-connection menu — Menu.vue, teleported + anchored right-edge (align=end). -->
        <Menu ref="newConnMenuRef" align="end" v-model:visible="showNewConnMenu">
          <MenuItem @click="onNewConnSelect('new-connection')">{{ t('header.newConnection') }}</MenuItem>
          <MenuItem @click="onNewConnSelect('new-workspace')">{{ t('workspace.newWorkspace') }}</MenuItem>
          <MenuItem @click="onNewConnSelect('new-group')">{{ t('conn.newGroupTitle') }}</MenuItem>
          <MenuDivider />
          <MenuItem @click="onNewConnSelect('netscan')">{{ t('netscan.title') }}</MenuItem>
          <MenuDivider />
          <MenuItem @click="onNewConnSelect('import')">{{ t('importExport.import') }}</MenuItem>
          <MenuItem @click="onNewConnSelect('export')">{{ t('importExport.export') }}</MenuItem>
        </Menu>
      </div>

    <div
      class="connection-list"
      :class="{ compact: settingsStore.settings.connectionsDisplayMode === 'compact' }"
      tabindex="0"
      @keydown="onListKeydown"
      @contextmenu.prevent="onEmptyAreaContextMenu"
      @mouseover="onListMouseOver"
      @mouseleave="hideConnTip"
      @scroll.capture="hideConnTip"
      @dragstart.capture="hideConnTip"
      @click.capture="hideConnTip"
    >
      <!-- Virtual favorites group — persisted in favorites.json, rendered above all groups -->
      <template v-if="favoriteConns.length > 0">
        <div class="group-header" :class="{ focused: focusedId === 'group:__favorites__' }" @click="onFavoritesHeaderClick" @contextmenu.prevent>
          <span class="group-arrow">
            <el-icon size="0.875rem" v-if="favoritesExpanded"><ChevronDown /></el-icon>
            <el-icon size="0.875rem" v-else><ChevronRight /></el-icon>
          </span>
          <span class="group-folder fav"><Star :size="'0.875rem'" /></span>
          <span class="group-name">{{ t('sidebar.favorites') }}</span>
          <span class="group-count">{{ favoriteConns.length }}</span>
        </div>
        <template v-if="favoritesExpanded">
          <div
            v-for="conn in favoriteConns"
            :key="conn.id"
            class="connection-item indented"
            :data-conn-id="conn.id"
            :class="{
              active: selectedIds.has(conn.id),
              'has-session': openPanelConnIds.has(conn.id),
              'drop-before': dropIndicator?.id === conn.id && dropIndicator?.position === 'before',
              'drop-after': dropIndicator?.id === conn.id && dropIndicator?.position === 'after',
            }"
            draggable="true"
            @dragstart="onDragStart($event, conn)"
            @dragend="onDragEnd"
            @dragover.prevent="onFavDragOver($event, conn)"
            @drop.prevent="onFavDrop($event, conn)"
            @click="onItemClick($event, conn)"
            @dblclick="onItemDblClick(conn)"
            @contextmenu.prevent="onContextMenu($event, conn)"
          >
            <span class="conn-icon" :style="{ '--conn-color': openPanelConnIds.has(conn.id) ? 'var(--accent)' : connectionTypeColor(conn) }"><el-icon size="0.875rem"><component :is="connIcon(conn)" /></el-icon></span>
            <div class="conn-details">
              <RenameInput v-if="renamingConnId === conn.id" class="name" :initial="conn.name" @commit="applyConnRename(conn, $event)" @cancel="renamingConnId = null" />
              <span v-else class="name">{{ conn.name }}</span>
              <span class="conn-meta">
                <span class="host">{{ getSubtitle(conn) }}</span>
              </span>
            </div>
            <!-- Inside the favorites group the star is hover-only (everything
                 here is favorited; a lit star would be redundant noise) -->
            <button v-if="showHostRowButtons" class="conn-fav-btn lit" :title="t('sidebar.removeFromFavorites')" @click.stop="favoriteStore.toggle(conn.id)"><Star :size="'0.75rem'" /></button>
            <button v-if="showHostRowButtons" class="conn-more-btn" @click.stop="onConnMoreClick($event, conn)" :title="t('common.more')"><MoreHorizontal :size="'0.875rem'" /></button>
          </div>
        </template>
      </template>

      <!-- Nested group tree -->
      <GroupTreeItem
        v-for="root in filteredGrouped.roots"
        :key="root.group.id"
        :node="root"
        :depth="0"
      />

      <!-- Virtual (No Group) group - only when real groups exist -->
      <template v-if="connectionStore.groups.length > 0 && filteredGrouped.ungrouped.length > 0">
        <div
          class="group-header"
          :class="{ 'drag-over': dragOverGroupId === '__ungrouped__', focused: focusedId === 'group:__ungrouped__' }"
          @click="onGroupHeaderClick({ id: '__ungrouped__' })"
          @contextmenu.prevent="onVirtualGroupContextMenu($event)"
          @dragover.prevent="onGroupDragOver('__ungrouped__', $event)"
          @dragleave="onGroupDragLeave('__ungrouped__')"
          @drop.prevent="onGroupDrop('__ungrouped__', $event)"
        >
          <span class="group-arrow">
            <el-icon size="0.875rem" v-if="expandedGroups.has('__ungrouped__')"><ChevronDown /></el-icon>
            <el-icon size="0.875rem" v-else><ChevronRight /></el-icon>
          </span>
          <span class="group-folder" :style="{ color: connectionTypeColorOfKind('group') }">
            <component :is="connectionGroupIcon(expandedGroups.has('__ungrouped__'))" :size="'0.875rem'" />
          </span>
          <span class="group-name">{{ t('conn.noGroup') }}</span>
          <span v-if="filteredGrouped.ungrouped.length > 0" class="group-count">{{ filteredGrouped.ungrouped.length }}</span>
        </div>
        <template v-if="expandedGroups.has('__ungrouped__')">
          <div
            v-for="conn in filteredGrouped.ungrouped"
            :key="conn.id"
            class="connection-item indented"
            :data-conn-id="conn.id"
            :class="{
              active: selectedIds.has(conn.id),
              'has-session': openPanelConnIds.has(conn.id),
              'drop-before': dropIndicator?.id === conn.id && dropIndicator?.position === 'before',
              'drop-after': dropIndicator?.id === conn.id && dropIndicator?.position === 'after',
            }"
            draggable="true"
            @dragstart="onDragStart($event, conn)"
            @dragend="onDragEnd"
            @dragover.prevent="onConnDragOver($event, conn)"
            @drop.prevent="onConnDrop($event, conn)"
            @click="onItemClick($event, conn)"
            @dblclick="onItemDblClick(conn)"
            @contextmenu.prevent="onContextMenu($event, conn)"
          >
            <span class="conn-icon" :style="{ '--conn-color': openPanelConnIds.has(conn.id) ? 'var(--accent)' : connectionTypeColor(conn) }"><el-icon size="0.875rem"><component :is="connIcon(conn)" /></el-icon></span>
            <div class="conn-details">
              <RenameInput v-if="renamingConnId === conn.id" class="name" :initial="conn.name" @commit="applyConnRename(conn, $event)" @cancel="renamingConnId = null" />
              <span v-else class="name">{{ conn.name }}</span>
              <span class="conn-meta">
                <span class="host">{{ getSubtitle(conn) }}</span>
              </span>
            </div>
            <button v-if="showHostRowButtons" class="conn-fav-btn" :class="{ on: favoriteStore.isFavorite(conn.id) }" :title="favoriteStore.isFavorite(conn.id) ? t('sidebar.removeFromFavorites') : t('sidebar.addToFavorites')" @click.stop="favoriteStore.toggle(conn.id)"><Star :size="'0.75rem'" /></button>
            <button v-if="showHostRowButtons" class="conn-more-btn" @click.stop="onConnMoreClick($event, conn)" :title="t('common.more')"><MoreHorizontal :size="'0.875rem'" /></button>
          </div>
        </template>
      </template>

      <!-- Flat ungrouped connections (only when no real groups exist) -->
      <template v-if="connectionStore.groups.length === 0">
        <div
          v-for="conn in filteredGrouped.ungrouped"
          :key="conn.id"
          class="connection-item"
          :data-conn-id="conn.id"
          :class="{
            active: selectedIds.has(conn.id),
            'has-session': openPanelConnIds.has(conn.id),
            'drop-before': dropIndicator?.id === conn.id && dropIndicator?.position === 'before',
            'drop-after': dropIndicator?.id === conn.id && dropIndicator?.position === 'after',
          }"
          draggable="true"
          @dragstart="onDragStart($event, conn)"
          @dragend="onDragEnd"
          @dragover.prevent="onConnDragOver($event, conn)"
          @drop.prevent="onConnDrop($event, conn)"
          @click="onItemClick($event, conn)"
          @dblclick="onItemDblClick(conn)"
          @contextmenu.prevent="onContextMenu($event, conn)"
        >
          <span class="conn-icon" :style="{ '--conn-color': openPanelConnIds.has(conn.id) ? 'var(--accent)' : connectionTypeColor(conn) }"><el-icon size="0.875rem"><component :is="connIcon(conn)" /></el-icon></span>
          <div class="conn-details">
            <RenameInput v-if="renamingConnId === conn.id" class="name" :initial="conn.name" @commit="applyConnRename(conn, $event)" @cancel="renamingConnId = null" />
            <span v-else class="name">{{ conn.name }}</span>
            <span class="conn-meta">
              <span class="host">{{ getSubtitle(conn) }}</span>
            </span>
          </div>
          <button v-if="showHostRowButtons" class="conn-fav-btn" :class="{ on: favoriteStore.isFavorite(conn.id) }" :title="favoriteStore.isFavorite(conn.id) ? t('sidebar.removeFromFavorites') : t('sidebar.addToFavorites')" @click.stop="favoriteStore.toggle(conn.id)"><Star :size="12" /></button>
          <button v-if="showHostRowButtons" class="conn-more-btn" @click.stop="onConnMoreClick($event, conn)" :title="t('common.more')"><MoreHorizontal :size="'0.875rem'" /></button>
        </div>
      </template>

      <!-- Virtual "New Connection..." when searching -->
      <div
        v-if="searchQuery.trim()"
        class="connection-item virtual-new-conn"
        :class="{ active: focusedId === '__new_connection__' }"
        @click="focusedId = '__new_connection__'; selectedIds = new Set(); lastClickId = '__new_connection__'"
        @dblclick="openNewFormFromSearch"
      >
        <div class="conn-details">
          <span class="name virtual-name">{{ t('sidebar.newConnectionFromSearch') }}</span>
          <span class="host">{{ t('conn.host') }}: {{ searchQuery.trim() }}</span>
        </div>
      </div>

      <div v-if="totalFiltered === 0 && connectionStore.connections.length > 0 && !searchQuery.trim()" class="empty-state">
        {{ t('sidebar.noSearchResults') }}
      </div>
      <div v-if="connectionStore.connections.length === 0" class="empty-state">
        {{ t('sidebar.noConnections') }}
      </div>
    </div>
    </template>
    </DockHost>

    <DockHost :location="uiLayout.effectiveLocation('quickCommands')">
      <QuickCommandsPanel v-if="uiLayout.isViewActive('quickCommands')" ref="quickCommandsRef" />
    </DockHost>

    <DockHost :location="uiLayout.effectiveLocation('tunnels')">
      <TunnelsPanel v-if="!webServerMode && uiLayout.isViewActive('tunnels')" />
    </DockHost>

    <DockHost :location="uiLayout.effectiveLocation('history')">
      <HistoryPanel v-if="uiLayout.isViewActive('history')" />
    </DockHost>

    <DockHost :location="uiLayout.effectiveLocation('files')">
      <FileSidebar v-if="uiLayout.isViewActive('files')" />
    </DockHost>

    <DockHost :location="uiLayout.effectiveLocation('tmux')">
      <TmuxSessionSidebar v-if="uiLayout.isViewActive('tmux')" />
    </DockHost>

    <DockHost :location="uiLayout.effectiveLocation('monitor')">
      <MonitorOverviewSidebar v-if="uiLayout.isViewActive('monitor')" />
    </DockHost>

    <DockHost :location="uiLayout.effectiveLocation('commandSend')">
      <CommandSendPanel v-if="uiLayout.isViewActive('commandSend')" />
    </DockHost>

    <DockHost :location="uiLayout.effectiveLocation('notes')">
      <NotesPanel v-if="uiLayout.isViewActive('notes')" />
    </DockHost>

    <DockHost :location="uiLayout.effectiveLocation('personalization')">
    <template v-if="uiLayout.isViewActive('personalization')">
      <div class="personalization-panel">
        <div class="persist-section-title">{{ t('settings.app') }}</div>
        <div class="persist-section">
          <div class="persist-label">{{ t('settings.theme') }}</div>
          <el-select v-model="settingsStore.settings.theme" @change="settingsStore.save()">
            <el-option :label="t('settings.themeDark')" value="dark" />
            <el-option :label="t('settings.themeDeepBlue')" value="deep-blue" />
            <el-option :label="t('settings.themeLight')" value="light" />
            <el-option :label="t('settings.themeSystem')" value="system" />
          </el-select>
        </div>
        <div class="persist-section">
          <div class="persist-label">{{ t('settings.language') }}</div>
          <el-select :model-value="settingsStore.settings.language" @change="settingsStore.updateLanguage">
            <el-option
              v-for="lang in LANGUAGE_OPTIONS"
              :key="lang.value"
              :label="lang.native"
              :value="lang.value"
            />
            <el-option :label="t('settings.langSystem')" value="system" />
          </el-select>
        </div>
        <div class="persist-section-title">{{ t('settings.terminal') }}</div>
        <div class="persist-section">
          <div class="persist-label">{{ t('settings.colorScheme') }}</div>
          <div class="theme-select-row">
            <el-select filterable v-model="settingsStore.settings.terminal.theme" @change="settingsStore.save()" popper-class="theme-select-popper">
              <el-option :label="t('settings.followAppTheme')" :value="FOLLOW_APP_THEME" />
              <el-option-group v-for="group in terminalThemeGroups" :key="group.label" :label="group.label">
                <el-option v-for="th in group.options" :key="th.value" :label="th.label" :value="th.value" />
              </el-option-group>
            </el-select>
            <button class="btn btn-ghost btn-icon btn-sm" :title="t('theme.newTitle')" @click="openThemeEditor()">
              <Plus :size="'0.875rem'" />
            </button>
            <button
              v-if="isCustomTheme(settingsStore.settings.terminal.theme)"
              class="btn btn-ghost btn-icon btn-sm"
              :title="t('theme.editTitle')"
              @click="openThemeEditor(settingsStore.settings.terminal.theme)"
            >
              <Pencil :size="'0.875rem'" />
            </button>
          </div>
        </div>
        <div class="persist-section">
          <div class="persist-label">{{ t('settings.fontPrimary') }}</div>
          <el-select filterable v-model="settingsStore.settings.terminal.fontFamily" @change="settingsStore.save()">
            <template #header>
              <div style="padding:0.25rem 0.75rem">
                <el-checkbox v-model="fontMonoOnly" @click.stop>{{ t('settings.fontMonoOnly') }}</el-checkbox>
              </div>
            </template>
            <el-option
              v-for="f in personalizationFontOptions"
              :key="f.value"
              :label="f.label"
              :value="f.value"
              :style="{ fontFamily: formatFontFamily(f.value) }"
            />
          </el-select>
        </div>
        <div class="persist-section">
          <div class="persist-label">{{ t('settings.fontFallback') }}</div>
          <el-select filterable v-model="settingsStore.settings.terminal.fallbackFont" @change="settingsStore.save()">
            <template #header>
              <div style="padding:0.25rem 0.75rem">
                <el-checkbox v-model="fallbackFontMonoOnly" @click.stop>{{ t('settings.fontMonoOnly') }}</el-checkbox>
              </div>
            </template>
            <el-option value="" :label="t('settings.fontNone')" />
            <el-option
              v-for="f in personalizationFallbackFontOptions"
              :key="f.value"
              :label="f.label"
              :value="f.value"
              :style="{ fontFamily: formatFontFamily(f.value) }"
            />
          </el-select>
        </div>
        <div class="persist-section">
          <div class="persist-label">{{ t('settings.fontWeight') }}</div>
          <el-select v-model="settingsStore.settings.terminal.fontWeight" @change="settingsStore.save()">
            <el-option
              v-for="w in FONT_WEIGHT_OPTIONS"
              :key="w.value"
              :label="t(w.labelKey)"
              :value="w.value"
            />
          </el-select>
        </div>
        <div class="persist-section">
          <div class="persist-label">{{ t('settings.fontSize') }}</div>
          <el-input-number
            v-model="settingsStore.settings.terminal.fontSize"
            :min="8"
            :max="32"
            controls-position="right"
            @change="settingsStore.save()"
          />
        </div>
      </div>
    </template>
    </DockHost>

    <!-- AI assistant: a regular dockable view since #1646. Stays MOUNTED
         (v-show, not v-if) while it lives in one dock — unmounting would
         lose the composer draft and transcript scroll position across tab
         switches, and its internal auto-open paths assume the component
         exists. Embedded mode drops the floating sidebar's own width and
         collapse chrome; the dock's tab strip provides title + close. -->
    <DockHost :location="uiLayout.effectiveLocation('ai')">
      <AISidebar ref="aiRef" v-show="uiLayout.isViewActive('ai')" embedded @open-settings="emit('openSettings')" />
    </DockHost>

    <ConnectionForm v-model="showForm" :edit-config="editConfig" :default-group-id="newConnGroupId" @save="onSave" @connect="onConnectFromForm" @connect-only="(c: ConnectionConfig) => { showForm = false; editConfig = undefined; emit('connectOnly', c) }" @cancel="editConfig = undefined" />
    <ExportDialog v-model:visible="showExportDialog" />
    <ImportDialog v-model:visible="showImportDialog" />
    <CustomThemeEditor v-model="themeEditorVisible" :source-theme-id="themeEditorSourceId" />

    <!-- Connection context menu -->
    <ConnectionContextMenu
      ref="menuRef"
      :config="selectedConn"
      :targets="ctxTargets"
      v-model:visible="menuVisible"
      @connect="onCtxConnect"
      @connect-web="onCtxConnectWeb"
      @connect-to-workspace="onCtxConnectToWorkspace"
      @create-workspace="onCtxCreateWorkspace"
      @edit="doEdit"
      @rename="onCtxRename"
      @change-group="(targets: ConnectionConfig[]) => openChangeGroupFor(targets.map(c => c.id))"
      @new-group="() => doNewGroup(selectedGroupParentId())"
      @delete="onCtxDelete"
    />

    <!-- Group context menu -->
    <GroupContextMenu
      ref="groupMenuRef"
      :group="selectedGroup"
      v-model:visible="groupMenuVisible"
      @new-group="() => { if (selectedGroup) doNewGroup(selectedGroup.id) }"
      @new-connection="doNewConnInGroup"
      @sort-group="doSortGroup"
      @sort-all="doSortAll"
      @rename="doRenameGroup"
      @change-parent="doChangeParentGroup"
      @delete-group="doDeleteGroup"
    />

    <!-- Empty area context menu: the empty area is the root level, so
         "sort this directory" sorts the top-level groups (and ungrouped
         connections) only. -->
    <Menu ref="emptyAreaMenuRef" v-model:visible="emptyAreaMenuVisible">
      <MenuItem @click="doNewGroup()">{{ t('conn.newGroupTitle') }}</MenuItem>
      <MenuDivider />
      <MenuSubmenu :label="t('sidebar.sort')">
        <MenuItem @click="connectionStore.sortRootByName(); closeEmptyAreaMenu()">{{ t('sidebar.sortGroup') }}</MenuItem>
        <MenuItem @click="connectionStore.sortByName(); closeEmptyAreaMenu()">{{ t('sidebar.sortAll') }}</MenuItem>
      </MenuSubmenu>
    </Menu>

    <DeleteGroupDialog v-model:visible="showDeleteGroupDialog" :group="selectedGroup" @confirm="confirmDeleteGroup" />

    <!-- Move to dialog -->
    <el-dialog append-to-body v-model="showChangeGroupDialog" :title="t('conn.group')" width="25rem">
      <el-tree-select
        v-model="changeGroupTargetId" filterable
        :data="groupTreeData"
        :render-after-expand="false"
        check-strictly
        clearable
        :placeholder="t('conn.noGroup')"
        style="width:100%"
      />
      <template #footer>
        <el-button @click="showChangeGroupDialog = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" @click="confirmChangeGroup">{{ t('common.save') }}</el-button>
      </template>
    </el-dialog>

    <NewGroupDialog v-model:visible="showNewGroupDialog" :parent-id="newGroupParentId" @confirm="confirmNewGroup" />

    <NewGroupDialog v-model:visible="showChangeNewGroupDialog" :parent-id="changeNewGroupParentId" @confirm="confirmChangeNewGroup" />

    <!-- Hover details tooltip for connection rows (issue #1732). One
         teleported singleton fed by mouseover delegation on the list —
         hundreds of rows share it instead of each mounting a tooltip.
         pointer-events:none keeps it from stealing the hover it reports. -->
    <Teleport to="body">
      <div v-if="tipVisible && tipConn" class="conn-hover-tip" :style="tipStyle">
        <div class="tip-name">{{ tipConn.name }}</div>
        <div v-if="tipType" class="tip-line"><span class="tip-label">{{ t('conn.type') }}</span><span class="tip-value">{{ tipType }}</span></div>
        <div v-if="tipHost" class="tip-line"><span class="tip-label">{{ t('conn.host') }}</span><span class="tip-value">{{ tipHost }}</span></div>
        <div v-if="tipPort" class="tip-line"><span class="tip-label">{{ t('conn.port') }}</span><span class="tip-value">{{ tipPort }}</span></div>
        <div v-if="tipUser" class="tip-line"><span class="tip-label">{{ t('conn.user') }}</span><span class="tip-value">{{ tipUser }}</span></div>
        <div v-if="tipConn.remark" class="tip-line"><span class="tip-label">{{ t('conn.remark') }}</span><span class="tip-value">{{ tipConn.remark }}</span></div>
      </div>
    </Teleport>

  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted, computed, watch, nextTick, provide } from 'vue'
import { storeToRefs } from 'pinia'
import { ChevronRight, ChevronDown, ChevronsDownUp, ChevronsUpDown, Filter, Plus, SquareTerminal, Pencil, MoreHorizontal, Star } from '@lucide/vue'
import { getShellLabel as getShellLabelBase } from '../utils/shellLabel'
import { useConnectionStore } from '../stores/connectionStore'
import { useFavoriteStore } from '../stores/favoriteStore'
import type { GroupTreeNode } from '../stores/connectionStore'
import { usePanelStore } from '../stores/panelStore'
import { useTabStore } from '../stores/tabStore'
import { useSettingsStore } from '../stores/settingsStore'
import { useI18n } from '../i18n'
import ConnectionForm from './ConnectionForm.vue'
import ExportDialog from './ExportDialog.vue'
import ImportDialog from './ImportDialog.vue'
import QuickCommandsPanel from './QuickCommandsPanel.vue'
import TunnelsPanel from './TunnelsPanel.vue'
import HistoryPanel from './HistoryPanel.vue'
import CommandSendPanel from './CommandSendPanel.vue'
import NotesPanel from './NotesPanel.vue'
import AISidebar from './AISidebar.vue'
import FileSidebar from './FileSidebar.vue'
import TmuxSessionSidebar from './TmuxSessionSidebar.vue'
import MonitorOverviewSidebar from './MonitorOverviewSidebar.vue'
import { useCompanionStore } from '../stores/companionStore'
import CustomThemeEditor from './CustomThemeEditor.vue'
import GroupTreeItem from './GroupTreeItem.vue'
import Menu from './Menu.vue'
import MenuItem from './MenuItem.vue'
import MenuDivider from './MenuDivider.vue'
import MenuSubmenu from './MenuSubmenu.vue'
import DockHost from './DockHost.vue'
import type { ConnectionConfig, ConnectionGroup } from '../types/session'
import { parseQuickConnect, formatConnSubtitle, matchTypeFilter } from '../utils/quickConnect'
import { matchesSearchText } from '../utils/pinyinSearch'
import ConnectionContextMenu from './ConnectionContextMenu.vue'
import { connectionTypeIcon, connectionTypeColor, connectionTypeColorOfKind, connectionGroupIcon, connectionDisplayIcon, CONNECTION_TYPES } from '../utils/connectionTypes'
import { useIdentityStore } from '../stores/identityStore'
import RenameInput from './RenameInput.vue'
import { isWorkspaceHostType } from '../composables/createWorkspace'
import { createEmptyWorkspaceRecord } from '../composables/savedWorkspace'
import { openWorkspaceNameDialog } from '../composables/workspaceNameDialog'
import GroupContextMenu from './GroupContextMenu.vue'
import TypeFilterMenu from './TypeFilterMenu.vue'
import NewGroupDialog from './NewGroupDialog.vue'
import DeleteGroupDialog from './DeleteGroupDialog.vue'
import { FONT_OPTIONS, FONT_WEIGHT_OPTIONS, LANGUAGE_OPTIONS, FOLLOW_APP_THEME } from '../types/settings'
import { formatFontFamily, normalizeFontFamilyValue } from '../utils/formatFontFamily'
import { useTerminalThemeOptions } from '../composables/useTerminalThemeOptions'
import { GetAllFonts } from '../../bindings/github.com/ys-ll/uniterm/app'
import { useLocalStateStore } from '../stores/localStateStore'
import { useUiLayoutStore } from '../stores/uiLayoutStore'
import type { SidebarView } from '../stores/uiLayoutStore'
import { isWebServerMode } from '../services/webSftpBridge'

const emit = defineEmits(['connect', 'connectToWorkspace', 'createWorkspace', 'connectOnly', 'openNetscan', 'openSettings'])
const connectionStore = useConnectionStore()
const favoriteStore = useFavoriteStore()
const settingsStore = useSettingsStore()
// SSH tunnels bind their forward ports on the worker host, which a browser
// user cannot reach — the whole tunnels UI is desktop-only.
const webServerMode = ref(false)
isWebServerMode().then((v) => { webServerMode.value = v })
// "Right-click menu" host-list mode hides the hover star/⋯ buttons entirely —
// the same connection menu stays reachable via right-click (issue #934).
const showHostRowButtons = computed(() => settingsStore.settings.hostListMenuStyle !== 'rightclick')
const panelStore = usePanelStore()
const tabStore = useTabStore()
const companionStore = useCompanionStore()
const { t } = useI18n()
const isMacPlatform = /Mac|iPhone|iPad/.test(navigator.userAgent)
// Connection ids that currently have an open panel/session (panel.config.id),
// plus saved-workspace records whose live workspace tab is open. Reactive
// over the panel/tab stores, so it updates as panels and tabs open/close.
const openPanelConnIds = computed<Set<string>>(() => {
  const s = new Set<string>()
  for (const p of panelStore.panels.values()) {
    if (p.config?.id) s.add(p.config.id)
  }
  for (const tb of tabStore.tabs) {
    if (tb.type === 'workspace' && tb.savedWorkspaceId) s.add(tb.savedWorkspaceId)
  }
  return s
})
const showForm = ref(false)
const showExportDialog = ref(false)
const showImportDialog = ref(false)
const editConfig = ref<ConnectionConfig | undefined>(undefined)
// Each dock has its own active view in the uiLayout store (left sidebar and
// bottom panel show content simultaneously). `activeView` here is the
// SIDEBAR's active view; bottom-docked views render in the bottom panel under
// uiLayout.bottomActiveView.
const uiLayout = useUiLayoutStore()
const { sidebarActiveView: activeView } = storeToRefs(uiLayout)
const quickCommandsRef = ref<InstanceType<typeof QuickCommandsPanel> | null>(null)
const aiRef = ref<InstanceType<typeof AISidebar> | null>(null)

// Point a view's activation at the dock it currently lives in.
function setActiveViewForDock(view: SidebarView) {
  const loc = uiLayout.effectiveLocation(view)
  if (loc === 'bottom') uiLayout.bottomActiveView = view
  else if (loc === 'right') uiLayout.rightActiveView = view
  else activeView.value = view
}

function openQuickCommands() {
  setActiveViewForDock('quickCommands')
  nextTick(() => quickCommandsRef.value?.focusSearch())
}

// ── SSH companion: files / monitor folded into this sidebar ──
// Generic tab-switch entry mirroring a manual tab click: files/monitor also
// (re)establish their companion session, the rest just switch the view. Used
// by the App.vue sidebar shortcuts and the bottom panel's tab strip.
function openTab(view: SidebarView) {
  // files/monitor visibility is derived from the view being active in its
  // dock (companionStore computeds over uiLayout.isViewActive), so activating
  // the view is all that's needed here; the ensure* calls (re)establish the
  // companion SFTP/monitor session.
  setActiveViewForDock(view)
  if (view === 'files') {
    const pid = companionStore.getActiveFilesPanelId()
    if (pid) companionStore.ensureSftp(pid).catch(() => {})
  }
  if (view === 'monitor') {
    const pid = companionStore.getActiveSshPanelId()
    if (pid) companionStore.ensureMonitor(pid).catch(() => {})
  }
  if (view === 'connections') nextTick(() => focusSearch())
}
// ── Personalization panel ──
// Single source: GetAllFonts returns every installed family with its mono
// flag (the bundled JetBrains Mono Variable is pinned first). Each select's
// embedded "monospace only" checkbox filters this client-side.
const allFonts = ref<{ Name: string; IsMono: boolean }[]>([])
const fontMonoOnly = ref(true)
const fallbackFontMonoOnly = ref(true)

const toFontOption = (name: string) => ({ label: name, value: name })
const personalizationFontOptions = computed(() =>
  allFonts.value.length > 0
    ? allFonts.value.filter(f => !fontMonoOnly.value || f.IsMono).map(f => toFontOption(f.Name))
    : FONT_OPTIONS
)
const personalizationFallbackFontOptions = computed(() =>
  allFonts.value.length > 0
    ? allFonts.value.filter(f => !fallbackFontMonoOnly.value || f.IsMono).map(f => toFontOption(f.Name))
    : FONT_OPTIONS
)

const { terminalThemeGroups, isCustomTheme } = useTerminalThemeOptions()

const themeEditorVisible = ref(false)
const themeEditorSourceId = ref<string | undefined>(undefined)
function openThemeEditor(sourceThemeId?: string) {
  themeEditorSourceId.value = sourceThemeId
  themeEditorVisible.value = true
}


const searchQuery = ref('')
const searchInputRef = ref<any>(null)
const selectedTypeFilter = ref('all')
const filterMenuRef = ref<InstanceType<typeof TypeFilterMenu> | null>(null)
const focusedId = ref<string | null>(null)

function focusSearch() {
  // The search input only exists in the connections view; switch back first
  // so the shortcut works no matter which view the sidebar was left in.
  activeView.value = 'connections'
  nextTick(() => {
    const el = searchInputRef.value?.$el?.querySelector('input')
    if (el instanceof HTMLInputElement) {
      el.focus()
      el.select()
    }
  })
}

// ── Expand/collapse state ──
const expandedGroups = ref<Set<string>>(new Set())
const collapsedGroupIds = ref<Set<string>>(new Set())

// Build expandedGroups from all known group IDs minus those explicitly collapsed
function syncExpandedFromCollapsed(groupIds: string[]) {
  expandedGroups.value = new Set(groupIds.filter(id => !collapsedGroupIds.value.has(id)))
}

// Persist collapsedGroupIds to LocalState
async function persistCollapsedState() {
  try {
    useLocalStateStore().update({ collapsedGroupIds: [...collapsedGroupIds.value] })
  } catch {
    // ignore errors — collapse state is not critical
  }
}

async function toggleGroup(groupId: string) {
  if (expandedGroups.value.has(groupId)) {
    expandedGroups.value.delete(groupId)
    collapsedGroupIds.value.add(groupId)
  } else {
    expandedGroups.value.add(groupId)
    collapsedGroupIds.value.delete(groupId)
  }
  await persistCollapsedState()
}

// Expand all / collapse all: every real group plus the virtual (No Group) one.
async function setAllGroupsExpanded(open: boolean) {
  const ids = [...connectionStore.groups.map(g => g.id), '__ungrouped__']
  expandedGroups.value = open ? new Set(ids) : new Set()
  collapsedGroupIds.value = open ? new Set() : new Set(ids)
  favoritesExpanded.value = open
  await persistCollapsedState()
}

// True when every collapsible section is open — drives the merged
// expand/collapse toolbar toggle (icon + title switch on this).
const allGroupsExpanded = computed(() => {
  const ids = [...connectionStore.groups.map(g => g.id), '__ungrouped__']
  if (!ids.every(id => expandedGroups.value.has(id))) return false
  return favoriteConns.value.length === 0 || favoritesExpanded.value
})

// ── A–Z sort: one-shot action from the empty-area context menu; it reorders
// the persisted arrays (via connectionStore.sortByName) and from then on the
// new order behaves like any manual drag order ──

// ── Multi-select ──
const selectedIds = ref<Set<string>>(new Set())

// ── Search filter ──
function filterTreeNode(node: GroupTreeNode, q: string, matchConn: (c: ConnectionConfig) => boolean): GroupTreeNode | null {
  const groupNameMatch = matchesSearchText(node.group.name, q)
  const filteredConns = groupNameMatch
    ? node.connections.filter(matchConn)
    : node.connections.filter(matchConn)
  const filteredChildren: GroupTreeNode[] = []
  for (const child of node.children) {
    const filtered = filterTreeNode(child, q, matchConn)
    if (filtered) filteredChildren.push(filtered)
  }
  const hasMatchingName = groupNameMatch
  const hasConnections = filteredConns.length > 0
  const hasChildren = filteredChildren.length > 0
  if (hasMatchingName || hasConnections || hasChildren) {
    return { group: node.group, connections: hasMatchingName ? node.connections.filter(matchConn) : filteredConns, children: filteredChildren }
  }
  return null
}

const filteredGrouped = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  const data = connectionStore.groupedConnections

  const matchConn = matchesConnFilters

  const filteredRoots: GroupTreeNode[] = []
  for (const root of data.roots) {
    const filtered = filterTreeNode(root, q, matchConn)
    if (filtered) filteredRoots.push(filtered)
  }

  const filteredUngrouped = data.ungrouped.filter(matchConn)

  return { roots: filteredRoots, ungrouped: filteredUngrouped }
})

// Shared search-text + type-filter predicate used by the group tree and the
// favorites list so both sections filter identically.
function matchesConnFilters(c: ConnectionConfig): boolean {
  const q = searchQuery.value.trim().toLowerCase()
  const textMatch = !q || matchesSearchText(c.name, q) || c.host.toLowerCase().includes(q)
  return textMatch && matchTypeFilter(c, selectedTypeFilter.value)
}

// ── Favorites (virtual group above all groups) ──
// Favorites keep their own expand state — they are not a real group, so they
// are neither persisted to collapsedGroupIds nor touched by the search-mode
// expand/restore logic.
const favoritesExpanded = ref(true)

// Resolved favorite connections in saved order; ids of deleted connections
// are silently dropped (same tolerate-missing policy as recent connections).
const favoriteConns = computed<ConnectionConfig[]>(() => {
  return favoriteStore.favoriteIds
    .map(id => connectionStore.connections.find(c => c.id === id))
    .filter((c): c is ConnectionConfig => !!c)
    .filter(matchesConnFilters)
})

// ── Favorites drag & drop: reorder within the favorites list only ──
function onFavDragOver(e: DragEvent, conn: ConnectionConfig) {
  if (!reorderEnabled.value) return
  const el = e.currentTarget as HTMLElement
  const rect = el.getBoundingClientRect()
  const position = (e.clientY - rect.top) < rect.height / 2 ? 'before' : 'after'
  dropIndicator.value = { id: conn.id, position }
  dragOverGroupId.value = null
}

async function onFavDrop(e: DragEvent, conn: ConnectionConfig) {
  if (!reorderEnabled.value) return
  const indicator = dropIndicator.value
  dropIndicator.value = null
  const raw = e.dataTransfer?.getData('text/plain')
  if (!raw || !indicator) return
  try {
    const data = JSON.parse(raw)
    if (!Array.isArray(data) || data.length === 0) return
    let beforeId: string | undefined
    if (indicator.position === 'before') {
      beforeId = conn.id
    } else {
      // After: insert before the favorite that follows the target
      const ids = favoriteStore.favoriteIds
      const idx = ids.indexOf(conn.id)
      beforeId = idx >= 0 ? ids[idx + 1] : undefined
    }
    await favoriteStore.reorder(data, beforeId)
  } catch {
    // ignore parse errors
  }
}

function countTreeNodes(nodes: GroupTreeNode[]): number {
  let count = 0
  for (const node of nodes) {
    count += node.connections.length
    count += countTreeNodes(node.children)
  }
  return count
}

const totalFiltered = computed(() => {
  return countTreeNodes(filteredGrouped.value.roots) + filteredGrouped.value.ungrouped.length
})

function collectTreeConnIds(nodes: GroupTreeNode[]): string[] {
  const ids: string[] = []
  for (const node of nodes) {
    for (const c of node.connections) ids.push(c.id)
    ids.push(...collectTreeConnIds(node.children))
  }
  return ids
}

// Update selection when filter changes
watch(filteredGrouped, () => {
  const allIds = collectTreeConnIds(filteredGrouped.value.roots)
  for (const c of filteredGrouped.value.ungrouped) allIds.push(c.id)
  // Favorites rows are also selectable; they render above the tree
  if (favoritesExpanded.value) {
    allIds.unshift(...favoriteConns.value.map(c => c.id))
  }

  if (allIds.length === 0) {
    focusedId.value = searchQuery.value.trim() ? '__new_connection__' : null
    selectedIds.value = new Set()
  } else if (!focusedId.value || !allIds.includes(focusedId.value)) {
    focusedId.value = allIds[0]
    selectedIds.value = new Set([allIds[0]])
  }
}, { immediate: true })

// Track the previous group ID set so we can detect new vs deleted groups
const prevGroupIds = ref<Set<string>>(new Set())
const collapsedStateLoaded = ref(false)

// Sync expanded state when groups change (add/delete/rename) — preserve user collapse choices
watch(() => connectionStore.allGroupIds, (ids) => {
  if (!collapsedStateLoaded.value) return
  const currentIds = new Set<string>(ids)
  if (connectionStore.groups.length > 0) {
    currentIds.add('__ungrouped__')
  }

  // Remove stale group IDs from both expanded and collapsed
  const allKnown = new Set([...expandedGroups.value, ...collapsedGroupIds.value])
  for (const id of allKnown) {
    if (id === '__ungrouped__' && connectionStore.groups.length === 0) continue
    if (id !== '__ungrouped__' && !currentIds.has(id)) {
      expandedGroups.value.delete(id)
      collapsedGroupIds.value.delete(id)
    }
  }

  // New groups (and __ungrouped__ if first time) — expand by default
  for (const id of currentIds) {
    if (!prevGroupIds.value.has(id) && !collapsedGroupIds.value.has(id)) {
      expandedGroups.value.add(id)
    }
  }

  prevGroupIds.value = currentIds
})

// Initialize collapse state from persisted LocalState
async function initCollapseState() {
  try {
    const ls = useLocalStateStore()
    if (!ls.loaded) await ls.init()
    if (ls.state.collapsedGroupIds && ls.state.collapsedGroupIds.length > 0) {
      collapsedGroupIds.value = new Set(ls.state.collapsedGroupIds)
    }
  } catch {
    // Use default (all expanded)
  }

  // Build initial expandedGroups and prevGroupIds
  const allIds = connectionStore.allGroupIds.slice()
  if (connectionStore.groups.length > 0) {
    allIds.push('__ungrouped__')
  }
  expandedGroups.value = new Set(allIds.filter(id => !collapsedGroupIds.value.has(id)))
  prevGroupIds.value = new Set(allIds)
  collapsedStateLoaded.value = true
}

// Track previous search query state
const wasSearching = ref(false)

// Auto-expand all groups while searching; restore persisted state when search is cleared
watch(searchQuery, (q) => {
  const isSearching = !!q.trim()
  if (isSearching && !wasSearching.value) {
    // Entering search mode — expand all visually (don't touch collapsedGroupIds)
    expandedGroups.value = new Set()
    function expandTree(nodes: GroupTreeNode[]) {
      for (const node of nodes) {
        expandedGroups.value.add(node.group.id)
        expandTree(node.children)
      }
    }
    expandTree(filteredGrouped.value.roots)
    if (connectionStore.groups.length > 0) {
      expandedGroups.value.add('__ungrouped__')
    }
  } else if (!isSearching && wasSearching.value) {
    // Exiting search mode — restore from persisted collapsed state
    const allIds = connectionStore.allGroupIds
    if (connectionStore.groups.length > 0) {
      allIds.push('__ungrouped__')
    }
    syncExpandedFromCollapsed(allIds)
    // Clean stale entries from collapsedGroupIds
    collapsedGroupIds.value = new Set(
      [...collapsedGroupIds.value].filter(id => id === '__ungrouped__' || connectionStore.groups.some(g => g.id === id))
    )
  }
  wasSearching.value = isSearching
})

// ── Root element queries ──
// Connection-item lookups (scroll to active, drop positioning).
const panelsEl = ref<HTMLDivElement>()

// ── Keyboard navigation ──
// The navigation list mirrors the visual order (issue #1717 #4): favorites
// group, then each group header → its expanded children (connections +
// nested groups), then the virtual (No Group) group, then flat ungrouped
// connections. Group headers participate as `group:<id>` pseudo-ids so
// ←/→/Enter/F2 can act on them (issue #1717 #3).
const GROUP_FOCUS_PREFIX = 'group:'
// The favorites header is virtual too — its id namespace can never collide
// with real group ids (generateGroupId → `grp-*`).
const FAVORITES_FOCUS_ID = 'group:__favorites__'

function groupFocusId(groupId: string): string {
  return GROUP_FOCUS_PREFIX + groupId
}

function focusedGroupId(): string | null {
  const id = focusedId.value
  return id?.startsWith(GROUP_FOCUS_PREFIX) ? id.slice(GROUP_FOCUS_PREFIX.length) : null
}

// Move the keyboard focus to a navigation entry. Connections get the
// selection (active highlight) as before; a group header only gets focus —
// groups don't join the multi-select set.
function setFocusedNavId(id: string) {
  focusedId.value = id
  if (id.startsWith(GROUP_FOCUS_PREFIX)) {
    selectedIds.value = new Set()
  } else {
    selectedIds.value = new Set([id])
  }
}

function getAllVisibleIds(): string[] {
  const ids: string[] = []
  if (favoriteConns.value.length > 0) {
    ids.push(FAVORITES_FOCUS_ID)
    if (favoritesExpanded.value) {
      for (const c of favoriteConns.value) ids.push(c.id)
    }
  }
  function collectVisible(nodes: GroupTreeNode[]) {
    for (const node of nodes) {
      ids.push(groupFocusId(node.group.id))
      if (expandedGroups.value.has(node.group.id)) {
        // Same order as the GroupTreeItem template: child groups first,
        // then this group's own connections.
        collectVisible(node.children)
        for (const c of node.connections) ids.push(c.id)
      }
    }
  }
  collectVisible(filteredGrouped.value.roots)
  if (connectionStore.groups.length > 0) {
    if (filteredGrouped.value.ungrouped.length > 0) {
      ids.push(groupFocusId('__ungrouped__'))
      if (expandedGroups.value.has('__ungrouped__')) {
        for (const c of filteredGrouped.value.ungrouped) ids.push(c.id)
      }
    }
  } else {
    for (const c of filteredGrouped.value.ungrouped) ids.push(c.id)
  }
  if (searchQuery.value.trim()) {
    ids.push('__new_connection__')
  }
  return ids
}

function scrollActiveIntoView() {
  nextTick(() => {
    const activeEl = panelsEl.value?.querySelector('.connection-item.active, .group-header.focused') as HTMLElement
    activeEl?.scrollIntoView({ block: 'nearest' })
  })
}

function onListKeydown(e: KeyboardEvent) {
  if (showForm.value || menuVisible.value || groupMenuVisible.value) return
  const ids = getAllVisibleIds()
  if (ids.length === 0) return

  const idx = ids.indexOf(focusedId.value || '')

  if (e.key === 'ArrowDown') {
    e.preventDefault()
    const nextIdx = idx >= 0 && idx < ids.length - 1 ? idx + 1 : 0
    setFocusedNavId(ids[nextIdx])
    scrollActiveIntoView()
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    const prevIdx = idx > 0 ? idx - 1 : ids.length - 1
    setFocusedNavId(ids[prevIdx])
    scrollActiveIntoView()
  } else if (e.key === 'ArrowRight') {
    // Explorer semantics: → expands a collapsed group; on an expanded one it
    // steps into the first child. The favorites/(No Group) virtual groups
    // only expand.
    e.preventDefault()
    const gid = focusedGroupId()
    if (!gid) return
    if (gid === '__favorites__') {
      if (!favoritesExpanded.value) favoritesExpanded.value = true
      else if (ids[idx + 1]) setFocusedNavId(ids[idx + 1])
    } else if (!expandedGroups.value.has(gid)) {
      void toggleGroup(gid)
    } else if (ids[idx + 1]) {
      setFocusedNavId(ids[idx + 1])
    }
  } else if (e.key === 'ArrowLeft') {
    // Explorer semantics: ← collapses an expanded group; on a collapsed one
    // (or a connection) it moves up to the parent group header.
    e.preventDefault()
    const gid = focusedGroupId()
    if (gid && gid !== '__favorites__') {
      if (expandedGroups.value.has(gid)) {
        void toggleGroup(gid)
      } else if (gid !== '__ungrouped__') {
        const parentId = connectionStore.groups.find(g => g.id === gid)?.parentId
        if (parentId && ids.includes(groupFocusId(parentId))) setFocusedNavId(groupFocusId(parentId))
      }
      return
    }
    if (gid === '__favorites__') {
      if (favoritesExpanded.value) favoritesExpanded.value = false
      return
    }
    const conn = connectionStore.connections.find(c => c.id === focusedId.value)
    if (conn?.groupId && ids.includes(groupFocusId(conn.groupId))) {
      setFocusedNavId(groupFocusId(conn.groupId))
    }
  } else if (e.key === 'Enter') {
    e.preventDefault()
    const gid = focusedGroupId()
    if (gid === '__favorites__') {
      favoritesExpanded.value = !favoritesExpanded.value
      return
    }
    if (gid) {
      toggleGroup(gid)
      return
    }
    if (focusedId.value === '__new_connection__') {
      openNewFormFromSearch()
      return
    }
    const ids = getSelectedConnectionIds()
    if (ids.length > 0) {
      for (const id of ids) {
        const c = connectionStore.connections.find(c => c.id === id)
        if (c) {
          emit('connect', c)
        }
      }
      selectedIds.value = new Set()
    }
  } else if (e.key === 'F2') {
    // File-explorer rename (issue #1732): F2 renames the focused group
    // inline, or the focused/selected connection. Virtual groups can't be
    // renamed.
    e.preventDefault()
    const gid = focusedGroupId()
    if (gid && gid !== '__favorites__' && gid !== '__ungrouped__') {
      const group = connectionStore.groups.find(g => g.id === gid)
      if (group) renamingGroupId.value = gid
      return
    }
    const id = focusedId.value || selectedConn.value?.id || [...selectedIds.value][0]
    const conn = id ? connectionStore.connections.find(c => c.id === id) : undefined
    if (conn) startConnRename(conn)
  }
}


// ── Drag & drop ──
const dragOverGroupId = ref<string | null>(null)
// Insertion indicator for manual reordering. `id` is a connection id or a
// group id (or '__ungrouped__'); position drives before/after/inside visuals.
const dropIndicator = ref<{ id: string; position: 'before' | 'after' | 'inside' } | null>(null)

// Reordering is only meaningful against the full, unfiltered list.
const reorderEnabled = computed(() => !searchQuery.value.trim() && selectedTypeFilter.value === 'all')

function onDragStart(e: DragEvent, conn: ConnectionConfig) {
  const ids = getSelectedConnectionIds()
  // If dragging an unselected item, drag just this one
  if (!ids.includes(conn.id)) {
    selectedIds.value = new Set()
    e.dataTransfer!.setData('text/plain', JSON.stringify([conn.id]))
  } else {
    e.dataTransfer!.setData('text/plain', JSON.stringify(ids))
  }
  // Terminal-type connections can also be dropped onto a workspace panel to
  // connect + split at the drop position. The row-under-cursor wins over the
  // selection on purpose — a split drop is a single-connection gesture.
  if (isWorkspaceHostType(conn.type)) {
    e.dataTransfer!.setData('application/conn-id', conn.id)
  }
  // Any connection can be dropped onto the tab bar to open a tab there.
  e.dataTransfer!.setData('application/conn-open', conn.id)
  e.dataTransfer!.effectAllowed = 'move'
}

function onDragEnd() {
  dragOverGroupId.value = null
  dropIndicator.value = null
}

// Ordered connection ids within a group, matching connections array order.
function connSiblingIds(groupId: string | undefined): string[] {
  return connectionStore.connections
    .filter(c => (c.groupId || undefined) === (groupId || undefined))
    .map(c => c.id)
}

// ── Connection item drag (reorder within / across groups) ──
function onConnDragOver(e: DragEvent, conn: ConnectionConfig) {
  if (!reorderEnabled.value) return
  const el = e.currentTarget as HTMLElement
  const rect = el.getBoundingClientRect()
  const position = (e.clientY - rect.top) < rect.height / 2 ? 'before' : 'after'
  dropIndicator.value = { id: conn.id, position }
  dragOverGroupId.value = null
}

async function onConnDrop(e: DragEvent, conn: ConnectionConfig) {
  const indicator = dropIndicator.value
  dropIndicator.value = null
  const raw = e.dataTransfer?.getData('text/plain')
  if (!raw || !indicator) return
  try {
    const data = JSON.parse(raw)
    if (!Array.isArray(data) || data.length === 0) return
    const targetGroupId = conn.groupId || undefined
    let beforeId: string | undefined
    if (indicator.position === 'before') {
      beforeId = conn.id
    } else {
      const siblings = connSiblingIds(targetGroupId)
      const idx = siblings.indexOf(conn.id)
      beforeId = idx >= 0 ? siblings[idx + 1] : undefined
    }
    await connectionStore.moveConnections(data, targetGroupId, beforeId)
    selectedIds.value = new Set()
  } catch {
    // ignore parse errors
  }
}

// ── Group header drag (reorder siblings vs reparent/move-in) ──
function onGroupDragOver(groupId: string, e?: DragEvent) {
  if (reorderEnabled.value && e && groupId !== '__ungrouped__') {
    const el = e.currentTarget as HTMLElement
    const rect = el.getBoundingClientRect()
    const offset = e.clientY - rect.top
    const edge = rect.height * 0.28
    if (offset < edge) {
      dropIndicator.value = { id: groupId, position: 'before' }
      dragOverGroupId.value = null
      return
    }
    if (offset > rect.height - edge) {
      dropIndicator.value = { id: groupId, position: 'after' }
      dragOverGroupId.value = null
      return
    }
  }
  // Middle region (or reorder disabled / ungrouped): move-in / reparent
  dropIndicator.value = null
  dragOverGroupId.value = groupId
}

function onGroupDragLeave(groupId: string) {
  if (dragOverGroupId.value === groupId) {
    dragOverGroupId.value = null
  }
  if (dropIndicator.value?.id === groupId) {
    dropIndicator.value = null
  }
}

async function onGroupDrop(groupId: string, e: DragEvent) {
  const indicator = dropIndicator.value
  dragOverGroupId.value = null
  dropIndicator.value = null
  const raw = e.dataTransfer?.getData('text/plain')
  if (!raw) return
  try {
    const data = JSON.parse(raw)
    // Dropping a group
    if (data && data.type === 'group') {
      if (indicator && indicator.id === groupId && indicator.position !== 'inside') {
        // Reorder as sibling of the target group
        const target = connectionStore.groups.find(g => g.id === groupId)
        const newParentId = target?.parentId
        let beforeId: string | undefined
        if (indicator.position === 'before') {
          beforeId = groupId
        } else {
          const siblings = connectionStore.groups
            .filter(g => (g.parentId || undefined) === (newParentId || undefined))
            .map(g => g.id)
          const idx = siblings.indexOf(groupId)
          beforeId = idx >= 0 ? siblings[idx + 1] : undefined
        }
        await connectionStore.moveGroup(data.id, newParentId, beforeId)
        return
      }
      // Middle: move into this group as a child
      const targetParentId = groupId === '__ungrouped__' ? undefined : groupId
      await connectionStore.reparentGroup(data.id, targetParentId)
      return
    }
    // Dropping connections
    if (Array.isArray(data) && data.length > 0) {
      const targetGroupId = groupId === '__ungrouped__' ? undefined : groupId
      if (indicator && indicator.id === groupId && indicator.position !== 'inside') {
        // Reorder relative to the group header: before = group's first slot
        let beforeId: string | undefined
        if (indicator.position === 'before') {
          beforeId = connSiblingIds(targetGroupId)[0]
        } else {
          beforeId = undefined // after header: append to group end
        }
        await connectionStore.moveConnections(data, targetGroupId, beforeId)
      } else {
        await connectionStore.moveConnections(data, targetGroupId)
      }
      selectedIds.value = new Set()
    }
  } catch {
    // ignore parse errors
  }
}

// ── Connection click / multi-select ──
const lastClickId = ref<string | null>(null)

function onItemClick(e: MouseEvent, conn: ConnectionConfig) {
  if (e.shiftKey && lastClickId.value) {
    // Range select from last click to current
    const ids = getAllVisibleIds()
    const anchorIdx = ids.indexOf(lastClickId.value)
    const currentIdx = ids.indexOf(conn.id)
    if (anchorIdx >= 0 && currentIdx >= 0) {
      const [start, end] = anchorIdx < currentIdx ? [anchorIdx, currentIdx] : [currentIdx, anchorIdx]
      const selected = new Set<string>()
      for (let i = start; i <= end; i++) {
        // The visual list now contains group-header pseudo-ids (#1717);
        // selection stays connection-only.
        if (!ids[i].startsWith(GROUP_FOCUS_PREFIX)) selected.add(ids[i])
      }
      selectedIds.value = selected
    }
    focusedId.value = conn.id
  } else if (e.ctrlKey || e.metaKey) {
    // Toggle multi-select
    if (selectedIds.value.has(conn.id)) {
      selectedIds.value.delete(conn.id)
    } else {
      selectedIds.value.add(conn.id)
    }
    selectedIds.value = new Set(selectedIds.value)
    lastClickId.value = conn.id
  } else {
    focusedId.value = conn.id
    selectedIds.value = new Set([conn.id])
    lastClickId.value = conn.id
  }
}

// ── Locate a connection from the tab context menu ──
async function locateConnectionById(id: string) {
  const conn = connectionStore.connections.find(c => c.id === id)
  if (!conn) return

  // Surface the target: drop any search / type filter that could hide it.
  searchQuery.value = ''
  selectedTypeFilter.value = 'all'

  // Expand the containing group (and its ancestors) so the row is rendered.
  if (conn.groupId) {
    let gid: string | undefined = conn.groupId
    while (gid) {
      expandedGroups.value.add(gid)
      collapsedGroupIds.value.delete(gid)
      const g = connectionStore.groups.find(g => g.id === gid)
      gid = g?.parentId
    }
    expandedGroups.value = new Set(expandedGroups.value)
  } else if (connectionStore.groups.length > 0) {
    // Ungrouped target with real groups present → expand the virtual No-Group group.
    expandedGroups.value.add('__ungrouped__')
    collapsedGroupIds.value.delete('__ungrouped__')
    expandedGroups.value = new Set(expandedGroups.value)
  }

  // Select the target. focusedId is set before the filter watcher flushes,
  // so that watcher keeps our selection instead of resetting to the first row.
  focusedId.value = conn.id
  lastClickId.value = conn.id
  selectedConn.value = conn
  selectedIds.value = new Set([conn.id])

  await nextTick()
  await nextTick()
  const row = panelsEl.value?.querySelector<HTMLElement>(`.connection-item[data-conn-id="${conn.id}"]`)
  row?.scrollIntoView({ block: 'nearest' })
}

function onLocateConnection(e: Event) {
  const id = (e as CustomEvent)?.detail?.id
  if (typeof id === 'string') locateConnectionById(id)
}

function onItemDblClick(conn: ConnectionConfig) {
  selectedIds.value = new Set()
  emit('connect', conn)
}

// ── Context menu helper ──
function getSelectedConnectionIds(): string[] {
  if (selectedIds.value.size > 0) {
    return [...selectedIds.value]
  }
  if (selectedConn.value) {
    return [selectedConn.value.id]
  }
  if (focusedId.value) {
    return [focusedId.value]
  }
  return []
}

// ── Connection context menu ──
const menuVisible = ref(false)
const selectedConn = ref<ConnectionConfig | null>(null)
const menuRef = ref<InstanceType<typeof ConnectionContextMenu> | null>(null)

function onContextMenu(e: MouseEvent, conn: ConnectionConfig) {
  e.stopPropagation()
  selectedConn.value = conn
  // If right-clicking on a non-multi-selected item, clear others and select this one
  if (!selectedIds.value.has(conn.id)) {
    selectedIds.value = new Set([conn.id])
    focusedId.value = conn.id
  }
  menuRef.value?.openAt(e.clientX, e.clientY)
}

function onConnMoreClick(e: MouseEvent, conn: ConnectionConfig) {
  const btn = e.currentTarget as HTMLElement
  const rect = btn.getBoundingClientRect()
  selectedConn.value = conn
  if (!selectedIds.value.has(conn.id)) {
    selectedIds.value = new Set([conn.id])
    focusedId.value = conn.id
  }
  menuRef.value?.openAt(rect.right + 4, rect.top)
}

function closeMenu() {
  menuVisible.value = false
}




// Open the WSL distro's file manager in a standalone tab (wsl-file session).






// Whether the given connection id currently has an open panel/session.








// Resolved multi-select targets for the shared context menu (always includes
// the right-clicked connection).
const ctxTargets = computed<ConnectionConfig[]>(() => {
  const conns = getSelectedConnectionIds()
    .map(id => connectionStore.connections.find(c => c.id === id))
    .filter(Boolean) as ConnectionConfig[]
  if (conns.length > 0) return conns
  return selectedConn.value ? [selectedConn.value] : []
})

function onCtxConnect(targets: ConnectionConfig[], kind?: 'file' | 'wsl-file' | 'monitor') {
  for (const c of targets) {
    emit('connect', c, kind)
  }
}

// Context-menu "built-in browser": forward the ready-made web config through
// the persist=false entry so SSH-tunneled quick access stays out of the list.
function onCtxConnectWeb(config: ConnectionConfig) {
  emit('connectOnly', config)
}

function onCtxConnectToWorkspace(targets: ConnectionConfig[], workspaceId: string) {
  for (const c of targets) {
    if (c.type !== 'ssh') continue
    emit('connectToWorkspace', { config: c, workspaceId })
  }
}

function onCtxCreateWorkspace(targets: ConnectionConfig[]) {
  emit('createWorkspace', targets)
}

function onCtxDelete(targets: ConnectionConfig[]) {
  connectionStore.removeMany(targets.map(c => c.id))
  selectedIds.value = new Set()
}

function doEdit(config: ConnectionConfig) {
  editConfig.value = { ...config }
  showForm.value = true
}

// ── Inline rename (issue #1732) ──
// Connections and groups rename in place — the row's name label swaps for a
// RenameInput field (Enter commits, Esc cancels, blur commits), like a file
// rename. Replaces the old rename dialogs for the sidebar tree.
const renamingConnId = ref<string | null>(null)
const renamingGroupId = ref<string | null>(null)

function startConnRename(conn: ConnectionConfig) {
  hideConnTip()
  renamingConnId.value = conn.id
}

// Persist the new name and keep any live saved-workspace tab label in sync
// (same linkage the workspace edit dialog maintains).
async function applyConnRename(conn: ConnectionConfig, rawName: string) {
  renamingConnId.value = null
  const name = rawName.trim()
  if (!name || name === conn.name) return
  await connectionStore.update(conn.id, { name })
  for (const tb of tabStore.tabs) {
    if (tb.type === 'workspace' && tb.savedWorkspaceId === conn.id) tabStore.renameTab(tb.id, name)
  }
}

function applyGroupRename(group: { id: string; name: string }, rawName: string) {
  renamingGroupId.value = null
  const name = rawName.trim()
  if (!name || name === group.name) return
  connectionStore.renameGroup(group.id, name)
}

// Context-menu entry: the menu closes itself, the row flips to editing.
function onCtxRename(config: ConnectionConfig) {
  startConnRename(config)
}

// ── Hover details tooltip (issue #1732) ──
// One teleported singleton; the connection-list delegates mouseover and looks
// the row up via its data-conn-id attribute, so all four render sites (group
// tree, favorites, ungrouped, flat) share it for free.
const tipConn = ref<ConnectionConfig | null>(null)
const tipVisible = ref(false)
const tipX = ref(0)
const tipY = ref(0)
let tipTimer: ReturnType<typeof setTimeout> | null = null
let tipConnId: string | null = null

function hideConnTip() {
  if (tipTimer) { clearTimeout(tipTimer); tipTimer = null }
  tipVisible.value = false
  tipConn.value = null
  tipConnId = null
}

function onListMouseOver(e: MouseEvent) {
  const target = e.target as HTMLElement
  const row = target.closest?.('[data-conn-id]') as HTMLElement | null
  if (!row) { hideConnTip(); return }
  const id = row.dataset.connId
  // Re-entering children of the same row keeps the pending/visible tooltip.
  if (!id || id === tipConnId) return
  hideConnTip()
  // No tooltip while the row is being renamed in place.
  if (renamingConnId.value === id) return
  const conn = connectionStore.connections.find(c => c.id === id)
  if (!conn) return
  tipConnId = id
  tipConn.value = conn
  tipX.value = e.clientX + 14
  tipY.value = e.clientY + 16
  tipTimer = setTimeout(() => { tipVisible.value = true }, 450)
}

function tipTypeLabel(c: ConnectionConfig): string {
  if (c.type === 'database') return c.dbType || c.type
  if (c.type === 'container') return c.containerRuntime || c.type
  const entry = CONNECTION_TYPES.find(i => i.type === c.type)
  return (entry?.labelKey ? t(entry.labelKey) : undefined) ?? entry?.label ?? c.type
}

const tipType = computed(() => (tipConn.value ? tipTypeLabel(tipConn.value) : ''))
const tipHost = computed(() => {
  const c = tipConn.value
  if (!c) return ''
  if (c.type === 'local' || c.type === 'wsl') return c.shellPath ? getShellLabel(c.shellPath) : c.host
  return c.host
})
// Port gets its own row (issue #1717 #1); shell-type connections carry a
// meaningless 0.
const tipPort = computed(() => {
  const c = tipConn.value
  return c?.port ? String(c.port) : ''
})
const tipUser = computed(() => {
  const c = tipConn.value
  if (!c) return ''
  // Identity connections keep user empty; resolve the display name like the
  // row subtitle does.
  if (!c.user && c.authType === 'identity' && c.identityId) {
    return useIdentityStore().identities.find(i => i.id === c.identityId)?.username || ''
  }
  return c.user
})
// Keep the tooltip on-screen near the cursor; clamped against a rough max
// size (max-width 21rem, ~6 rows).
const tipStyle = computed(() => ({
  left: Math.max(0, Math.min(tipX.value, window.innerWidth - 350)) + 'px',
  top: Math.max(0, Math.min(tipY.value, window.innerHeight - 190)) + 'px',
}))




// ── Standalone new group ──
const showNewGroupDialog = ref(false)

const newConnGroupId = ref<string | undefined>(undefined)
const newGroupParentId = ref<string | undefined>(undefined)

// Tree data for el-tree-select
interface TreeOption {
  value: string
  label: string
  children?: TreeOption[]
}

const groupTreeData = computed<TreeOption[]>(() => {
  function buildTree(nodes: GroupTreeNode[]): TreeOption[] {
    return nodes.map(node => ({
      value: node.group.id,
      label: node.group.name,
      children: node.children.length > 0 ? buildTree(node.children) : undefined,
    }))
  }
  return [
    { value: '__none__', label: t('conn.noGroup') },
    ...buildTree(connectionStore.groupedConnections.roots),
  ]
})

function doNewConnInGroup() {
  closeMenu()
  closeGroupMenu()
  closeEmptyAreaMenu()
  editConfig.value = undefined
  newConnGroupId.value = selectedGroup.value?.id !== '__ungrouped__' ? selectedGroup.value?.id : undefined
  showForm.value = true
}

function doNewGroup(parentGroupId?: string) {
  closeMenu()
  closeGroupMenu()
  closeEmptyAreaMenu()
  // Clear the parent first, then render the explicitly-passed group. Callers
  // decide what to pass; empty-area creation passes nothing, so it defaults
  // to "None" instead of carrying over a previously-selected group.
  newGroupParentId.value = parentGroupId
  showNewGroupDialog.value = true
}

function selectedGroupParentId(): string | undefined {
  return (selectedGroup.value && selectedGroup.value.id !== '__ungrouped__') ? selectedGroup.value.id : undefined
}

async function confirmNewGroup(name: string, parentId: string | undefined) {
  // save in background, don't block dialog close
  await connectionStore.addGroup(name, parentId)
}

// ── Move to (unified dialog for connections and groups) ──
const changeDialogMode = ref<'connections' | 'group'>('connections')


function doChangeParentGroup() {
  closeMenu()
  closeGroupMenu()
  closeEmptyAreaMenu()
  changeDialogMode.value = 'group'
  changeGroupTargetId.value = selectedGroup.value?.parentId
  showChangeGroupDialog.value = true
}

// ── Change group ──
const showChangeGroupDialog = ref(false)
const changeGroupTargetId = ref<string | undefined>(undefined)
const showChangeNewGroupDialog = ref(false)
const changeNewGroupParentId = ref<string | undefined>(undefined)
const externalChangeGroupIds = ref<string[]>([])

// Open change-group dialog from outside (e.g. StartTab card context menu)
function openChangeGroupFor(ids: string[]) {
  externalChangeGroupIds.value = ids
  changeDialogMode.value = 'connections'
  const groups = new Set(ids.map(id => {
    const c = connectionStore.connections.find(c => c.id === id)
    return c?.groupId || '__none__'
  }))
  if (groups.size === 1) {
    const g = [...groups][0]
    changeGroupTargetId.value = g === '__none__' ? undefined : g
  } else {
    changeGroupTargetId.value = undefined
  }
  showChangeGroupDialog.value = true
}

function getChangeGroupIds(): string[] {
  if (externalChangeGroupIds.value.length > 0) {
    return externalChangeGroupIds.value
  }
  return getSelectedConnectionIds()
}

async function confirmChangeGroup() {
  if (changeDialogMode.value === 'group') {
    if (selectedGroup.value && selectedGroup.value.id !== '__ungrouped__') {
      // "(无分组)" (__none__) means the root level — normalize to undefined,
      // same as the connections branch below, so the literal sentinel never
      // lands in parentId (issue #1683).
      const parent = changeGroupTargetId.value === '__none__' ? undefined : changeGroupTargetId.value
      await connectionStore.reparentGroup(selectedGroup.value.id, parent)
    }
    showChangeGroupDialog.value = false
    return
  }

  const val = changeGroupTargetId.value
  if (val === '__new__') {
    showChangeNewGroupDialog.value = true
    return
  }
  const groupId = val === '__none__' ? undefined : val
  const ids = getChangeGroupIds()
  connectionStore.setConnectionsGroup(ids, groupId)
  selectedIds.value = new Set()
  showChangeGroupDialog.value = false
  changeGroupTargetId.value = undefined
  externalChangeGroupIds.value = []
}

async function confirmChangeNewGroup(name: string, parentId: string | undefined) {
  const group = await connectionStore.addGroup(name, parentId)
  const ids = getChangeGroupIds()
  if (ids.length > 0) {
    connectionStore.setConnectionsGroup(ids, group.id)
    selectedIds.value = new Set()
  }
  showChangeGroupDialog.value = false
  changeGroupTargetId.value = undefined
  externalChangeGroupIds.value = []
}

// Clear external IDs when dialog is closed without saving
watch(showChangeGroupDialog, (open) => {
  if (!open) externalChangeGroupIds.value = []
})

// ── Group context menu ──
const groupMenuVisible = ref(false)
const selectedGroup = ref<ConnectionGroup | null>(null)
const groupMenuRef = ref<InstanceType<typeof GroupContextMenu> | null>(null)

function onGroupContextMenu(e: MouseEvent, group: ConnectionGroup) {
  e.stopPropagation()
  // Focus the header like a connection row right-click selects its row, so
  // F2 / arrow keys land on the group the menu was opened from (#1717).
  setFocusedNavId(groupFocusId(group.id))
  selectedGroup.value = group
  groupMenuRef.value?.openAt(e.clientX, e.clientY)
}

// Header click selects the group (keyboard-focus visual) and toggles it, the
// same single gesture as before plus selection (#1717).
function onGroupHeaderClick(group: { id: string }) {
  setFocusedNavId(groupFocusId(group.id))
  void toggleGroup(group.id)
}

function onFavoritesHeaderClick() {
  setFocusedNavId(FAVORITES_FOCUS_ID)
  favoritesExpanded.value = !favoritesExpanded.value
}

function closeGroupMenu() {
  groupMenuVisible.value = false
}

// ── Empty area context menu ──
const emptyAreaMenuVisible = ref(false)
const emptyAreaMenuRef = ref<InstanceType<typeof Menu> | null>(null)

function onEmptyAreaContextMenu(e: MouseEvent) {
  emptyAreaMenuRef.value?.openAt(e.clientX, e.clientY)
}

function closeEmptyAreaMenu() {
  emptyAreaMenuVisible.value = false
}

// ── Virtual group context menu ──
function onVirtualGroupContextMenu(e: MouseEvent) {
  e.stopPropagation()
  selectedGroup.value = { id: '__ungrouped__', name: t('conn.noGroup') }
  groupMenuRef.value?.openAt(e.clientX, e.clientY)
}

// ── Rename group ──
// Inline edit on the group header (RenameInput in GroupTreeItem), same as
// connection rows — the dialog flow was replaced (#1732).
function doRenameGroup() {
  if (!selectedGroup.value || selectedGroup.value.id === '__ungrouped__') return
  renamingGroupId.value = selectedGroup.value.id
}

// ── Delete group ──
const showDeleteGroupDialog = ref(false)


function doDeleteGroup() {
  closeGroupMenu()
  if (!selectedGroup.value) return
  const connCount = connectionStore.connections.filter(c => c.groupId === selectedGroup.value!.id).length
  const childCount = connectionStore.groups.filter(cg => cg.parentId === selectedGroup.value!.id).length
  if (connCount === 0 && childCount === 0) {
    connectionStore.deleteGroup(selectedGroup.value.id, 'move-out')
    return
  }
  showDeleteGroupDialog.value = true
}

async function confirmDeleteGroup(connAction: 'delete-connections' | 'move-out') {
  if (selectedGroup.value) {
    // Deleting the connections too implies deleting nested child groups.
    const childAction = connAction === 'delete-connections' ? 'delete-all' : 'move-up'
    await connectionStore.deleteGroup(selectedGroup.value.id, connAction, childAction)
  }
  showDeleteGroupDialog.value = false
  selectedGroup.value = null
}

// ── New-connection dropdown ──
const showNewConnMenu = ref(false)
const newConnMenuRef = ref<InstanceType<typeof Menu> | null>(null)

function closeNewConnMenu() {
  showNewConnMenu.value = false
}

function onNewConnSelect(cmd: string) {
  closeNewConnMenu()
  onNewConnCommand(cmd)
}

// ── One-shot sorts (persist as the manual drag order) ──
function doSortGroup() {
  const group = selectedGroup.value
  if (!group) return
  if (group.id === '__ungrouped__') connectionStore.sortUngroupedByName()
  else connectionStore.sortGroupByName(group.id)
}

function doSortAll() {
  connectionStore.sortByName()
}

function onNewConnCommand(cmd: string) {
  if (cmd === 'new-connection') {
    // Match quick-connect behavior: when the search box has content, parse it
    // into the new-connection form so fields are pre-filled; otherwise open a
    // blank form.
    if (searchQuery.value.trim()) {
      openNewFormFromSearch()
    } else {
      openNewForm()
    }
  } else if (cmd === 'new-group') {
    newGroupParentId.value = undefined
    showNewGroupDialog.value = true
  } else if (cmd === 'new-workspace') {
    // Empty saved-workspace record via the shared name + group dialog.
    openWorkspaceNameDialog({ title: t('workspace.newWorkspace') }).then(async result => {
      if (!result) return
      await createEmptyWorkspaceRecord(result.name, result.groupId)
    })
  } else if (cmd === 'netscan') {
    emit('openNetscan')
  } else if (cmd === 'import') {
    showImportDialog.value = true
  } else if (cmd === 'export') {
    showExportDialog.value = true
  }
}


function getShellLabel(path: string): string {
  // Shared helper (utils/shellLabel.ts): same labels as the start-page
  // dropdown, connection form and settings, including the Cygwin/MSYS2
  // bash.exe disambiguation the inline copy here was missing.
  return getShellLabelBase(path, 'Local')
}

function getSubtitle(conn: ConnectionConfig): string {
  if (conn.type === 'container') return conn.containerRuntime || 'container'
  return formatConnSubtitle(conn, getShellLabel)
}

function connIcon(conn: ConnectionConfig) {
  // Resolves the brand glyph off the registry's icon field; SSH additionally
  // swaps in the detected remote-OS mark.
  return connectionDisplayIcon(conn) || connectionTypeIcon(conn) || SquareTerminal
}


// ── Form handlers ──
function openNewForm() {
  editConfig.value = undefined
  newConnGroupId.value = undefined
  showForm.value = true
}

function openNewFormFromSearch() {
  const parsed = parseQuickConnect(searchQuery.value.trim())
  editConfig.value = (parsed || { host: searchQuery.value.trim() }) as ConnectionConfig
  selectedIds.value = new Set()
  newConnGroupId.value = undefined
  showForm.value = true
}

function onSave(config: ConnectionConfig) {
  if (editConfig.value?.id) {
    connectionStore.update(config.id, config)
  } else {
    connectionStore.add(config)
  }
  showForm.value = false
  editConfig.value = undefined
}

async function onConnectFromForm(config: ConnectionConfig) {
  const saved = editConfig.value?.id
    ? await connectionStore.update(config.id, config)
    : await connectionStore.add(config)
  if (!saved) return
  showForm.value = false
  editConfig.value = undefined
  emit('connect', config)
}

// ── Lifecycle ──
onMounted(async () => {
  window.addEventListener('app:locate-connection', onLocateConnection)
  // Restore group collapse state from persisted settings
  await initCollapseState()
  // Load all fonts for personalization panel
  try {
    const fonts = await GetAllFonts()
    if (fonts && fonts.length > 0) {
      allFonts.value = fonts
      // Migrate a legacy full-stack fontFamily down to its bare family name so
      // it matches a dropdown option (and the new single-name default).
      const names = new Set(allFonts.value.map(f => f.Name))
      const cur = settingsStore.settings.terminal.fontFamily
      const normalized = normalizeFontFamilyValue(cur, names)
      if (normalized !== cur) {
        settingsStore.settings.terminal.fontFamily = normalized
        settingsStore.save()
      }
    }
  } catch {
    // Fall back to FONT_OPTIONS
  }
})

onUnmounted(() => {
  window.removeEventListener('app:locate-connection', onLocateConnection)
})

// Provide to GroupTreeItem (after all refs/functions are defined)
provide('expandedGroups', expandedGroups)
provide('selectedIds', selectedIds)
// Keyboard focus participates in group headers too (issue #1717 #3/#4).
provide('focusedId', focusedId)
provide('openPanelConnIds', openPanelConnIds)
provide('dragOverGroupId', dragOverGroupId)
provide('dropIndicator', dropIndicator)
provide('groupHandlers', {
  onGroupHeaderClick,
  onGroupContextMenu,
  onGroupDragOver,
  onGroupDragLeave,
  onGroupDrop,
  onItemClick,
  onItemDblClick,
  onDragStart,
  onDragEnd,
  onConnDragOver,
  onConnDrop,
  onContextMenu,
  onConnMoreClick,
})
provide('utils', {
  connIcon,
  getSubtitle,
  t,
})
// Inline-rename state for GroupTreeItem (#1732): function accessors so the
// refs stay reactive across the provide boundary.
provide('connRename', {
  isRenamingConn: (id: string) => renamingConnId.value === id,
  isRenamingGroup: (id: string) => renamingGroupId.value === id,
  commitConn: applyConnRename,
  cancelConn: () => { renamingConnId.value = null },
  commitGroup: applyGroupRename,
  cancelGroup: () => { renamingGroupId.value = null },
})

// Open move-to dialog for a specific group (from StartTabContent)
function openChangeGroupForGroup(groupId: string) {
  selectedGroup.value = connectionStore.groups.find(g => g.id === groupId) || null
  changeDialogMode.value = 'group'
  changeGroupTargetId.value = selectedGroup.value?.parentId
  showChangeGroupDialog.value = true
}

defineExpose({
  focusSearch,
  openQuickCommands,
  openTab,
  openChangeGroupFor,
  openChangeGroupForGroup,
  activeView,
  focusAIInput: () => aiRef.value?.focusInput(),
})
</script>

<style scoped>
/* display:contents — transparent to the shell's flex column layout */
.sidebar-panels {
  display: contents;
}

.sb-icon-btn {
  width: 1.625rem;
  height: 1.625rem;
  display: flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  flex-shrink: 0;
}

.sb-icon-btn:hover {
  color: var(--text-primary);
  background: var(--bg-hover);
}

.search-box {
  display: flex;
  align-items: center;
  /* Matches the transfer panel's action-bar spacing (0.125rem). */
  gap: 0.125rem;
  padding: 0.375rem;
  flex-shrink: 0;
}

.connection-list {
  flex: 1;
  overflow-y: auto;
  /* Left edge tighter than the right so rows start closer to the sidebar. */
  padding: 0 0.5rem 0.5rem 0.25rem;
  outline: none;
}

/* Connection glyphs are 16px in a 22px chip in every display mode (chip and
   glyph grow together, so the chip keeps its 3px side padding and the indent
   columns stay aligned). The templates' inline 0.875rem size is the compact
   baseline; the font-size override needs !important against it. */
.connection-list :deep(.conn-icon) {
  width: 1.375rem;
  height: 1.375rem;
}
.connection-list :deep(.conn-icon .el-icon) {
  font-size: 1rem !important;
}

/* Compact display mode (connections panel more menu): single-line rows,
   no subtitle, tighter vertical padding. :deep() reaches the items
   rendered by GroupTreeItem. */
.connection-list.compact :deep(.conn-meta) {
  display: none;
}

.connection-list.compact :deep(.connection-item) {
  padding-top: 0.25rem;
  padding-bottom: 0.25rem;
  /* Match the .group-header height exactly (22px icon chip + 4px×2 padding
     = 30px, same as the header's 14px folder icon + 8px×2). The 1.5rem hover
     buttons would inflate a single-line row when shown and shrink it when
     the "显示浮动按钮" toggle hides them — compact mode pins the row and
     shrinks the buttons to the 20px icon chip, so both states keep equal
     heights. */
  min-height: 1.875rem;
}
.connection-list.compact :deep(.conn-fav-btn),
.connection-list.compact :deep(.conn-more-btn) {
  height: 1.25rem;
}

/* ── Group header ── */
.group-header {
  display: flex;
  align-items: center;
  /* Same icon→text spacing as connection rows (0.375rem); the folder's
     -0.125rem margin pulls it back toward the chevron. Left edge sits tighter
     to the sidebar than the rows' right padding (see .connection-list). */
  gap: 0.375rem;
  padding: 0.5rem;
  padding-left: 0.25rem;
  user-select: none;
  border-radius: var(--radius-sm);
  transition: background 0.12s ease;
  font-family: var(--font-ui);
  /* Same size as the connection rows below. */
  font-size: 0.75rem;
  color: var(--text-primary);
}

.group-header:hover {
  background: var(--bg-hover);
}
/* Keyboard focus (issue #1717 #3/#4): the header is a navigation target like
   a connection row; the accent-subtle wash matches a row's active state but
   keeps the folder/name colors untouched. */
.group-header.focused {
  background: var(--accent-subtle);
}
.group-header.focused .group-name {
  /* Same accent text as a selected connection row. */
  color: var(--accent);
}
/* Selected ring only in background-image mode: the translucent wash reads
   faintly over the wallpaper, so the frame carries the selection there;
   normal mode keeps the plain wash. */
.app-container.has-bg .group-header.focused {
  box-shadow: inset 0 0 0 1px var(--accent);
}

/* Chevron column fits the 0.875rem glyph exactly; the folder's -0.125rem
   margin keeps ~4px from the chevron (see GroupTreeItem). */
.group-arrow {
  display: inline-flex;
  align-items: center;
  width: 0.875rem;
  color: var(--text-disabled);
}
.group-arrow-icon {
  display: block;
}

.group-name {
  font-weight: 600;
  /* Tight line box so the text optical center matches the folder icon (see
     GroupTreeItem for the rationale). */
  line-height: 1;
}
.group-folder {
  display: inline-flex;
  align-items: center;
  color: var(--warning);
  flex-shrink: 0;
  margin-left: -0.125rem;
}
.sb-icon-btn.on {
  color: var(--accent);
  background: var(--accent-subtle);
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

.group-header.drag-over {
  background: var(--accent-subtle);
  box-shadow: inset 0 0 0 1px var(--accent);
}

/* ── Connection item ── */
.connection-item {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.375rem 0.375rem;
  border-radius: var(--radius-sm);
  transition: all 0.12s ease;
  margin-bottom: 0.125rem;
  user-select: none;
  position: relative;
}

.connection-item.drop-before::before,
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
.connection-item.drop-before::before { top: -1px; }
.connection-item.drop-after::after { bottom: -1px; }

.connection-item.indented {
  /* Glyph column aligns with the folder-icon column one level deeper
     (38px); the 1.25rem chip centers the 0.875rem glyph, so padding is
     38 - 3 = 35px. */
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

/* Open session → the icon's chip lights up with the row's hover background;
   the glyph is set inline in the template (accent) — an inline --conn-color
   would beat any rule here. */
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
/* Inside the favorites group: hover reveals the star already lit */
.conn-fav-btn.lit,
.conn-fav-btn.lit:hover {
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

.empty-state {
  padding: 2rem 1rem;
  text-align: center;
  font-size: 0.75rem;
  color: var(--text-disabled);
  font-family: var(--font-ui);
}

.virtual-new-conn .virtual-name {
  color: var(--accent);
}

.filter-trigger {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--text-muted);
  transition: color 0.12s ease;
  padding: 0.125rem;
  border-radius: var(--radius-sm);
}

.filter-trigger:hover {
  color: var(--text-primary);
  background: var(--bg-hover);
}

.filter-trigger.active {
  color: var(--accent);
}

.filter-trigger.active:hover {
  color: var(--accent);
  background: var(--accent-subtle);
}

/* ── Personalization panel ── */
.personalization-panel {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 1rem;
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.persist-section-title {
  font-size: 0.75rem;
  font-weight: 600;
  font-family: var(--font-ui);
  color: var(--text-secondary);
  padding: 0 0 0.25rem 0;
  margin-bottom: -0.25rem;
}

.persist-section {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
}

.persist-label {
  font-size: 0.6875rem;
  font-family: var(--font-ui);
  color: var(--text-muted);
  padding-left: 0.125rem;
}

.persist-section .el-select,
.persist-section .el-input-number {
  width: 100%;
}

.theme-select-row {
  display: flex;
  align-items: center;
  gap: 0.25rem;
}

.theme-select-row .el-select {
  flex: 1;
  min-width: 0;
}

.tree-option {
  padding: 0.375rem 0.75rem;
  font-size: 0.8125rem;
  border-radius: var(--radius-sm);
}
.tree-option:hover {
  background: var(--bg-hover);
}
.tree-option.active {
  color: var(--accent);
  background: var(--accent-subtle);
}
</style>

<style>
.theme-select-popper .el-select-group__title {
  font-size: 0.625rem;
  color: var(--text-disabled);
  text-align: center;
  padding: 0.375rem 0.75rem 0.125rem;
  display: flex;
  align-items: center;
  gap: 0.5rem;
}
.theme-select-popper .el-select-group__title::before,
.theme-select-popper .el-select-group__title::after {
  content: '';
  flex: 1;
  height: 1px;
  background: var(--border-subtle);
}
</style>

<!-- Teleported to <body>, so the hover tooltip can't be scoped. -->
<style>
.conn-hover-tip {
  position: fixed;
  z-index: 100000;
  max-width: 21rem;
  padding: 0.5rem 0.625rem;
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-md);
  pointer-events: none;
  font-family: var(--font-ui);
  font-size: 0.6875rem;
  color: var(--text-primary);
}
.conn-hover-tip .tip-name {
  font-weight: 600;
  font-size: 0.75rem;
  margin-bottom: 0.25rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.conn-hover-tip .tip-line {
  display: flex;
  gap: 0.5rem;
  align-items: baseline;
  margin-top: 0.125rem;
  min-width: 0;
}
.conn-hover-tip .tip-label {
  color: var(--text-disabled);
  flex-shrink: 0;
}
.conn-hover-tip .tip-value {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-secondary);
}
</style>
