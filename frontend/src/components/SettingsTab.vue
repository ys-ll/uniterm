<template>
  <div class="settings-tab" ref="settingsTabRef" :class="{ narrow: isNarrow }">
    <div class="settings-sidebar" :class="{ collapsed: sidebarCollapsed, 'no-anim': !sidebarAnimReady }" @scroll.passive="rememberScroll">
      <button
        class="sidebar-collapse-btn"
        :title="t('settings.toggleSidebar')"
        @click="sidebarCollapsed = !sidebarCollapsed"
      >
        <el-icon><component :is="sidebarCollapsed ? ChevronRight : ChevronLeft" /></el-icon>
      </button>
      <div v-for="group in categoryGroups" :key="group.key" class="settings-nav-group">
        <div v-if="group.title && !sidebarCollapsed" class="settings-nav-group-title">{{ group.title }}</div>
        <div
          v-for="cat in group.items"
          :key="cat.key"
          class="settings-category"
          :class="{ active: settingsStore.activeCategory === cat.key }"
          @click="settingsStore.activeCategory = cat.key"
        >
          <el-icon class="category-icon"><component :is="cat.icon" /></el-icon>
          <span v-if="!sidebarCollapsed" class="category-label">{{ cat.label }}</span>
        </div>
      </div>
    </div>

    <div ref="settingsPanelRef" class="settings-panel" @scroll.passive="rememberScroll">
      <!-- 基础设置 -->
      <div v-if="settingsStore.activeCategory === 'basic'" class="settings-section">
        <h2 class="section-title">{{ t('settings.appearance') }}</h2>
        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.theme') }}</div>
              <div class="setting-desc">{{ t('settings.themeDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="settingsStore.settings.theme" @change="settingsStore.save()">
                <template #prefix>
                  <Monitor v-if="settingsStore.settings.theme === 'system'" :size="14" />
                  <Moon v-else-if="settingsStore.settings.theme === 'dark'" :size="14" />
                  <Sun v-else :size="14" />
                </template>
                <el-option :label="t('settings.themeSystem')" value="system">
                  <span class="select-option"><el-icon><Monitor /></el-icon>{{ t('settings.themeSystem') }}</span>
                </el-option>
                <el-option :label="t('settings.themeDark')" value="dark">
                  <span class="select-option"><el-icon><Moon /></el-icon>{{ t('settings.themeDark') }}</span>
                </el-option>
                <el-option :label="t('settings.themeLight')" value="light">
                  <span class="select-option"><el-icon><Sun /></el-icon>{{ t('settings.themeLight') }}</span>
                </el-option>
              </el-select>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.themeColor') }}</div>
              <div class="setting-desc">{{ t('settings.themeColorDesc') }}</div>
            </div>
            <div class="setting-control">
              <div class="theme-color-control">
                <div class="theme-swatches">
                  <button
                    v-for="preset in THEME_COLOR_PRESETS"
                    :key="preset.id"
                    type="button"
                    class="theme-swatch"
                    :class="{ active: settingsStore.settings.themeColorPreset === preset.id, default: preset.id === 'default' }"
                    :title="t(preset.labelKey)"
                    :aria-label="t(preset.labelKey)"
                    :style="preset.id === 'default' ? undefined : { background: themeSwatchColor(preset.id) }"
                    @click="selectThemeColor(preset.id)"
                  ></button>
                </div>
                <div class="theme-custom-row">
                  <span class="theme-color-name">{{ t(activeThemeColorPresetLabelKey) }}</span>
                  <input
                    class="hue-range"
                    type="range"
                    min="0"
                    max="359"
                    step="1"
                    :value="customThemeHue"
                    :title="t('settings.themeColorCustom')"
                    @input="onCustomHueInput"
                    @change="onCustomHueChange"
                  />
                  <span class="theme-custom-dot" :style="{ background: settingsStore.settings.themeCustomColor }"></span>
                </div>
              </div>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.language') }}</div>
              <div class="setting-desc">{{ t('settings.languageDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select :model-value="settingsStore.settings.language" @change="settingsStore.updateLanguage">
                <template #prefix>
                  <Monitor v-if="settingsStore.settings.language === 'system'" :size="14" />
                  <LanguageGlyph v-else :lang="settingsStore.settings.language" :size="16" />
                </template>
                <el-option :label="t('settings.langSystem')" value="system">
                  <span class="select-option"><el-icon><Monitor /></el-icon>{{ t('settings.langSystem') }}</span>
                </el-option>
                <el-option
                  v-for="lang in LANGUAGE_OPTIONS"
                  :key="lang.value"
                  :label="lang.native"
                  :value="lang.value"
                >
                  <span class="select-option"><LanguageGlyph :lang="lang.value" :size="16" />{{ lang.native }}</span>
                </el-option>
              </el-select>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.uiFontSize') }}</div>
              <div class="setting-desc">{{ t('settings.uiFontSizeDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-input-number
                v-model="settingsStore.settings.uiFontSize"
                :min="10"
                :max="18"
                :step="1"
                controls-position="right"
                @change="settingsStore.save()"
              />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.uiControlRadius') }}</div>
              <div class="setting-desc">{{ t('settings.uiControlRadiusDesc') }}</div>
            </div>
            <div class="setting-control">
              <div class="radius-slider">
                <el-slider
                  v-model="settingsStore.settings.uiControlRadius"
                  :min="0"
                  :max="12"
                  :step="2"
                  @change="settingsStore.save()"
                />
                <span class="radius-value">{{ settingsStore.settings.uiControlRadius }}</span>
              </div>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.uiPanelRadius') }}</div>
              <div class="setting-desc">{{ t('settings.uiPanelRadiusDesc') }}</div>
            </div>
            <div class="setting-control">
              <div class="radius-slider">
                <el-slider
                  v-model="settingsStore.settings.uiPanelRadius"
                  :min="0"
                  :max="12"
                  :step="2"
                  @change="settingsStore.save()"
                />
                <span class="radius-value">{{ settingsStore.settings.uiPanelRadius }}</span>
              </div>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.uiFontFamily') }}</div>
              <div class="setting-desc">{{ t('settings.uiFontFamilyDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select filterable v-model="settingsStore.settings.uiFontFamily" @change="settingsStore.save()">
                <el-option value="" :label="t('settings.uiFontDefault')" />
                <el-option
                  v-for="f in uiFontOptions"
                  :key="f"
                  :label="f"
                  :value="f"
                  :style="{ fontFamily: uiFontPreview(f) }"
                />
              </el-select>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.uiFontFallback') }}</div>
              <div class="setting-desc">{{ t('settings.uiFontFallbackDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select filterable v-model="settingsStore.settings.uiFallbackFont" @change="settingsStore.save()">
                <el-option value="" :label="t('settings.fontNone')" />
                <el-option
                  v-for="f in uiFontOptions"
                  :key="f"
                  :label="f"
                  :value="f"
                  :style="{ fontFamily: uiFontPreview(f) }"
                />
              </el-select>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.uiMonoFontFamily') }}</div>
              <div class="setting-desc">{{ t('settings.uiMonoFontDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select filterable v-model="settingsStore.settings.uiMonoFontFamily" @change="settingsStore.save()">
                <el-option value="" :label="t('settings.uiFontDefault')" />
                <el-option
                  v-for="f in uiMonoFontOptions"
                  :key="f"
                  :label="f"
                  :value="f"
                  :style="{ fontFamily: uiFontPreview(f) }"
                />
              </el-select>
            </div>
          </div>

          <!-- No OS window title bar on mobile; a browser has no OS window either -->
          <div v-if="!isMobile && !webServerMode" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.systemTitleBar') }}</div>
              <div class="setting-desc">{{ t('settings.systemTitleBarDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch
                :model-value="localStateStore.state.systemTitleBar"
                @update:model-value="(v: boolean) => onToggleSystemTitleBar(v)"
              />
            </div>
          </div>
        </div>

        <h2 class="section-title">{{ t('settings.backgroundSection') }}</h2>
        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.bgEnable') }}</div>
              <div class="setting-desc">{{ t('settings.bgEnableDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch
                :model-value="localStateStore.state.backgroundEnabled"
                @update:model-value="(v: boolean) => localStateStore.update({ backgroundEnabled: v })"
              />
            </div>
          </div>

          <template v-if="localStateStore.state.backgroundEnabled">
            <div class="setting-card">
              <div class="setting-info">
                <div class="setting-title">{{ t('settings.bgImage') }}</div>
              </div>
              <div class="setting-control">
                <div class="bg-image-row">
                  <div
                    v-if="bgPreview"
                    class="bg-thumb"
                    :style="{ backgroundImage: `url('${bgPreview}')` }"
                  ></div>
                  <el-button size="small" @click="chooseBackground">{{ t('settings.bgChoose') }}</el-button>
                  <el-button
                    v-if="localStateStore.state.backgroundImage"
                    size="small"
                    @click="clearBackground"
                  >{{ t('settings.bgClear') }}</el-button>
                </div>
              </div>
            </div>

            <div class="setting-card">
              <div class="setting-info">
                <div class="setting-title">{{ t('settings.bgOpacity') }}</div>
              </div>
              <div class="setting-control">
                <el-slider
                  :model-value="localStateStore.state.backgroundOpacity"
                  :min="0" :max="100"
                  @update:model-value="(v: number) => localStateStore.update({ backgroundOpacity: v as number })"
                />
              </div>
            </div>

            <div class="setting-card">
              <div class="setting-info">
                <div class="setting-title">{{ t('settings.bgBlur') }}</div>
              </div>
              <div class="setting-control">
                <el-slider
                  :model-value="localStateStore.state.backgroundBlur"
                  :min="0" :max="20"
                  @update:model-value="(v: number) => localStateStore.update({ backgroundBlur: v as number })"
                />
              </div>
            </div>

            <div class="setting-card">
              <div class="setting-info">
                <div class="setting-title">{{ t('settings.bgFit') }}</div>
              </div>
              <div class="setting-control">
                <el-select
                  :model-value="localStateStore.state.backgroundFit"
                  @update:model-value="(v: string) => localStateStore.update({ backgroundFit: v })"
                >
                  <el-option :label="t('settings.bgFitCover')" value="cover" />
                  <el-option :label="t('settings.bgFitContain')" value="contain" />
                  <el-option :label="t('settings.bgFitCenter')" value="center" />
                  <el-option :label="t('settings.bgFitTile')" value="tile" />
                </el-select>
              </div>
            </div>
          </template>
        </div>

        <h2 class="section-title">{{ t('settings.tabsSection') }}</h2>
        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.tabCloseButton') }}</div>
              <div class="setting-desc">{{ t('settings.tabCloseButtonDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="settingsStore.settings.tabCloseButton" @change="settingsStore.save()">
                <el-option :label="t('settings.tabCloseButtonLeft')" value="left" />
                <el-option :label="t('settings.tabCloseButtonRight')" value="right" />
              </el-select>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.closeTabPrompt') }}</div>
            </div>
            <div class="setting-control">
              <el-switch v-model="settingsStore.settings.closeTabPrompt" @change="settingsStore.save()" />
            </div>
          </div>

          <!-- Mobile apps don't "quit" (back button = background); a browser has no app window either -->
          <div v-if="!isMobile && !webServerMode" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.closeAppPrompt') }}</div>
            </div>
            <div class="setting-control">
              <el-switch v-model="settingsStore.settings.closeAppPrompt" @change="settingsStore.save()" />
            </div>
          </div>

          <!-- Tab shortcut badges are already suppressed on mobile -->
          <div v-if="!isMobile" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.showTabShortcutHints') }}</div>
              <div class="setting-desc">{{ t('settings.showTabShortcutHintsDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch v-model="settingsStore.settings.showTabShortcutHints" @change="settingsStore.save()" />
            </div>
          </div>

          <!-- Tab bar "+" default action (issue #1043): start page or local
               terminal. Also applies to the new-tab keyboard shortcut. -->
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.newTabAction') }}</div>
              <div class="setting-desc">{{ t('settings.newTabActionDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="settingsStore.settings.newTabAction" @change="settingsStore.save()">
                <el-option :label="t('settings.newTabActionStartPage')" value="startPage" />
                <el-option :label="t('settings.newTabActionLocalTerminal')" value="localTerminal" />
              </el-select>
            </div>
          </div>

          <!-- Reopen last session's tabs at startup (issue #937) -->
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.restoreTabsPrompt') }}</div>
              <div class="setting-desc">{{ t('settings.restoreTabsPromptDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch v-model="settingsStore.settings.restoreTabsPrompt" @change="settingsStore.save()" />
            </div>
          </div>
        </div>

        <h2 class="section-title">{{ t('settings.traySection') }}</h2>
        <div class="settings-group">

          <!-- System tray icon (macOS menu bar); no tray on mobile or in a browser -->
          <div v-if="!isMobile && !webServerMode" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.showTrayIcon') }}</div>
              <div class="setting-desc">{{ t('settings.showTrayIconDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch v-model="settingsStore.settings.showTrayIcon" @change="settingsStore.save()" />
            </div>
          </div>

          <!-- Minimize-to-tray: the minimize button hides the window to the
               tray (issue #1556); no tray on mobile or in a browser -->
          <div v-if="!isMobile && !webServerMode" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.minimizeToTray') }}</div>
              <div class="setting-desc">{{ t('settings.minimizeToTrayDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch v-model="settingsStore.settings.minimizeToTray" @change="settingsStore.save()" />
            </div>
          </div>

          <template v-if="platform === 'windows' && !webServerMode">
            <div class="setting-card">
              <div class="setting-info">
                <div class="setting-title">{{ t('settings.loginStartup') }}</div>
                <div class="setting-desc">{{ t('settings.loginStartupDesc') }}</div>
              </div>
              <div class="setting-control">
                <el-switch
                  :aria-label="t('settings.loginStartup')"
                  :model-value="loginStartup?.enabled ?? false"
                  :disabled="!loginStartup || loginStartupSaving"
                  @change="(value: boolean) => updateLoginStartup(value === true, loginStartup?.startInTray ?? false)"
                />
              </div>
            </div>
            <div class="setting-card">
              <div class="setting-info">
                <div class="setting-title">{{ t('settings.loginStartupInTray') }}</div>
                <div class="setting-desc">{{ t('settings.loginStartupInTrayDesc') }}</div>
              </div>
              <div class="setting-control">
                <el-switch
                  :aria-label="t('settings.loginStartupInTray')"
                  :model-value="loginStartup?.enabled ? (loginStartup?.startInTray ?? false) : false"
                  :disabled="!loginStartup?.enabled || loginStartupSaving"
                  @change="(value: boolean) => updateLoginStartup(true, value === true)"
                />
              </div>
            </div>
            <div class="setting-card">
              <div class="setting-info">
                <div class="setting-title">{{ t('settings.closeToTray') }}</div>
                <div class="setting-desc">{{ t('settings.closeToTrayDesc') }}</div>
              </div>
              <div class="setting-control">
                <el-switch
                  v-model="settingsStore.settings.closeToTray"
                  :aria-label="t('settings.closeToTray')"
                  @change="settingsStore.save()"
                />
              </div>
            </div>
          </template>
        </div>

      </div>

      <!-- 本地数据: where the configuration lives (data dir) and how it is
           protected (encryption mode, master password). Desktop-only tab — on
           mobile the data dir is OS-managed and keychain encryption is the
           only supported mode, so nothing is configurable. -->
      <div v-if="settingsStore.activeCategory === 'local-data'" class="settings-section">
        <h2 class="section-title">{{ t('settings.localData') }}</h2>
        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('config.dataDir') }}</div>
              <div class="setting-desc">{{ t('config.dataDirDesc') }}</div>
            </div>
            <div class="setting-control">
              <div class="config-value">{{ dataDirTypeLabel }}</div>
              <el-button size="small" @click="openDataDirChange">{{ t('config.changeDir') }}</el-button>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('config.encryption') }}</div>
              <div class="setting-desc">{{ t('config.encryptionDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="modeSelect" @change="onModeChange" popper-class="mode-select-popper" style="width: 100%">
                <el-option v-if="!credStore.status.mode" :label="t('config.notConfigured')" value="" disabled />
                <el-option :label="t('encrypt.keychain')" value="keychain">
                  <div class="mode-option">
                    <div class="mode-option-title">{{ t('encrypt.keychain') }}</div>
                    <div class="mode-option-desc">{{ t('config.switchKeychainHint') }}</div>
                  </div>
                </el-option>
                <el-option :label="t('encrypt.masterPassword')" value="master-password">
                  <div class="mode-option">
                    <div class="mode-option-title">{{ t('encrypt.masterPassword') }}</div>
                    <div class="mode-option-desc">{{ t('config.switchMasterHint') }}</div>
                  </div>
                </el-option>
              </el-select>
            </div>
          </div>

          <div v-if="credStore.status.mode === 'master-password'" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('config.masterPassword') }}</div>
              <div class="setting-desc">{{ t('config.changePasswordDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-button size="small" @click="openChangePassword">{{ t('config.changePassword') }}</el-button>
            </div>
          </div>
        </div>
      </div>

      <!-- 终端配置 -->
      <div v-if="settingsStore.activeCategory === 'terminal'" class="settings-section">
        <h2 class="section-title">{{ t('settings.appearance') }}</h2>

        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.colorScheme') }}</div>
              <div class="setting-desc">{{ t('settings.colorSchemeDesc') }}</div>
            </div>
            <div class="setting-control">
              <div class="theme-select-row">
                <el-select filterable v-model="settingsStore.settings.terminal.theme" @change="settingsStore.save()" popper-class="theme-select-popper">
                  <el-option :label="t('settings.followAppTheme')" :value="FOLLOW_APP_THEME" />
                  <el-option-group
                    v-for="group in terminalThemeGroups"
                    :key="group.label"
                    :label="group.label"
                  >
                    <el-option
                      v-for="th in group.options"
                      :key="th.value"
                      :label="th.label"
                      :value="th.value"
                    />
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
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.terminalContrast') }}</div>
              <div class="setting-desc">{{ t('settings.terminalContrastDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="settingsStore.settings.terminal.minimumContrast" @change="settingsStore.save()">
                <el-option :label="t('settings.contrastOff')" :value="1" />
                <el-option :label="t('settings.contrastStandard')" :value="4.5" />
                <el-option :label="t('settings.contrastHigh')" :value="7" />
              </el-select>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.fontPrimary') }}</div>
              <div class="setting-desc">{{ t('settings.fontDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select filterable v-model="settingsStore.settings.terminal.fontFamily" @change="settingsStore.save()">
                <template #header>
                  <div style="padding:0.25rem 0.75rem">
                    <el-checkbox v-model="firstMonoOnly" @click.stop>{{ t('settings.fontMonoOnly') }}</el-checkbox>
                  </div>
                </template>
                <el-option
                  v-for="f in fontOptions"
                  :key="f.value"
                  :label="f.label"
                  :value="f.value"
                  :style="{ fontFamily: formatFontFamily(f.value) }"
                />
              </el-select>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.fontFallback') }}</div>
              <div class="setting-desc">{{ t('settings.fontFallbackDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select filterable v-model="settingsStore.settings.terminal.fallbackFont" @change="settingsStore.save()">
                <template #header>
                  <div style="padding:0.25rem 0.75rem">
                    <el-checkbox v-model="secondMonoOnly" @click.stop>{{ t('settings.fontMonoOnly') }}</el-checkbox>
                  </div>
                </template>
                <el-option value="" :label="t('settings.fontNone')" />
                <el-option
                  v-for="f in secondFontOptions"
                  :key="f.value"
                  :label="f.label"
                  :value="f.value"
                  :style="{ fontFamily: formatFontFamily(f.value) }"
                />
              </el-select>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.fontWeight') }}</div>
              <div class="setting-desc">{{ t('settings.fontWeightDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="settingsStore.settings.terminal.fontWeight" @change="settingsStore.save()">
                <el-option
                  v-for="w in FONT_WEIGHT_OPTIONS"
                  :key="w.value"
                  :label="t(w.labelKey)"
                  :value="w.value"
                />
              </el-select>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.fontSize') }}</div>
              <div class="setting-desc">{{ t('settings.fontSizeDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-input-number
                v-model="settingsStore.settings.terminal.fontSize"
                :min="8"
                :max="32"
                controls-position="right"
                @change="settingsStore.save()"
              />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.cursorBlink') }}</div>
              <div class="setting-desc">{{ t('settings.cursorBlinkDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch :model-value="settingsStore.settings.terminal.cursorBlink ?? true" @update:model-value="(v: boolean) => { settingsStore.settings.terminal.cursorBlink = v; settingsStore.save() }" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.cursorStyle') }}</div>
              <div class="setting-desc">{{ t('settings.cursorStyleDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="settingsStore.settings.terminal.cursorStyle" @change="settingsStore.save()">
                <el-option v-for="opt in cursorStyleOptions" :key="opt.value" :label="t(opt.labelKey)" :value="opt.value" />
              </el-select>
            </div>
          </div>
        </div>

        <h2 class="section-title">{{ t('settings.displaySection') }}</h2>
        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.showLineNumbers') }}</div>
              <div class="setting-desc">{{ t('settings.showLineNumbersDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch :model-value="settingsStore.settings.terminal.showLineNumbers ?? false" @update:model-value="(v: boolean) => { settingsStore.settings.terminal.showLineNumbers = v; settingsStore.save() }" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.showTimestamps') }}</div>
              <div class="setting-desc">{{ t('settings.showTimestampsDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch :model-value="settingsStore.settings.terminal.showTimestamps ?? false" @update:model-value="(v: boolean) => { settingsStore.settings.terminal.showTimestamps = v; settingsStore.save() }" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.timestampFormat') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="settingsStore.settings.terminal.timestampFormat" @change="settingsStore.save()">
                <el-option v-for="opt in TIMESTAMP_FORMATS" :key="opt.value" :label="`${t(opt.labelKey)} (${opt.value})`" :value="opt.value" />
              </el-select>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.maxHistory') }}</div>
              <div class="setting-desc">{{ t('settings.maxHistoryDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-input-number
                v-model="settingsStore.settings.terminal.maxHistoryLines"
                :min="100"
                :max="500000"
                :step="100"
                controls-position="right"
                @change="settingsStore.save()"
              />
            </div>
          </div>
        </div>

        <h2 class="section-title">{{ t('settings.highlightSection') }}</h2>
        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.highlightEnable') }}</div>
              <div class="setting-desc">{{ t('settings.highlightDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch :model-value="settingsStore.settings.terminal.highlightEnabled ?? true" @update:model-value="(v: boolean) => { settingsStore.settings.terminal.highlightEnabled = v; settingsStore.save() }" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.highlightColors') }}</div>
              <div class="setting-desc">{{ t('settings.highlightColorsDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-button size="small" @click="highlightColorsDialogVisible = true">{{ t('settings.highlightColorsConfigure') }}</el-button>
            </div>
          </div>
        </div>

        <h2 class="section-title">{{ t('settings.interaction') }}</h2>
        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.selectionAction') }}</div>
              <div class="setting-desc">{{ t('settings.selectionActionDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="settingsStore.settings.terminal.selectionAction" @change="settingsStore.save()">
                <el-option :label="t('settings.selectionNone')" value="none" />
                <el-option :label="t('settings.selectionCopy')" value="copy" />
              </el-select>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.wordSeparator') }}</div>
              <div class="setting-desc">{{ t('settings.wordSeparatorDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-input
                v-model="settingsStore.settings.terminal.wordSeparator"
                :placeholder="defaultWordSeparator"
                clearable
                @change="settingsStore.save()"
              />
            </div>
          </div>

          <!-- No mouse buttons on touch screens -->
          <div v-if="!isMobile" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.rightClick') }}</div>
              <div class="setting-desc">{{ t('settings.rightClickDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="settingsStore.settings.terminal.rightClickAction" @change="settingsStore.save()">
                <el-option :label="t('settings.rightClickMenu')" value="menu" />
                <el-option :label="t('settings.rightClickPaste')" value="paste" />
                <el-option :label="t('settings.rightClickCopyOrPaste')" value="copyOrPaste" />
                <el-option :label="t('settings.selectionNone')" value="none" />
              </el-select>
            </div>
          </div>

          <div v-if="!isMobile" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.middleClick') }}</div>
              <div class="setting-desc">{{ t('settings.middleClickDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="settingsStore.settings.terminal.middleClickAction" @change="settingsStore.save()">
                <el-option :label="t('settings.rightClickPaste')" value="paste" />
                <el-option :label="t('settings.rightClickMenu')" value="menu" />
                <el-option :label="t('settings.selectionNone')" value="none" />
              </el-select>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.multilinePaste') }}</div>
              <div class="setting-desc">{{ t('settings.multilinePasteDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="settingsStore.settings.terminal.multilinePaste" @change="settingsStore.save()">
                <el-option :label="t('settings.multilinePasteConfirm')" value="confirm" />
                <el-option :label="t('settings.multilinePasteDirect')" value="direct" />
              </el-select>
            </div>
          </div>

          <div v-if="!isMobile" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.ctrlWheelZoom') }}</div>
              <div class="setting-desc">{{ t('settings.ctrlWheelZoomDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch :model-value="settingsStore.settings.terminal.ctrlWheelZoom ?? true" @update:model-value="(v: boolean) => { settingsStore.settings.terminal.ctrlWheelZoom = v; settingsStore.save() }" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.passwordPromptOffer') }}</div>
              <div class="setting-desc">{{ t('settings.passwordPromptOfferDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch :model-value="settingsStore.settings.terminal.passwordPromptOffer ?? true" @update:model-value="(v: boolean) => { settingsStore.settings.terminal.passwordPromptOffer = v; settingsStore.save() }" />
            </div>
          </div>

          <!-- What the shell's `clear` does: preserve history by scrolling
               into the scrollback, or a standard screen wipe (issue #1551) -->
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.clearToScrollback') }}</div>
              <div class="setting-desc">{{ t('settings.clearToScrollbackDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch :model-value="settingsStore.settings.terminal.clearToScrollback ?? true" @update:model-value="(v: boolean) => { settingsStore.settings.terminal.clearToScrollback = v; settingsStore.save() }" />
            </div>
          </div>
        </div>

        <!-- Completion-related options live under their own sub-heading so
             they read as one feature, not four scattered toggles. -->
        <h3 class="subsection-title">{{ t('settings.completionSection') }}</h3>

        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.smartCompletion') }}</div>
              <div class="setting-desc">{{ t('settings.smartCompletionDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch v-model="settingsStore.settings.terminal.smartCompletion" @change="settingsStore.save()" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.suggestionMinChars') }}</div>
              <div class="setting-desc">{{ t('settings.suggestionMinCharsDesc') }}</div>
            </div>
            <div class="setting-control">
              <!-- ?? 1: settings saved before this option existed have no value
                   for it; 1 keeps the pre-threshold behavior. -->
              <el-input-number :model-value="settingsStore.settings.terminal.suggestionMinChars ?? 1" :min="1" :max="20" :step="1" @update:model-value="(v: number | undefined) => { settingsStore.settings.terminal.suggestionMinChars = v ?? 1; settingsStore.save() }" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.suggestionShowBuiltin') }}</div>
              <div class="setting-desc">{{ t('settings.suggestionShowBuiltinDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch :model-value="settingsStore.settings.terminal.suggestionShowBuiltin ?? true" @update:model-value="(v: boolean) => { settingsStore.settings.terminal.suggestionShowBuiltin = v; settingsStore.save() }" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.suggestionShowHistory') }}</div>
              <div class="setting-desc">{{ t('settings.suggestionShowHistoryDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch :model-value="settingsStore.settings.terminal.suggestionShowHistory ?? true" @update:model-value="(v: boolean) => { settingsStore.settings.terminal.suggestionShowHistory = v; settingsStore.save() }" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.suggestionShowQuickCommand') }}</div>
              <div class="setting-desc">{{ t('settings.suggestionShowQuickCommandDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch :model-value="settingsStore.settings.terminal.suggestionShowQuickCommand ?? true" @update:model-value="(v: boolean) => { settingsStore.settings.terminal.suggestionShowQuickCommand = v; settingsStore.save() }" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.aiTranscription') }}</div>
              <div class="setting-desc">{{ t('settings.aiTranscriptionDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch :model-value="settingsStore.settings.terminal.aiTranscription ?? true" @update:model-value="(v: boolean) => { settingsStore.settings.terminal.aiTranscription = v; settingsStore.save() }" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.inlineHint') }}</div>
              <div class="setting-desc">{{ t('settings.inlineHintDesc') }}</div>
            </div>
            <div class="setting-control">
              <!-- ?? true: settings saved before this option existed have no
                   value for it, and the hint was always on back then. -->
              <el-switch :model-value="settingsStore.settings.terminal.inlineHint ?? true" @update:model-value="(v: boolean) => { settingsStore.settings.terminal.inlineHint = v; settingsStore.save() }" />
            </div>
          </div>

        </div>

        <template v-if="supportsLocalTerminal() || (!isMobile && !webServerMode)">
          <h3 class="subsection-title">{{ t('settings.localTerminalSection') }}</h3>
          <div class="settings-group">
            <!-- Android shares the local-shell settings with desktop platforms. -->
            <div v-if="supportsLocalTerminal()" class="setting-card">
              <div class="setting-info">
                <div class="setting-title">{{ t('settings.defaultLocalShell') }}</div>
                <div class="setting-desc">{{ t('settings.defaultLocalShellDesc') }}</div>
              </div>
              <div class="setting-control">
                <el-select v-model="settingsStore.settings.defaultLocalShell" @change="settingsStore.save()">
                  <el-option
                    v-for="sh in settingsStore.availableShells"
                    :key="sh"
                    :label="getShellLabel(sh)"
                    :value="sh"
                  />
                </el-select>
              </div>
            </div>

            <div v-if="!isMobile && !webServerMode" class="setting-card">
              <div class="setting-info">
                <div class="setting-title">{{ t('settings.gitBashPath') }}</div>
                <div class="setting-desc">{{ t('settings.gitBashPathDesc') }}</div>
              </div>
              <div class="setting-control">
                <el-input
                  v-model="settingsStore.settings.gitBashPath"
                  clearable
                  placeholder="C:\Users\you\scoop\apps\git\current"
                  @change="onGitBashPathChange"
                />
              </div>
            </div>
          </div>
        </template>

        <template v-if="!isMobile && !webServerMode">
          <h3 class="subsection-title">{{ t('settings.sessionLogSection') }}</h3>
          <div class="settings-group">
            <div class="setting-card">
              <div class="setting-info">
                <div class="setting-title">{{ t('settings.sessionLogAutoStart') }}</div>
                <div class="setting-desc">{{ t('settings.sessionLogAutoStartDesc') }}</div>
              </div>
              <div class="setting-control">
                <el-switch
                  v-model="settingsStore.settings.terminal.sessionLogAutoStart"
                  @change="settingsStore.save()"
                />
              </div>
            </div>

            <div class="setting-card">
              <div class="setting-info">
                <div class="setting-title">{{ t('settings.sessionLogTimestamps') }}</div>
                <div class="setting-desc">{{ t('settings.sessionLogTimestampsDesc') }}</div>
              </div>
              <div class="setting-control">
                <el-switch
                  v-model="settingsStore.settings.terminal.sessionLogTimestamps"
                  @change="settingsStore.save()"
                />
              </div>
            </div>

            <div class="setting-card">
              <div class="setting-info">
                <div class="setting-title">{{ t('settings.sessionLogDir') }}</div>
                <div class="setting-desc">{{ t('settings.sessionLogDirDesc', { path: defaultLogDir }) }}</div>
              </div>
              <div class="setting-control">
                <el-input
                  v-model="settingsStore.settings.terminal.sessionLogDir"
                  :placeholder="defaultLogDir"
                  class="dir-input"
                  @change="settingsStore.save()"
                  clearable
                >
                  <template #append>
                    <el-tooltip v-if="!webServerMode" :content="t('settings.browse')" placement="top">
                      <el-button :aria-label="t('settings.browse')" @click="pickLogDir">
                        <el-icon size="1rem"><FolderOpen /></el-icon>
                      </el-button>
                    </el-tooltip>
                  </template>
                </el-input>
              </div>
            </div>

            <!-- Session logs go to the app-private dir on mobile; the filename
                 pattern is not user-serviceable there -->
            <div class="setting-card">
              <div class="setting-info">
                <div class="setting-title">{{ t('settings.sessionLogFilename') }}</div>
                <div class="setting-desc">{{ t('settings.sessionLogFilenameDesc') }}</div>
              </div>
              <div class="setting-control">
                <el-input
                  v-model="settingsStore.settings.terminal.sessionLogFilename"
                  placeholder="%S_%H_%Y%M%D_%h%m.log"
                  @change="settingsStore.save()"
                  clearable
                />
              </div>
            </div>
          </div>
        </template>

        <h2 class="section-title">{{ t('settings.fileTransferSection') }}</h2>
        <div class="settings-group">
          <div v-if="!webServerMode" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.zmodemIdleTimeoutSec') }}</div>
              <div class="setting-desc">{{ t('settings.zmodemIdleTimeoutSecDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-input-number
                v-model="settingsStore.settings.terminal.zmodemIdleTimeoutSec"
                :min="5"
                :max="600"
                :step="5"
                controls-position="right"
                @change="settingsStore.save()"
              />
            </div>
          </div>

          <!-- Local dirs are not user-selectable under mobile scoped storage -->
          <div v-if="!isMobile && !webServerMode" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.zmodemDownloadDir') }}</div>
              <div class="setting-desc">{{ t('settings.zmodemDownloadDirDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-input
                v-model="settingsStore.settings.terminal.zmodemDownloadDir"
                :placeholder="t('settings.zmodemDownloadDirPlaceholder')"
                class="dir-input"
                @change="settingsStore.save()"
                clearable
              >
                <template #append>
                  <el-tooltip v-if="!webServerMode" :content="t('settings.browse')" placement="top">
                    <el-button :aria-label="t('settings.browse')" @click="pickZmodemDownloadDir">
                      <el-icon size="1rem"><FolderOpen /></el-icon>
                    </el-button>
                  </el-tooltip>
                </template>
              </el-input>
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.followTerminalPath') }}</div>
              <div class="setting-desc">{{ t('settings.followTerminalPathDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch :model-value="settingsStore.settings.terminal.followTerminalPath ?? false" @update:model-value="(v: boolean) => { settingsStore.settings.terminal.followTerminalPath = v; settingsStore.save() }" />
            </div>
          </div>

          <div v-if="!isMobile && !webServerMode" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.sftpDownloadDir') }}</div>
              <div class="setting-desc">{{ t('settings.sftpDownloadDirDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-input
                v-model="settingsStore.settings.terminal.sftpDownloadDir"
                :placeholder="t('settings.sftpDownloadDirPlaceholder')"
                class="dir-input"
                @change="settingsStore.save()"
                clearable
              >
                <template #append>
                  <el-tooltip v-if="!webServerMode" :content="t('settings.browse')" placement="top">
                    <el-button :aria-label="t('settings.browse')" @click="pickSftpDownloadDir">
                      <el-icon :size="16"><FolderOpen /></el-icon>
                    </el-button>
                  </el-tooltip>
                </template>
              </el-input>
            </div>
          </div>

          <!-- No local CLI editors on mobile; a browser has no local editors either -->
          <div v-if="!isMobile && !webServerMode" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.externalEditor') }}</div>
              <div class="setting-desc">{{ t('settings.externalEditorDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select
                :model-value="localStateStore.state.externalEditor"
                class="editor-select"
                filterable
                allow-create
                default-first-option
                clearable
                placeholder='code -w'
                @update:model-value="(v: string) => localStateStore.update({ externalEditor: v as string })"
              >
                <el-option
                  v-for="p in detectedEditors"
                  :key="p.value"
                  :label="p.label"
                  :value="p.value"
                />
              </el-select>
            </div>
          </div>
        </div>
      </div>

      <!-- Skills -->
      <div v-if="settingsStore.activeCategory === 'skills'" class="settings-section">
        <h2 class="section-title">{{ t('settings.skills') }}</h2>
        <p class="section-desc">{{ t('settings.skillsDesc') }}</p>
        <SkillsManager />
      </div>

      <!-- Commands -->
      <div v-if="settingsStore.activeCategory === 'commands'" class="settings-section">
        <h2 class="section-title">{{ t('settings.commands') }}</h2>
        <p class="section-desc">{{ t('settings.commandsDesc') }}</p>
        <CommandsManager />
      </div>

      <!-- Sync settings -->
      <div v-if="settingsStore.activeCategory === 'sync'" class="settings-section sync-settings">
        <h2 class="section-title">{{ t('settings.sync') }}</h2>
        <p class="section-desc">{{ t('settings.syncDesc') }}</p>

        <!-- Empty state: no repo configured -->
        <div v-if="!isSyncConfigured" class="sync-card">
          <div class="sync-card-header">{{ t('settings.syncRepoCard') }}</div>
          <div class="sync-card-body empty-state">
            <p class="empty-text">{{ t('settings.syncEmptyDesc') }}</p>
            <el-button type="primary" @click="syncStore.showAddRepo = true">
              {{ t('settings.syncAddRepo') }}
            </el-button>
          </div>
        </div>

        <!-- Configured state -->
        <template v-else>
          <!-- Repo config card -->
          <div class="sync-card">
            <div class="sync-card-header">
              <span>{{ t('settings.syncRepoCard') }}</span>
              <el-button text @click="openEditRepo">{{ t('settings.syncEdit') }}</el-button>
            </div>
            <div class="sync-card-body">
              <div class="repo-info">
                <div class="repo-info-row">
                  <span class="repo-label">{{ syncStore.config.backend !== 'git' ? t('addRepo.serverUrl') : t('settings.syncRepoUrl') }}</span>
                  <span class="repo-value">{{ syncStore.config.backend !== 'git' ? syncStore.config.remote?.server : syncStore.config.repoUrl }}</span>
                </div>
                <div class="repo-info-row">
                  <span class="repo-label">{{ t('settings.syncUsername') }}</span>
                  <span class="repo-value">{{ syncStore.config.backend !== 'git' ? syncStore.config.remote?.user : syncStore.config.username }}</span>
                </div>
              </div>
              <div class="repo-actions">
                <el-button @click="syncStore.showChangePassword = true">{{ t('settings.syncChangePassword') }}</el-button>
                <el-button @click="syncStore.showDeleteRepo = true">{{ t('settings.syncDeleteRepo') }}</el-button>
              </div>
            </div>
          </div>

          <!-- Sync card -->
          <div class="sync-card">
            <div class="sync-card-header">{{ t('settings.syncSyncCard') }}</div>
            <div class="sync-card-body">
              <div class="sync-status">
                <div class="sync-status-row">
                  <span class="sync-label">{{ t('settings.syncLastSync') }}</span>
                  <span class="sync-value">{{ syncStore.formatSyncTime() }}</span>
                  <span v-if="syncStore.config.lastSyncStatus === 'success'" class="sync-tag success">{{ t('settings.syncStatusSuccess') }}</span>
                  <span v-else-if="syncStore.config.lastSyncStatus === 'failed'" class="sync-tag failed">{{ t('settings.syncStatusFailed') }}</span>
                </div>
                <div v-if="syncStore.config.lastSyncStatus === 'failed' && syncStore.config.lastSyncError" class="sync-status-row sync-error">
                  <span class="sync-label">{{ t('settings.syncReason') }}</span>
                  <span class="sync-value error-text">{{ syncStore.config.lastSyncError }}</span>
                </div>
              </div>
              <div class="sync-actions-row">
                <el-button
                  type="primary"
                  :loading="syncStore.syncing"
                  @click="handleSyncNow"
                >
                  {{ t('settings.syncNow') }}
                </el-button>
              </div>
              <div class="sync-auto-row">
                <span class="sync-auto-label">{{ t('settings.syncAuto') }}</span>
                <span class="sync-auto-desc">{{ t('settings.syncAutoDesc') }}</span>
                <el-switch v-model="syncStore.config.autoSync" @change="handleAutoSyncToggle" />
              </div>
              <div class="sync-scope-row">
                <div class="sync-scope-header">
                  <span class="sync-auto-label">{{ t('settings.syncScope') }}</span>
                  <span class="scope-hint">{{ t('settings.syncScopeHint') }}</span>
                </div>
                <el-checkbox-group
                  v-model="syncScopeModel"
                  :disabled="syncStore.syncing"
                  @change="handleScopeChange"
                >
                  <el-checkbox v-for="item in SYNC_FILE_ITEMS" :key="item.file" :value="item.file">
                    {{ t(item.label) }}
                  </el-checkbox>
                </el-checkbox-group>
              </div>
            </div>
          </div>
        </template>
      </div>

      <!-- 密钥库 -->
      <div v-if="settingsStore.activeCategory === 'identities'" class="settings-section">
        <h2 class="section-title">{{ t('settings.identities') }}</h2>
        <p class="section-desc">{{ t('settings.identitiesDesc') }}</p>
        <el-button type="primary" @click="openIdentityDialog()">{{ t('settings.addIdentity') }}</el-button>
        <el-table :data="identityStore.identities" size="small" style="margin-top: 0.75rem">
          <el-table-column prop="name" :label="t('conn.name')" />
          <el-table-column prop="username" :label="t('conn.user')" />
          <el-table-column :label="t('conn.authType')">
            <template #default="{ row }">{{ row.authType === 'password' ? t('conn.password') : row.authType === 'keyText' ? t('conn.keyText') : t('conn.keyPath') }}</template>
          </el-table-column>
          <el-table-column :label="t('common.actions')" :width="uiPx(160)">
            <template #default="{ row }">
              <div class="settings-row-actions">
                <el-button size="small" @click="openIdentityDialog(row)">{{ t('common.edit') }}</el-button>
                <el-button size="small" type="danger" @click="removeIdentity(row)">{{ t('common.delete') }}</el-button>
              </div>
            </template>
          </el-table-column>
        </el-table>
        <IdentityEditDialog v-model:visible="identityDialogVisible" :identity="editingIdentity" @saved="identityStore.load()" />
      </div>

      <!-- 代理 -->
      <div v-if="settingsStore.activeCategory === 'proxies'" class="settings-section">
        <h2 class="section-title">{{ t('settings.proxies') }}</h2>
        <p class="section-desc">{{ t('settings.proxiesDesc') }}</p>
        <el-button type="primary" @click="openProxyDialog()">{{ t('settings.addProxy') }}</el-button>
        <el-table :data="proxyStore.proxies" size="small" style="margin-top: 0.75rem">
          <el-table-column prop="name" :label="t('conn.name')" />
          <el-table-column prop="kind" :label="t('conn.proxyType')" :width="uiPx(100)" />
          <el-table-column :label="t('settings.proxyHost')">
            <template #default="{ row }">{{ row.host }}:{{ row.port }}</template>
          </el-table-column>
          <el-table-column :label="t('settings.enabled')" :width="uiPx(80)">
            <template #default="{ row }">
              <el-switch
                :model-value="row.enabled !== false"
                size="small"
                @change="(v: boolean) => toggleProxy(row, v)"
              />
            </template>
          </el-table-column>
          <el-table-column :label="t('common.actions')" :width="uiPx(160)">
            <template #default="{ row }">
              <div class="settings-row-actions">
                <el-button size="small" @click="openProxyDialog(row)">{{ t('common.edit') }}</el-button>
                <el-button size="small" type="danger" @click="removeProxy(row)">{{ t('common.delete') }}</el-button>
              </div>
            </template>
          </el-table-column>
        </el-table>
        <ProxyEditDialog v-model:visible="proxyDialogVisible" :proxy="editingProxy" @saved="proxyStore.load()" />
      </div>

      <!-- 数据库插件 -->
      <div v-if="settingsStore.activeCategory === 'jdbc-plugins' && !webServerMode" class="settings-section">
        <h2 class="section-title">{{ t('settings.jdbcPlugins') }}</h2>
        <p class="section-desc">{{ t('settings.jdbcPluginsDesc') }}</p>
        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.jdbcJavaRuntime') }}</div>
              <div class="setting-desc">
                {{ jdbcEnv.found
                  ? t('settings.jdbcJavaFound', { version: jdbcEnv.version || '', path: jdbcEnv.path || '' })
                  : t('settings.jdbcJavaMissing') }}
              </div>
            </div>
            <div class="setting-control action-control">
              <el-button size="small" @click="openJdbcPluginDir">{{ t('settings.jdbcOpenDir') }}</el-button>
              <el-button size="small" @click="loadJdbcPage">{{ t('settings.jdbcReload') }}</el-button>
            </div>
          </div>
        </div>
        <el-button type="primary" style="margin-top: 0.75rem" @click="openJdbcDialog()">{{ t('settings.jdbcAddPlugin') }}</el-button>
        <el-table :data="jdbcPlugins" size="small" style="margin-top: 0.75rem">
          <el-table-column :label="t('settings.jdbcIcon')" :width="uiPx(64)" align="center">
            <template #default="{ row }">
              <el-icon><component :is="brandIcon(row.icon) || Database" /></el-icon>
            </template>
          </el-table-column>
          <el-table-column prop="name" :label="t('settings.jdbcPluginName')" :min-width="120" />
          <el-table-column prop="dialect" :label="t('settings.jdbcDialect')" :width="uiPx(110)">
            <template #default="{ row }">{{ row.dialect }}</template>
          </el-table-column>
          <el-table-column :label="t('settings.jdbcJar')" :min-width="140">
            <template #default="{ row }">{{ jarNameOf(row.jar) }}</template>
          </el-table-column>
          <el-table-column :label="t('common.actions')" :width="uiPx(150)">
            <template #default="{ row }">
              <div class="settings-row-actions">
                <el-button size="small" @click="openJdbcDialog(row)">{{ t('common.edit') }}</el-button>
                <el-button size="small" type="danger" @click="removeJdbcPlugin(row)">{{ t('common.delete') }}</el-button>
              </div>
            </template>
          </el-table-column>
        </el-table>
        <JdbcPluginEditDialog
          v-model:visible="jdbcDialogVisible"
          :plugin="editingJdbcPlugin"
          :jars="jdbcJars"
          :existing-db-types="jdbcPlugins.map(p => p.dbType)"
          @saved="loadJdbcPage"
        />
      </div>

      <!-- 隧道 -->
      <div v-if="settingsStore.activeCategory === 'tunnels'" class="settings-section">
        <h2 class="section-title">{{ t('settings.tunnels') }}</h2>
        <p class="section-desc">{{ t('settings.tunnelsDesc') }}</p>
        <el-button type="primary" @click="openTunnelDialog()">{{ t('tunnels.addTunnel') }}</el-button>
        <el-table :data="tunnelStore.tunnels" size="small" style="margin-top: 0.75rem">
          <el-table-column prop="name" :label="t('tunnels.name')" />
          <el-table-column :label="t('tunnels.modeCol')" :width="uiPx(150)">
            <template #default="{ row }">{{ modeName(row.mode) }}</template>
          </el-table-column>
          <el-table-column :label="t('tunnels.listenCol')" :width="uiPx(120)">
            <template #default="{ row }">:{{ effPort(row) }}</template>
          </el-table-column>
          <el-table-column :label="t('tunnels.statusCol')" :width="uiPx(160)">
            <template #default="{ row }">
              <el-switch
                :model-value="tunnelStore.isActive(row.id)"
                :title="tunnelStore.isActive(row.id) ? t('tunnels.stop') : t('tunnels.start')"
                @change="toggleRun(row)"
              />
              <div :title="tunnelStore.statusTitle(row.id)">{{ tunnelStore.statusLabel(row.id) }}</div>
            </template>
          </el-table-column>
          <el-table-column :label="t('common.actions')" :width="uiPx(160)">
            <template #default="{ row }">
              <div class="settings-row-actions">
                <!-- Connecting and reconnecting tunnels must also stop before edits. -->
                <el-button
                  size="small"
                  :disabled="tunnelStore.isActive(row.id)"
                  :title="tunnelStore.isActive(row.id) ? t('tunnels.editDisabledActive') : undefined"
                  @click="openTunnelDialog(row)"
                >{{ t('common.edit') }}</el-button>
                <el-button size="small" type="danger" @click="removeTunnel(row)">{{ t('common.delete') }}</el-button>
              </div>
            </template>
          </el-table-column>
        </el-table>
        <TunnelEditDialog v-model="tunnelDialogVisible" :editing-id="editingTunnelId" />
      </div>

      <!-- 关于 -->
      <div v-if="settingsStore.activeCategory === 'about'" class="settings-section">
        <h2 class="section-title">{{ t('settings.about') }}</h2>
        <div class="about-content">
          <div class="about-appname">uniTerm</div>
          <p class="about-desc">{{ t('settings.aboutDesc') }}</p>
          <div class="about-version">
            {{ t('settings.version') }}: {{ updateCheck.updateInfo?.current || '...' }}
          </div>
          <div class="about-links">
            <a href="#" class="about-link" @click.prevent="openExternalUrl('https://uniterm.net')">
              <Globe :size="'0.875rem'" class="about-link-icon" />
              {{ t('settings.homepage') }}
            </a>
            <a href="#" class="about-link" @click.prevent="openExternalUrl(locale === 'zh-CN' ? 'https://uniterm.net/guide/zh/introduction' : 'https://uniterm.net/guide/en/introduction')">
              <BookOpen :size="'0.875rem'" class="about-link-icon" />
              {{ t('settings.userManual') }}
            </a>
            <a href="#" class="about-link" @click.prevent="openExternalUrl('https://github.com/ys-ll/uniterm')">
              <GitHubLogo class="about-link-icon" />
              GitHub
            </a>
            <a href="#" class="about-link" @click.prevent="openExternalUrl('https://gitee.com/ys-l/uniterm')">
              <GiteeLogo class="about-link-icon" />
              Gitee
            </a>
          </div>
          <!-- In-app update download is desktop-only; mobile updates via APK and
               server (Docker) deployments update by pulling a new image, so the
               update UI stays hidden there (the backend refuses the calls). -->
          <div v-if="!isMobile && !webServerMode" class="about-update-actions">
            <el-button

              :loading="updateCheck.checking"
              @click="handleCheckUpdate"
            >
              {{ updateCheck.checking ? t('settings.checking') : t('settings.checkUpdate') }}
            </el-button>
          </div>
          <div v-if="!isMobile && !webServerMode" class="about-auto-check">
            <el-checkbox
              v-model="updateCheck.autoCheck"
            >
              {{ t('settings.autoCheckUpdate') }}
            </el-checkbox>
          </div>
          <div v-if="!isMobile && !webServerMode" class="about-update-source">
            <span class="about-update-source-label">{{ t('settings.updateSource') }}</span>
            <el-select
              v-model="updateCheck.source"
              size="small"
              class="about-update-source-select"
              @change="(v: 'auto' | 'github' | 'gitee') => updateCheck.setSource(v)"
            >
              <el-option :label="t('settings.updateSourceAuto')" value="auto" />
              <el-option :label="t('settings.updateSourceGithub')" value="github" />
              <el-option :label="t('settings.updateSourceGitee')" value="gitee" />
            </el-select>
          </div>
        </div>
      </div>

      <!-- 快捷键设置 -->
      <div v-if="settingsStore.activeCategory === 'keyboard' && !isMobile" class="settings-section">
        <p v-if="isMac" class="kb-hint kb-modifier-note">{{ t('shortcut.modifierNote') }}</p>
        <template v-for="cat in shortcutCategories" :key="cat.key">
          <h2 class="section-title">{{ t(cat.label) }}</h2>
          <table class="kb-table">
            <thead>
              <tr>
                <th>{{ t('shortcut.colFunction') }}</th>
                <th>{{ t('shortcut.colBinding') }}</th>
                <th>{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <template v-if="cat.key === 'tabs'">
                <tr>
                  <td>{{ t('shortcut.switchToTabByIndex') }}</td>
                  <td><kbd class="kb-key">{{ tabSwitchBindingDisplay() }}</kbd></td>
                  <td class="kb-actions">
                    <el-button
                      :type="rebindingTabSwitch ? 'warning' : 'default'"
                      @click="startRebindTabSwitch()"
                    >
                      {{ rebindingTabSwitch ? t('shortcut.pressModifier') : t('shortcut.edit') }}
                    </el-button>
                    <el-button
                      v-if="rebindingTabSwitch"
                      @click="stopRebind()"
                    >
                      {{ t('common.cancel') }}
                    </el-button>
                    <el-button
                      v-if="rebindingTabSwitch"
                      type="danger"
                      @click="clearTabSwitchModifier()"
                    >
                      {{ t('shortcut.clear') }}
                    </el-button>
                    <el-button
                      v-if="!isTabSwitchModifierUnset() && !rebindingTabSwitch"
                      type="danger"
                      @click="resetTabSwitchModifier()"
                    >
                      {{ t('shortcut.reset') }}
                    </el-button>
                  </td>
                </tr>
                <tr>
                  <td>{{ t('shortcut.switchToPanelByIndex') }}</td>
                  <td><kbd class="kb-key">{{ panelSwitchBindingDisplay() }}</kbd></td>
                  <td class="kb-actions">
                    <el-button
                      :type="rebindingPanelSwitch ? 'warning' : 'default'"
                      @click="startRebindPanelSwitch()"
                    >
                      {{ rebindingPanelSwitch ? t('shortcut.pressModifier') : t('shortcut.edit') }}
                    </el-button>
                    <el-button
                      v-if="rebindingPanelSwitch"
                      @click="stopRebind()"
                    >
                      {{ t('common.cancel') }}
                    </el-button>
                    <el-button
                      v-if="rebindingPanelSwitch"
                      type="danger"
                      @click="clearPanelSwitchModifier()"
                    >
                      {{ t('shortcut.clear') }}
                    </el-button>
                    <el-button
                      v-if="!isPanelSwitchModifierUnset() && !rebindingPanelSwitch"
                      type="danger"
                      @click="resetPanelSwitchModifier()"
                    >
                      {{ t('shortcut.reset') }}
                    </el-button>
                  </td>
                </tr>
              </template>
              <tr
                v-for="action in cat.actions"
                :key="action"
              >
                <td>{{ t(SHORTCUT_LABELS[action] || action) }}</td>
                <td><kbd class="kb-key">{{ bindingDisplay(action) }}</kbd></td>
                <td class="kb-actions">
                  <el-button

                    :type="rebindingAction === action ? 'warning' : 'default'"
                    @click="startRebind(action)"
                  >
                    {{ rebindingAction === action ? t('shortcut.pressKey') : t('shortcut.edit') }}
                  </el-button>
                  <el-button
                    v-if="rebindingAction === action"

                    @click="stopRebind()"
                  >
                    {{ t('common.cancel') }}
                  </el-button>
                  <el-button
                    v-if="rebindingAction === action"

                    type="danger"
                    @click="clearBinding(action)"
                  >
                    {{ t('shortcut.clear') }}
                  </el-button>
                  <el-button
                    v-if="!isDefaultBinding(action) && rebindingAction !== action"

                    type="danger"
                    @click="resetBinding(action)"
                  >
                    {{ t('shortcut.reset') }}
                  </el-button>
                </td>
              </tr>
            </tbody>
          </table>
        </template>

        <!-- 系统全局热键（托盘等，系统级生效） — desktop-only, hidden on web -->
        <template v-if="!webServerMode">
        <h2 class="section-title">{{ t('shortcut.globalHotkeys') }}</h2>
        <table class="kb-table">
          <thead>
            <tr>
              <th>{{ t('shortcut.colFunction') }}</th>
              <th>{{ t('shortcut.colBinding') }}</th>
              <th>{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td>{{ t('shortcut.trayHotkeyRow') }}</td>
              <td><kbd class="kb-key">{{ trayHotkeyDisplay() }}</kbd></td>
              <td class="kb-actions">
                <el-button
                  :type="rebindingTrayHotkey ? 'warning' : 'default'"
                  @click="startRebindTrayHotkey()"
                >
                  {{ rebindingTrayHotkey ? t('shortcut.pressKey') : t('shortcut.edit') }}
                </el-button>
                <el-button
                  v-if="rebindingTrayHotkey"
                  @click="stopRebind()"
                >
                  {{ t('common.cancel') }}
                </el-button>
                <el-button
                  v-if="rebindingTrayHotkey"
                  type="danger"
                  @click="clearTrayHotkey()"
                >
                  {{ t('shortcut.clear') }}
                </el-button>
                <el-button
                  v-if="!isTrayHotkeyDefault() && !rebindingTrayHotkey"
                  type="danger"
                  @click="resetTrayHotkey()"
                >
                  {{ t('shortcut.reset') }}
                </el-button>
              </td>
            </tr>
          </tbody>
        </table>
        </template>
      </div>

      <!-- AI助理设置 -->
      <div v-if="settingsStore.activeCategory === 'ai'" class="settings-section">
        <h2 class="section-title">{{ t('settings.ai') }}</h2>

        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.autoCompact') }}</div>
              <div class="setting-desc">{{ t('settings.autoCompactDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch v-model="settingsStore.settings.ai.autoCompact" @change="settingsStore.save()" />
            </div>
          </div>
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.contextTokenBudget') }}</div>
              <div class="setting-desc">{{ t('settings.contextTokenBudgetDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-input-number v-model="settingsStore.settings.ai.contextTokenBudget"
                :min="16000" :max="2000000" :step="1000" :precision="0" controls-position="right"
                :disabled="settingsStore.settings.ai.autoCompact === false" @change="settingsStore.save()" />
            </div>
          </div>
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.summaryModel') }}</div>
              <div class="setting-desc">{{ t('settings.summaryModelDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="settingsStore.settings.ai.summaryModelId" filterable style="width: 14rem"
                :disabled="settingsStore.settings.ai.autoCompact === false" @change="settingsStore.save()">
                <el-option :label="t('settings.summaryModelCurrent')" value="" />
                <el-option v-for="model in settingsStore.settings.ai.models" :key="model.id" :label="model.name" :value="model.id" />
              </el-select>
            </div>
          </div>
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.aiRetryCount') }}</div>
              <div class="setting-desc">{{ t('settings.aiRetryDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-input-number v-model="settingsStore.settings.ai.retryCount"
                :aria-label="t('settings.aiRetryCount')" :min="0" :max="10" :precision="0" :value-on-clear="5"
                controls-position="right" @change="settingsStore.save()" />
            </div>
          </div>
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.aiRetryInterval') }}</div>
            </div>
            <div class="setting-control">
              <el-input-number v-model="settingsStore.settings.ai.retryIntervalSeconds"
                :aria-label="t('settings.aiRetryInterval')" :min="0" :max="3600" :precision="0" :value-on-clear="2"
                controls-position="right" @change="settingsStore.save()" />
            </div>
          </div>
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.maxTurns') }}</div>
              <div class="setting-desc">{{ t('settings.maxTurnsDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-input-number
                v-model="settingsStore.settings.ai.maxTurns"
                :min="0"
                :max="100"
                controls-position="right"
                @change="settingsStore.save()"
              />
            </div>
          </div>
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.userMessageStyle') }}</div>
              <div class="setting-desc">{{ t('settings.userMessageStyleDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-radio-group
                v-model="settingsStore.settings.ai.userMessageStyle"
                @change="settingsStore.save()"
              >
                <el-radio-button value="plain">{{ t('settings.userMessageStylePlain') }}</el-radio-button>
                <el-radio-button value="bubble">{{ t('settings.userMessageStyleBubble') }}</el-radio-button>
              </el-radio-group>
            </div>
          </div>
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.sendKey') }}</div>
              <div class="setting-desc">{{ t('settings.sendKeyDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-radio-group
                v-model="settingsStore.settings.ai.sendKey"
                @change="settingsStore.save()"
              >
                <el-radio-button value="enter">{{ t('settings.sendKeyEnter') }}</el-radio-button>
                <el-radio-button value="ctrl-enter">{{ t('settings.sendKeyCtrlEnter') }}</el-radio-button>
              </el-radio-group>
            </div>
          </div>
        </div>

        <h3 class="subsection-title">{{ t('settings.modelList') }}</h3>

        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-desc">{{ t('settings.modelListDesc') }}</div>
            </div>
            <div class="setting-control action-control">
              <el-button @click="openNewModelForm"><Plus :size="'0.875rem'" /> {{ t('settings.addModel') }}</el-button>
            </div>
          </div>

          <div
            v-for="model in settingsStore.settings.ai.models"
            :key="model.id"
            class="model-card"
            :class="{ disabled: model.enabled === false }"
          >
            <div class="model-main">
              <span class="model-card-title">
                <el-icon class="model-card-icon"><component :is="aiBrandIcon(model.icon) || Bot" /></el-icon>
                <span class="model-name">{{ model.name }}</span>
              </span>
              <span class="model-detail" :title="`${effectiveModelNames(model).join(' - ')} @ ${model.baseURL}`">{{ effectiveModelNames(model).join(' - ') }} @ {{ model.baseURL }}</span>
            </div>
            <div class="model-actions">
              <el-switch
                :model-value="model.enabled !== false"
                size="small"
                :title="t('settings.enabled')"
                @change="(v: boolean) => toggleModelEnabled(model, v)"
              />
              <el-button link :title="t('common.copy')" @click="duplicateModel(model)">
                <el-icon size="0.875rem"><Copy /></el-icon>
              </el-button>
              <el-button link @click="editModel(model)">
                <el-icon size="0.875rem"><Pencil /></el-icon>
              </el-button>
              <el-button link type="danger" @click="removeModelConfirm(model)">
                <el-icon size="0.875rem"><Trash2 /></el-icon>
              </el-button>
            </div>
          </div>
        </div>
      </div>

      <!-- MCP 服务器(外部 AI agent) — 无 Android 后端,入口已在移动端隐藏 -->
      <div v-if="settingsStore.activeCategory === 'mcp'" class="settings-section">
        <h2 class="section-title">{{ t('settings.mcpSection') }}</h2>
        <p class="section-desc">{{ t('settings.mcpSectionDesc') }}</p>

        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.mcpEnabled') }}</div>
              <div class="setting-desc">{{ t('settings.mcpEnabledDesc') }}</div>
              <div v-if="mcpStatus.running" class="setting-desc mcp-running">{{ t('settings.mcpRunningOn', { host: mcpStatus.bindHost || ((mcpStatus.allowRemote ?? mcp.allowRemote) ? '0.0.0.0' : '127.0.0.1'), port: mcpStatus.port }) }}</div>
              <div v-else-if="mcp.enabled && mcpStatus.lastError" class="setting-desc mcp-running mcp-error">{{ t('settings.mcpStartFailed', { error: mcpStatus.lastError }) }}</div>
              <div v-else-if="mcp.enabled" class="setting-desc mcp-running mcp-error">{{ t('settings.mcpNotRunning') }}</div>
            </div>
            <div class="setting-control">
              <el-switch v-model="mcp.enabled" :loading="mcpSaving" @change="saveMcp()" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.mcpPort') }}</div>
            </div>
            <div class="setting-control">
              <el-input-number v-model="mcpPort" :disabled="mcpStatus.running || mcpSaving" :min="1" :max="65535" controls-position="right" @change="saveMcp()" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.mcpAllowRemote') }}</div>
              <div class="setting-desc">{{ t('settings.mcpAllowRemoteDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch v-model="mcp.allowRemote" :loading="mcpSaving" :disabled="mcpSaving" @change="onAllowRemoteChange" />
            </div>
          </div>

          <div v-if="mcp.allowRemote" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.mcpAllowedHosts') }}</div>
              <div class="setting-desc">{{ t('settings.mcpAllowedHostsDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-input v-model="mcpAllowedHostsText" :placeholder="t('settings.mcpAllowedHostsPlaceholder')" @change="saveMcp()" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.mcpAllowedOrigins') }}</div>
              <div class="setting-desc">{{ t('settings.mcpAllowedOriginsDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-input v-model="mcpAllowedOriginsText" :placeholder="t('settings.mcpAllowedOriginsPlaceholder')" @change="saveMcp()" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.mcpExecMode') }}</div>
              <div class="setting-desc">{{ t('settings.mcpExecModeDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="mcp.execMode" :disabled="mcpStatus.running || mcpSaving" popper-class="mode-select-popper" @change="saveMcp()">
                <el-option :label="t('settings.mcpExecModeBackground')" value="background">
                  <div class="mode-option">
                    <div class="mode-option-title">{{ t('settings.mcpExecModeBackground') }}</div>
                    <div class="mode-option-desc">{{ t('settings.mcpExecModeBackgroundDesc') }}</div>
                  </div>
                </el-option>
                <el-option :label="t('settings.mcpExecModeForeground')" value="foreground">
                  <div class="mode-option">
                    <div class="mode-option-title">{{ t('settings.mcpExecModeForeground') }}</div>
                    <div class="mode-option-desc">{{ t('settings.mcpExecModeForegroundDesc') }}</div>
                  </div>
                </el-option>
              </el-select>
            </div>
          </div>

          <div v-if="mcp.execMode === 'foreground'" class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.mcpFocusNewTab') }}</div>
              <div class="setting-desc">{{ t('settings.mcpFocusNewTabDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-switch v-model="mcp.focusNewTab" :loading="mcpSaving" :disabled="mcpSaving" @change="saveMcp()" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.mcpMaxConcurrentCommands') }}</div>
              <div class="setting-desc">{{ t('settings.mcpMaxConcurrentCommandsDesc') }}</div>
              <div v-if="(mcp.maxConcurrentCommands || 8) > 8" class="setting-desc mcp-concurrency-warning" role="status">{{ t('settings.mcpMaxConcurrentCommandsWarning') }}</div>
            </div>
            <div class="setting-control">
              <el-input-number v-model="mcp.maxConcurrentCommands" :disabled="mcpSaving" :min="1" :max="64" :precision="0" :value-on-clear="8" controls-position="right" @change="saveMcp()" />
            </div>
          </div>

          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.mcpPolicy') }}</div>
              <div class="setting-desc">{{ t('settings.mcpPolicyDesc') }}</div>
            </div>
            <div class="setting-control">
              <el-select v-model="mcp.policy" popper-class="policy-select-popper" @change="saveMcp()">
                <!-- Same option set and labels as the AI panel's mode menu (ai.*)
                     so both fronts read identically; the colors mirror that menu's
                     mode-option classes (dropdown-only — the selected label in the
                     input stays default-colored). -->
                <el-option :label="t('ai.confirmAll')" value="confirm_all">
                  <span class="policy-option policy-confirm">{{ t('ai.confirmAll') }}</span>
                </el-option>
                <el-option :label="t('ai.confirmWrite')" value="confirm_write">
                  <span class="policy-option policy-write">{{ t('ai.confirmWrite') }}</span>
                </el-option>
                <el-option :label="t('ai.confirmDangerous')" value="confirm_dangerous">
                  <span class="policy-option policy-warning">{{ t('ai.confirmDangerous') }}</span>
                </el-option>
                <el-option :label="t('ai.bypass')" value="bypass">
                  <span class="policy-option policy-auto">{{ t('ai.bypass') }}</span>
                </el-option>
              </el-select>
            </div>
          </div>
        </div>

        <h2 class="section-title">{{ t('settings.mcpClientTokens') }}</h2>
        <p class="section-desc">{{ t('settings.mcpTokensDesc') }}</p>

        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.mcpGenerateToken') }}</div>
            </div>
            <div class="setting-control mcp-token-controls">
              <el-input v-model="newTokenName" :placeholder="t('settings.mcpTokenName')" style="width: 10rem" />
              <el-select v-model="newTokenScope" :title="t('settings.mcpTokenScope')" style="width: 9rem">
                <el-option :label="t('settings.mcpTokenScopeFull')" value="full" />
                <el-option :label="t('settings.mcpTokenScopeRead')" value="read" />
              </el-select>
              <el-button @click="generateToken">{{ t('settings.mcpGenerateToken') }}</el-button>
            </div>
          </div>

          <div
            v-for="tok in mcpTokens"
            :key="tok.name"
            class="model-card"
          >
            <div class="model-main mcp-token-main">
              <el-icon size="0.875rem" class="mcp-token-icon"><Key /></el-icon>
              <span class="model-name">{{ tok.name }}</span>
              <span v-if="tok.scope === 'read'" class="mcp-token-scope">{{ t('settings.mcpTokenScopeRead') }}</span>
            </div>
            <div class="model-actions">
              <el-button link type="danger" @click="revokeToken(tok.name)">
                <el-icon size="0.875rem"><Trash2 /></el-icon>
              </el-button>
            </div>
          </div>
        </div>
      </div>

      <!-- MCP 客户端 (uniTerm 作为 client 连接外部服务器) — 无 Android 后端,入口已在移动端隐藏 -->
      <div v-if="settingsStore.activeCategory === 'mcp-client'" class="settings-section">
        <h2 class="section-title">{{ t('settings.mcpClientSection') }}</h2>
        <p class="section-desc">{{ t('settings.mcpClientSectionDesc') }}</p>

        <div class="settings-group">
          <div class="setting-card">
            <div class="setting-info">
              <div class="setting-title">{{ t('settings.mcpClientAdd') }}</div>
            </div>
            <div class="setting-control">
              <el-button @click="openMcpClientForm()"><Plus :size="'0.875rem'" /> {{ t('settings.mcpClientAddButton') }}</el-button>
            </div>
          </div>

          <div v-for="c in mcpClients" :key="c.name" class="model-card mcp-client-card">
            <Plug :size="'1rem'" class="mcp-client-icon" />
            <div class="mcp-client-main">
              <div class="mcp-client-heading">
                <span class="model-name mcp-client-name" :title="c.name">{{ c.name }}</span>
                <span class="mcp-client-transport">{{ mcpClientTransportLabel(c.transport) }}</span>
              </div>
              <div class="mcp-client-details">
                <span class="mcp-client-endpoint" :title="mcpClientEndpoint(c)">{{ mcpClientEndpoint(c) }}</span>
                <span v-if="c.enabled" class="mcp-client-status" :class="{ connected: mcpClientStatus(c.name)?.connected }" :title="mcpClientStatus(c.name)?.error || ''">
                  {{ mcpClientStatus(c.name)?.connected
                    ? t('settings.mcpClientOnline', { tools: mcpClientStatus(c.name)?.tools ?? 0 })
                    : (mcpClientStatus(c.name)?.error || t('settings.mcpClientOffline')) }}
                </span>
              </div>
            </div>
            <div class="model-actions mcp-client-actions">
              <el-switch v-model="c.enabled" @change="saveMcpClient(c)" />
              <el-button link :title="t('common.edit')" :aria-label="t('common.edit')" @click="openMcpClientForm(c)">
                <el-icon size="0.875rem"><Pencil /></el-icon>
              </el-button>
              <el-button link type="danger" :title="t('settings.mcpClientRemove')" :aria-label="t('settings.mcpClientRemove')" @click="removeMcpClient(c.name)">
                <el-icon size="0.875rem"><Trash2 /></el-icon>
              </el-button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- MCP token setup wizard (one-time token + per-client configs) -->
    <MCPSetupDialog
      v-model:visible="mcpSetupVisible"
      :token="mcpTokenCreated"
      :port="mcpStatus.port || mcpPort"
      :allow-remote="mcp.allowRemote"
      @close="onMcpSetupClose"
    />

    <el-dialog
      append-to-body
      v-model="showMcpClientForm"
      :title="editingMcpClient ? t('settings.mcpClientEdit') : t('settings.mcpClientAdd')"
      width="33.75rem"
      :close-on-click-modal="!mcpClientSaving && !mcpClientTesting"
      :close-on-press-escape="!mcpClientSaving && !mcpClientTesting"
      :show-close="!mcpClientSaving && !mcpClientTesting"
    >
      <el-form label-position="right" label-width="5rem" :disabled="mcpClientSaving || mcpClientTesting" @submit.prevent="submitMcpClient">
        <el-form-item :label="t('settings.mcpClientName')" required :error="mcpClientNameExists ? t('settings.mcpClientNameExists') : ''">
          <el-input v-model="mcpClientForm.name" :placeholder="t('settings.mcpClientNamePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('settings.mcpClientTransport')" required>
          <el-select v-model="mcpClientForm.transport" popper-class="mode-select-popper" style="width: 100%">
            <el-option v-for="option in mcpClientTransports" :key="option.value" :label="t(option.label)" :value="option.value">
              <div class="mode-option">
                <div class="mode-option-title">{{ t(option.label) }}</div>
                <div class="mode-option-desc">{{ t(option.description) }}</div>
              </div>
            </el-option>
          </el-select>
        </el-form-item>
        <el-form-item v-if="mcpClientForm.transport === 'stdio'" :label="t('settings.mcpClientCommand')" required>
          <div class="mcp-client-field">
            <el-input v-model="mcpClientForm.command" placeholder="npx -y @modelcontextprotocol/server-filesystem /tmp" />
            <div class="setting-desc">{{ t('settings.mcpClientCommandDesc') }}</div>
          </div>
        </el-form-item>
        <template v-else>
          <el-form-item :label="t('settings.mcpClientUrl')" required>
            <el-input v-model="mcpClientForm.url" placeholder="http://127.0.0.1:8080/mcp" />
          </el-form-item>
          <el-form-item :label="t('settings.mcpClientHeaders')">
            <div class="mcp-client-field">
              <el-input v-model="mcpClientForm.headersText" type="textarea" :rows="3" placeholder='{ "Authorization": "Bearer ..." }' />
              <div class="setting-desc">{{ t('settings.mcpClientHeadersDesc') }}</div>
            </div>
          </el-form-item>
        </template>
      </el-form>
      <template #footer>
        <el-button :disabled="mcpClientSaving || mcpClientTesting" @click="showMcpClientForm = false">{{ t('common.cancel') }}</el-button>
        <el-button :loading="mcpClientTesting" :disabled="mcpClientSaving || !canAddMcpClient" @click="testMcpClientForm">{{ t('settings.mcpClientTest') }}</el-button>
        <el-button type="primary" :loading="mcpClientSaving" :disabled="!canAddMcpClient || mcpClientTesting" @click="submitMcpClient">{{ t('common.save') }}</el-button>
      </template>
    </el-dialog>

    <!-- Model Form Dialog -->
    <el-dialog append-to-body v-model="showModelForm" :title="editingModel ? t('settings.editModel') : t('settings.newModel')" width="42rem">
      <el-form label-width="5rem">
        <div class="model-form-row">
        <el-form-item :label="t('settings.modelProvider')">
          <button type="button" class="provider-trigger" @click.stop="providerMenuRef?.toggle($event.currentTarget)">
            <span class="provider-trigger-main">
              <el-icon v-if="providerTriggerIcon" class="provider-trigger-icon"><component :is="providerTriggerIcon" /></el-icon>
              <span class="provider-trigger-text">{{ providerDisplay }}</span>
            </span>
            <ChevronDown :size="14" class="menu-icon-trailing" />
          </button>
          <Menu ref="providerMenuRef" v-model:visible="providerMenuVisible">
            <div class="provider-menu-search" @click.stop>
              <el-input
                v-model="providerSearch"
                size="small"
                clearable
                :placeholder="t('settings.providerSearchPlaceholder')"
              />
            </div>
            <MenuItem iconic :icon="Bot" :class="{ active: selectedProvider === 'custom' }" @click="onProviderSelect('custom')">
              {{ t('settings.providerCustom') }}
            </MenuItem>
            <template v-for="group in filteredProviderGroups" :key="group.key">
              <MenuDivider />
              <template v-for="e in group.entries" :key="e.key">
                <!-- Providers with a single access type go straight on the
                     list; only multi-endpoint ones get a submenu. -->
                <MenuSubmenu
                  v-if="e.provider.endpoints.length > 1"
                  :label="providerName(e.provider)"
                  :icon="aiBrandIcon(e.key)"
                >
                  <MenuItem
                    v-for="(endpoint, i) in e.provider.endpoints"
                    :key="i"
                    :class="{ active: selectedProvider === `${e.key}:${i}` }"
                    @click="onProviderSelect(`${e.key}:${i}`)"
                  >{{ endpoint.labelKey ? t(endpoint.labelKey) : endpoint.label }}</MenuItem>
                </MenuSubmenu>
                <MenuItem
                  v-else
                  iconic
                  :icon="aiBrandIcon(e.key)"
                  :class="{ active: selectedProvider === `${e.key}:0` }"
                  @click="onProviderSelect(`${e.key}:0`)"
                >{{ providerName(e.provider) }}</MenuItem>
              </template>
            </template>
            <div v-if="filteredProviderGroups.length === 0" class="provider-menu-empty">
              {{ t('settings.providerNoResults') }}
            </div>
          </Menu>
        </el-form-item>
          <el-form-item :label="t('settings.modelProtocol')">
            <el-select v-model="modelForm.protocol" style="width: 100%">
              <el-option label="Anthropic Messages API" value="anthropic" />
              <el-option label="OpenAI Chat Completions API" value="openai" />
              <el-option label="OpenAI Responses API" value="responses" />
              <el-option label="ChatGPT plan (sign in)" value="chatgpt" />
              <el-option label="GitHub Copilot (sign in)" value="copilot" />
            </el-select>
          </el-form-item>
        </div>
        <div class="model-form-row">
          <el-form-item :label="t('settings.modelName')">
            <el-input v-model="modelForm.name" />
          </el-form-item>
          <el-form-item :label="t('settings.modelIcon')">
            <el-select v-model="modelForm.icon" clearable filterable style="width: 100%" :placeholder="t('settings.modelIconPlaceholder')">
              <template #label="{ label, value }">
                <span v-if="value && aiBrandIcon(value)" class="model-icon-option">
                  <el-icon><component :is="aiBrandIcon(value)" /></el-icon>{{ label }}
                </span>
                <span v-else>{{ label }}</span>
              </template>
              <el-option v-for="opt in AI_BRAND_ICON_OPTIONS" :key="opt.key" :value="opt.key" :label="brandOptionLabel(opt)">
                <span class="model-icon-option">
                  <el-icon><component :is="aiBrandIcon(opt.key)" /></el-icon>{{ brandOptionLabel(opt) }}
                </span>
              </el-option>
            </el-select>
          </el-form-item>
        </div>
        <el-form-item v-if="modelForm.protocol !== 'chatgpt' && modelForm.protocol !== 'copilot'" :label="t('settings.modelBaseURL')">
          <el-input v-model="modelForm.baseURL" :placeholder="modelForm.protocol === 'anthropic' ? 'https://api.anthropic.com' : 'https://api.openai.com/v1'" />
        </el-form-item>
        <el-form-item v-if="modelForm.protocol !== 'chatgpt' && modelForm.protocol !== 'copilot'" :label="t('settings.modelApiKey')">
          <el-input v-model="modelForm.apiKey" type="password" show-password />
        </el-form-item>
        <el-form-item v-if="modelForm.protocol === 'chatgpt'" :label="t('settings.chatgptAccount')">
          <div class="inline-add-row">
            <el-select
              v-model="modelForm.chatGPTAccountID"
              filterable
              style="flex: 1; min-width: 0"
              :placeholder="t('settings.chatgptSelectAccount')"
              @focus="loadChatGPTAccounts"
            >
              <el-option
                v-for="account in chatGPTAccounts"
                :key="account.id"
                :label="`${account.name || account.email || 'ChatGPT'}${!account.hasCredentials ? ' — ' + t('settings.chatgptSignedOut') : account.canUsePlan ? '' : ' — ' + t('settings.chatgptPlanNotGranted')}`"
                :value="account.id"
              />
            </el-select>
            <el-button :disabled="webServerMode || chatGPTDisconnecting" :loading="chatGPTSigningIn" @click="signInWithChatGPT()">
              {{ t('settings.chatgptSignIn') }}
            </el-button>
            <el-button
              v-if="modelForm.chatGPTAccountID && selectedChatGPTAccount?.hasCredentials"
              :disabled="webServerMode || chatGPTSigningIn || chatGPTDisconnecting"
              :loading="chatGPTDisconnecting"
              @click="disconnectChatGPTAccount(modelForm.chatGPTAccountID)"
            >
              {{ t('settings.chatgptSignOut') }}
            </el-button>
          </div>
          <div v-if="selectedChatGPTAccount && !selectedChatGPTAccount.canUsePlan" class="setting-desc">
            <span v-if="selectedChatGPTAccount.hasCredentials">{{ t('settings.chatgptPlanNotGrantedDesc') }}</span>
            <span v-else>{{ t('settings.chatgptSignedOutDesc') }}</span>
            <el-button link type="primary" :disabled="chatGPTDisconnecting" :loading="chatGPTSigningIn" @click="signInWithChatGPT(selectedChatGPTAccount.id)">
              {{ selectedChatGPTAccount.hasCredentials ? t('settings.chatgptRequestPlanAgain') : t('settings.chatgptSignInAgain') }}
            </el-button>
          </div>
        </el-form-item>
        <el-form-item v-if="modelForm.protocol === 'copilot'" :label="t('settings.copilotAccount')">
          <div class="inline-add-row">
            <el-select
              v-model="modelForm.copilotAccountID"
              filterable
              :disabled="!copilotDesktopAvailable"
              style="flex: 1; min-width: 0"
              :placeholder="t('settings.copilotSelectAccount')"
              @focus="loadCopilotAccounts"
            >
              <el-option
                v-for="account in copilotAccounts"
                :key="account.id"
                :label="`${account.login || account.label || 'GitHub'}${account.usableForInference ? '' : ' — ' + t('settings.copilotUnavailable')}`"
                :value="account.id"
                :disabled="!account.usableForInference"
              />
            </el-select>
            <el-button :disabled="!copilotDesktopAvailable || copilotSigningIn || copilotDisconnecting" :loading="copilotSigningIn" @click="beginCopilotSignIn">
              {{ t('settings.chatgptSignIn') }}
            </el-button>
            <el-button
              v-if="modelForm.copilotAccountID"
              :disabled="!copilotDesktopAvailable || copilotSigningIn || copilotDisconnecting"
              :loading="copilotDisconnecting"
              @click="disconnectCopilotAccount(modelForm.copilotAccountID)"
            >
              {{ t('settings.chatgptSignOut') }}
            </el-button>
          </div>
          <div v-if="!copilotDesktopAvailable" class="setting-desc">
            {{ t('settings.copilotDesktopOnly') }}
          </div>
          <div v-if="copilotLoginChallenge" class="setting-desc">
            <span>{{ t('settings.copilotOpenDevicePage', { uri: copilotLoginChallenge.verificationUri, code: copilotLoginChallenge.userCode }) }}
              <el-button size="small" @click.stop="copyCopilotCode">{{ copilotCodeCopied ? t('settings.copilotCopied') : t('common.copy') }}</el-button>
            </span>
            <el-button size="small" type="primary" :disabled="copilotSigningIn" :loading="copilotSigningIn" @click="completeCopilotSignIn">
              {{ t('settings.copilotAuthorized') }}
            </el-button>
          </div>
        </el-form-item>
        <el-form-item :label="t('settings.modelModel')">
          <div class="model-fetch-row">
            <el-select
              :model-value="EMPTY_MODEL_SELECTION"
              class="model-autocomplete"
              multiple
              filterable
              allow-create
              default-first-option
              :reserve-keyword="false"
              :placeholder="t('settings.modelModelPlaceholder')"
              @update:model-value="onModelPick"
            >
              <el-option
                v-for="s in modelSelectOptions"
                :key="s.value"
                :label="s.label"
                :value="s.value"
              >
                <span class="model-option-row">
                  <span class="model-option-check">
                    <el-icon v-if="modelForm.models.includes(s.value)"><Check /></el-icon>
                  </span>
                  <span>{{ s.label }}</span>
                </span>
              </el-option>
            </el-select>
            <el-button :loading="modelFetching" @click="fetchModelList">
              {{ t('settings.fetchModels') }}
            </el-button>
            <el-button :disabled="modelSuggestions.length === 0" @click="selectAllModels">
              {{ t('settings.selectAllModels') }}
            </el-button>
            <el-button :disabled="modelForm.models.length === 0" @click="clearSelectedModels">
              {{ t('settings.clearModels') }}
            </el-button>
          </div>
          <div v-if="modelForm.models.length" class="model-selected-list">
            <span v-for="name in modelForm.models" :key="name" class="model-selected-tag">
              <span class="model-selected-name">{{ name }}</span>
              <button
                type="button"
                class="model-selected-remove"
                :title="t('common.delete')"
                @click="removeSelectedModel(name)"
              ><el-icon size="0.6875rem"><X /></el-icon></button>
            </span>
          </div>
        </el-form-item>
        <div class="model-advanced">
          <button
            type="button"
            class="model-advanced-toggle"
            :aria-expanded="modelAdvancedOpen"
            @click="modelAdvancedOpen = !modelAdvancedOpen"
          >
            <el-icon class="model-advanced-arrow" :class="{ open: modelAdvancedOpen }"><ChevronRight /></el-icon>
            {{ t('settings.modelAdvanced') }}
          </button>
          <div v-show="modelAdvancedOpen" class="model-advanced-body">
            <div class="model-form-row">
              <el-form-item :label="t('settings.modelRequestTimeout')">
                <el-input-number v-model="modelForm.requestTimeoutSeconds" :min="1" :max="MAX_AI_REQUEST_TIMEOUT_SECONDS" :step="60" :precision="0" controls-position="right" />
                <span class="setting-desc" style="margin-left: 0.5rem">{{ t('tunnels.seconds') }}</span>
              </el-form-item>
              <el-form-item :label="t('settings.modelUserAgent')">
                <el-select v-model="modelForm.userAgent" style="width: 100%" filterable allow-create>
                  <el-option
                    v-for="ua in USER_AGENT_PRESETS"
                    :key="ua.value"
                    :label="ua.label"
                    :value="ua.value"
                  />
                </el-select>
              </el-form-item>
            </div>
            <div class="model-form-row">
              <el-form-item :label="t('conn.proxy')">
                <div class="inline-add-row">
                  <el-select v-model="modelForm.proxyId" clearable filterable style="flex: 1; min-width: 0" :placeholder="t('settings.modelProxyPlaceholder')">
                    <el-option :label="t('conn.proxySystemOption')" value="system" />
                    <el-option
                      v-for="p in proxyStore.proxies"
                      :key="p.id"
                      :label="`${p.name} (${p.kind} ${p.host}:${p.port})`"
                      :value="p.id"
                      :disabled="p.enabled === false"
                    />
                  </el-select>
                  <el-button class="inline-add-btn" :title="t('conn.newProxy')" @click="modelProxyDialogVisible = true">
                    <Plus :size="'0.875rem'" />
                  </el-button>
                </div>
              </el-form-item>
              <el-form-item v-if="modelForm.protocol !== 'chatgpt' && modelForm.protocol !== 'copilot'" :label="t('settings.modelSessionHeader')">
                <el-input v-model="modelForm.sessionHeader" :placeholder="t('settings.modelSessionHeaderPlaceholder')" />
              </el-form-item>
            </div>
          </div>
        </div>
        <div v-if="testResult != null || testError" class="model-test-result">
          <span v-if="testResult != null" :class="testResult ? 'test-ok' : 'test-fail'">
            {{ testResult ? t('settings.testSuccess') : t('settings.testFailed') }}
          </span>
          <span v-if="testError" class="model-dialog-test-error">{{ testError }}</span>
        </div>
      </el-form>
      <template #footer>
        <div class="model-dialog-footer">
          <el-button :loading="testingConnection" @click="testConnection">
            {{ t('settings.testConnection') }}
          </el-button>
          <div class="model-dialog-footer-right">
            <el-button @click="showModelForm = false">{{ t('common.cancel') }}</el-button>
            <el-button type="primary" @click="saveModel">{{ t('common.save') }}</el-button>
          </div>
        </div>
      </template>
    </el-dialog>

    <!-- Quick-create proxy from the model form's "+" button; must live outside
         the per-category v-if sections so it renders on the AI tab too. -->
    <ProxyEditDialog v-model:visible="modelProxyDialogVisible" :proxy="null" @saved="onModelProxySaved" />

    <!-- Sync dialogs -->
    <AddRepoDialog />
    <EditRepoDialog />
    <ChangePasswordDialog />
    <DeleteRepoDialog />
    <CustomThemeEditor v-model="themeEditorVisible" :source-theme-id="themeEditorSourceId" />
    <HighlightColorsDialog v-model:visible="highlightColorsDialogVisible" />

    <!-- Config dialogs -->
    <DataDirDialog v-model:visible="dataDirVisible" :first-run="false" @done="onDataDirChange" />

    <el-dialog append-to-body v-model="showSetupMaster" :title="t('config.setupMasterTitle')" width="27.5rem">
      <el-form label-width="6.25rem" class="settings-form" @submit.prevent="doSetupMaster">
        <el-form-item :label="t('encrypt.password')">
          <el-input v-model="setupPw" type="password" show-password />
        </el-form-item>
        <el-form-item :label="t('encrypt.confirm')">
          <el-input v-model="setupPw2" type="password" show-password />
        </el-form-item>
      </el-form>
      <div v-if="setupError" class="form-error">{{ setupError }}</div>
      <template #footer>
        <el-button @click="showSetupMaster = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="setupSubmitting" @click="doSetupMaster">{{ t('common.confirm') }}</el-button>
      </template>
    </el-dialog>

    <el-dialog append-to-body v-model="showVerifyMaster" :title="t('config.verifyMasterTitle')" width="27.5rem">
      <el-form label-width="6.25rem" class="settings-form" @submit.prevent="doVerifyMaster">
        <el-form-item :label="t('config.verifyCurrentPassword')">
          <div class="verify-field">
            <el-input v-model="verifyPw" type="password" show-password />
            <div class="switch-mode-hint">{{ t('config.verifyCurrentHint') }}</div>
          </div>
        </el-form-item>
      </el-form>
      <div v-if="verifyError" class="form-error">{{ verifyError }}</div>
      <template #footer>
        <el-button @click="showVerifyMaster = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="verifySubmitting" @click="doVerifyMaster">{{ t('common.confirm') }}</el-button>
      </template>
    </el-dialog>

    <el-dialog append-to-body v-model="showChangePassword" :title="t('config.changePassword')" width="27.5rem">
      <el-form label-width="6.25rem" class="settings-form" @submit.prevent="doChangePassword">
        <el-form-item :label="t('config.oldPassword')">
          <el-input v-model="oldPw" type="password" show-password />
        </el-form-item>
        <el-form-item :label="t('config.newPassword')">
          <el-input v-model="newPw" type="password" show-password />
        </el-form-item>
        <el-form-item :label="t('encrypt.confirm')">
          <el-input v-model="newPw2" type="password" show-password />
        </el-form-item>
      </el-form>
      <div v-if="changePwError" class="form-error">{{ changePwError }}</div>
      <template #footer>
        <el-button @click="showChangePassword = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="changePwSubmitting" @click="doChangePassword">{{ t('common.confirm') }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, watch, computed, onMounted, onUnmounted, onActivated } from 'vue'
import { Settings, Monitor, MessageCircleMore, Info, RefreshCw, Pencil, Copy, Trash2, Globe, Keyboard, Plus, BookOpen, Wrench, SquareSlash, FolderOpen, Key, Network, ArrowRightLeft, ChevronLeft, ChevronRight, ChevronDown, Plug, Server, HardDrive, DatabaseCheck, Database, Moon, Sun, X, Check, Bot } from '@lucide/vue'
import { msg } from '../services/message'
import { writeClipboard } from '../composables/useClipboardWrite'
import { isWebServerMode, openExternalUrl, pickAndStageLocalFileInBrowser } from '../services/webSftpBridge'

// Headless server deployments hide OS-bound features (window controls,
// MCP server exposure); resolve once at setup and reuse in templates.
const webServerMode = ref(false)
isWebServerMode().then((v) => { webServerMode.value = v })
import { FetchModels, ChatCompletion, GetChatGPTAccounts, SignInWithChatGPT, DisconnectChatGPTAccount, GetCopilotAccounts, BeginCopilotSignIn, CompleteCopilotSignIn, DisconnectCopilotAccount, GetPlatform, GetAllFonts, GetDefaultSessionLogDir, OpenDirectoryDialog, OpenFileDialogFiltered, SetBackgroundImage, ClearBackgroundImage, GetBackgroundImage, RelaunchApp, ListExternalEditors, GenerateMCPTokenWithScope, RevokeMCPToken, ListMCPTokens, GetMCPStatus, ListMCPClients, SaveMCPClient, UpdateMCPClient, RemoveMCPClient, TestMCPClient, MCPClientStatuses } from '../../bindings/github.com/ys-ll/uniterm/app'
import { GetLoginStartup, SetLoginStartup } from '../../bindings/github.com/ys-ll/uniterm/app'
import { useSettingsStore } from '../stores/settingsStore'
import { useSyncStore, SYNC_FILE_ITEMS, LEGACY_SCOPE } from '../stores/syncStore'
import { useLocalStateStore } from '../stores/localStateStore'
import { useUpdateCheck } from '../composables/useUpdateCheck'
import { useI18n, locale } from '../i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { FONT_OPTIONS, FONT_WEIGHT_OPTIONS, LANGUAGE_OPTIONS, DEFAULT_KEYBOARD, DEFAULT_SETTINGS, SHORTCUT_LABELS, USER_AGENT_PRESETS, FOLLOW_APP_THEME, CURSOR_STYLES, TIMESTAMP_FORMATS, effectiveModelNames } from '../types/settings'
import { formatFontFamily, normalizeFontFamilyValue, normalizeOptionalFontFamilyValue } from '../utils/formatFontFamily'
import { backendErrorText } from '../utils/backendError'
import { getShellLabel as getShellLabelBase } from '../utils/shellLabel'
import SkillsManager from './SkillsManager.vue'
import Menu from './Menu.vue'
import MenuItem from './MenuItem.vue'
import MenuSubmenu from './MenuSubmenu.vue'
import MenuDivider from './MenuDivider.vue'
import CommandsManager from './CommandsManager.vue'
import GitHubLogo from './icons/GitHubLogo.vue'
import GiteeLogo from './icons/GiteeLogo.vue'
import type { AIModelConfig, ShortcutAction, KeyBinding, KeyboardSettings, ThemeColorPreset } from '../types/settings'
import { THEME_COLOR_PRESETS, getPresetSwatchColor, colorToHue, hueToColor } from '../utils/themePresets'
import LanguageGlyph from './icons/LanguageGlyph.vue'
import { DEFAULT_AI_REQUEST_TIMEOUT_SECONDS, MAX_AI_REQUEST_TIMEOUT_SECONDS, normalizeAIRequestTimeoutSeconds } from '../types/settings'
import { DEFAULT_MCP_SETTINGS } from '../types/mcp'
import type { MCPStatus, MCPTokenView } from '../types/mcp'
import MCPSetupDialog from './MCPSetupDialog.vue'
import { useTerminalThemeOptions } from '../composables/useTerminalThemeOptions'
import { uninstallGlobalListener, installGlobalListener, formatKeyBinding, digitModifierCollides, digitModifierFlagsEqual, TAB_DEFAULT_FLAGS, PANEL_DEFAULT_FLAGS, setRebinding } from '../composables/useKeyboardShortcuts'
import AddRepoDialog from './AddRepoDialog.vue'
import EditRepoDialog from './EditRepoDialog.vue'
import ChangePasswordDialog from './ChangePasswordDialog.vue'
import DeleteRepoDialog from './DeleteRepoDialog.vue'
import CustomThemeEditor from './CustomThemeEditor.vue'
import HighlightColorsDialog from './HighlightColorsDialog.vue'
import DataDirDialog from './DataDirDialog.vue'
import IdentityEditDialog from './IdentityEditDialog.vue'
import ProxyEditDialog from './ProxyEditDialog.vue'
import JdbcPluginEditDialog from './JdbcPluginEditDialog.vue'
import { JdbcGetEnv, JdbcListJars, JdbcGetPlugins, JdbcDeletePlugin, JdbcOpenPluginDir } from '../../bindings/github.com/ys-ll/uniterm/app'
import { brandIcon, setJDBCPluginLabels } from '../utils/connectionTypes'
import { AI_BRAND_ICON_OPTIONS, aiBrandIcon } from '../utils/aiBrandIcons'
// Local shape of the backend DriverJar scan result (bindings models are JS-only).
interface JdbcDriverJar { file: string; path: string; size: number; classes: string[]; error?: string }
import TunnelEditDialog from './TunnelEditDialog.vue'
import { useCredentialStore } from '../stores/credentialStore'
import { useFeaturesStore } from '../stores/featuresStore'
import { useIdentityStore } from '../stores/identityStore'
import { useProxyStore } from '../stores/proxyStore'
import { useTunnelStore } from '../stores/tunnelStore'
import { useTunnelCredentials } from '../composables/useTunnelCredentials'
import type { Tunnel, TunnelMode } from '../stores/tunnelStore'
import type { Identity } from '../types/identity'
import { Browser, Events } from '@wailsio/runtime'
import { isMobilePlatform, supportsLocalTerminal } from '../utils/platform'
import type { Proxy } from '../types/proxy'
import { uiPx } from '../utils/uiScale'

const settingsStore = useSettingsStore()

// Theme-color presets: swatch previews follow the resolved dark/light base so
// the dots match the palette a click will generate.
const themeColorMode = computed<'dark' | 'light'>(() =>
  settingsStore.resolvedAppTheme === 'light' ? 'light' : 'dark'
)
const activeThemeColorPreset = computed(() =>
  THEME_COLOR_PRESETS.find(p => p.id === settingsStore.settings.themeColorPreset) || THEME_COLOR_PRESETS[0]
)
function themeSwatchColor(id: ThemeColorPreset) {
  return id === 'default' ? '' : getPresetSwatchColor(id, themeColorMode.value)
}
const activeThemeColorPresetLabelKey = computed(() =>
  settingsStore.settings.themeColorPreset === 'custom'
    ? 'settings.themeColorCustom'
    : activeThemeColorPreset.value.labelKey
)
function selectThemeColor(id: ThemeColorPreset) {
  if (settingsStore.settings.themeColorPreset === id) return
  settingsStore.settings.themeColorPreset = id
  settingsStore.save()
}
const customThemeHue = computed(() => colorToHue(settingsStore.settings.themeCustomColor))
function onCustomHueInput(e: Event) {
  settingsStore.settings.themeCustomColor = hueToColor(Number((e.target as HTMLInputElement).value))
  settingsStore.settings.themeColorPreset = 'custom'
}
function onCustomHueChange() {
  settingsStore.save()
}
const syncStore = useSyncStore()
const updateCheck = useUpdateCheck()
const localStateStore = useLocalStateStore()
const { t } = useI18n()
const { resolveTunnelCredentials } = useTunnelCredentials()
// Mobile (android/ios) has no OS window, no mouse, no local shell and a
// system-managed data dir — settings that only make sense on the desktop are
// hidden there via `v-if="!isMobile"` / category filtering below.
const isMobile = isMobilePlatform()

async function onGitBashPathChange() {
  await settingsStore.save()
  await settingsStore.refreshAvailableShells()
}
const platform = ref('')
const loginStartup = ref<{ enabled: boolean; startInTray: boolean }>()
const loginStartupSaving = ref(false)
const rememberedStartInTray = ref(false)

watch([platform, webServerMode, () => settingsStore.activeCategory], async ([os, web, category]) => {
  if (os !== 'windows' || web || category !== 'basic' || loginStartup.value) return
  try {
    const state = await GetLoginStartup()
    loginStartup.value = state
    rememberedStartInTray.value = state.startInTray
  } catch (error) {
    msg.error(backendErrorText(error))
  }
})

async function updateLoginStartup(enabled: boolean, startInTray: boolean) {
  if (loginStartupSaving.value) return
  loginStartupSaving.value = true
  const effectiveStartInTray = enabled ? startInTray : rememberedStartInTray.value
  try {
    await SetLoginStartup(enabled, effectiveStartInTray)
    if (enabled) rememberedStartInTray.value = effectiveStartInTray
    loginStartup.value = { enabled, startInTray: rememberedStartInTray.value }
  } catch (error) {
    msg.error(backendErrorText(error))
  } finally {
    loginStartupSaving.value = false
  }
}

const isMac = computed(() => platform.value === 'darwin')

// Editors detected on this host (from the backend). The dropdown shows exactly
// these; empty means no editor was found installed, so nothing is listed.
const detectedEditors = ref<{ label: string; value: string }[]>([])

// ── Config management (data dir + encryption mode) ──
const credStore = useCredentialStore()
const features = useFeaturesStore()
const dataDirVisible = ref(false)
const showSetupMaster = ref(false)
const showVerifyMaster = ref(false)
const showChangePassword = ref(false)

const dataDirTypeLabel = computed(() => {
  if (!credStore.dataDirInfo.dataDir) return t('config.notSet')
  switch (credStore.dataDirInfo.type) {
    case 'default': return t('dataDir.default')
    case 'portable': return t('dataDir.portable')
    case 'custom': return t('dataDir.custom')
    default: return t('config.notSet')
  }
})

function openDataDirChange() {
  dataDirVisible.value = true   // reuse DataDirDialog (change mode: migrate checkbox visible)
}
function onDataDirChange(restart: boolean) {
  if (restart) {
    RelaunchApp()
  }
}
async function openChangePassword() { showChangePassword.value = true }

// Encryption-mode dropdown. The select mirrors the live mode; choosing a
// different option reverts immediately and opens the matching directional
// dialog instead. modeSelect only advances after a successful switch (via the
// watch below), so cancelling a dialog leaves the dropdown unchanged.
const modeSelect = ref<string>('')
watch(() => credStore.status.mode, (m) => { modeSelect.value = m || '' }, { immediate: true })

function onModeChange(val: string) {
  modeSelect.value = credStore.status.mode || ''  // revert until the switch actually lands
  if (!val || val === credStore.status.mode) return
  if (credStore.status.mode === '') {
    // No credentials configured yet: no existing password to verify.
    if (val === 'keychain') doSetupKeychain()
    else showSetupMaster.value = true
    return
  }
  if (val === 'master-password') showSetupMaster.value = true
  else showVerifyMaster.value = true
}

// keychain → master-password (or first-run master-password): configure a new password.
const setupPw = ref(''); const setupPw2 = ref('')
const setupError = ref(''); const setupSubmitting = ref(false)
watch(showSetupMaster, (v) => { if (v) { setupPw.value = ''; setupPw2.value = ''; setupError.value = '' } })
// Drop a stale error (e.g. "Passwords do not match") once the user edits.
watch([setupPw, setupPw2], () => { setupError.value = '' })

async function doSetupMaster() {
  if (setupSubmitting.value) return
  setupError.value = ''
  if (!setupPw.value) { setupError.value = t('encrypt.passwordRequired'); return }
  if (setupPw.value !== setupPw2.value) { setupError.value = t('encrypt.mismatch'); return }
  setupSubmitting.value = true
  try {
    if (credStore.status.mode === '') await credStore.setup('master-password', setupPw.value)
    else await credStore.switchMode('master-password', setupPw.value)
    showSetupMaster.value = false
    msg.success(t('config.switchDone'))
  } catch (e: any) { setupError.value = backendErrorText(e) }
  finally { setupSubmitting.value = false }
}

// master-password → keychain: verify the current master password once.
const verifyPw = ref('')
const verifyError = ref(''); const verifySubmitting = ref(false)
watch(showVerifyMaster, (v) => { if (v) { verifyPw.value = ''; verifyError.value = '' } })

async function doVerifyMaster() {
  if (verifySubmitting.value) return
  verifyError.value = ''
  if (!verifyPw.value) { verifyError.value = t('encrypt.passwordRequired'); return }
  verifySubmitting.value = true
  try {
    await credStore.switchMode('keychain', verifyPw.value)
    showVerifyMaster.value = false
    msg.success(t('config.switchDone'))
  } catch (e: any) { verifyError.value = backendErrorText(e) }
  finally { verifySubmitting.value = false }
}

// first-run / unconfigured → keychain: no password needed.
async function doSetupKeychain() {
  try {
    await credStore.setup('keychain', '')
    msg.success(t('config.switchDone'))
  } catch (e: any) { msg.error(backendErrorText(e)) }
}

const oldPw = ref(''); const newPw = ref(''); const newPw2 = ref('')
const changePwError = ref(''); const changePwSubmitting = ref(false)

// Clear fields each time the dialog opens so a previous password isn't shown.
watch(showChangePassword, (v) => {
  if (v) {
    oldPw.value = ''
    newPw.value = ''
    newPw2.value = ''
    changePwError.value = ''
  }
})

// Drop a stale error once the user edits any of the fields.
watch([oldPw, newPw, newPw2], () => { changePwError.value = '' })

async function doChangePassword() {
  if (changePwSubmitting.value) return
  changePwError.value = ''
  if (!oldPw.value || !newPw.value) { changePwError.value = t('config.oldPassword') + ' / ' + t('config.newPassword'); return }
  if (newPw.value !== newPw2.value) { changePwError.value = t('encrypt.mismatch'); return }
  changePwSubmitting.value = true
  try {
    await credStore.changeMasterPassword(oldPw.value, newPw.value)
    showChangePassword.value = false
    msg.success(t('config.changeDone'))
  } catch (e: any) { changePwError.value = backendErrorText(e) }
  finally { changePwSubmitting.value = false }
}

function openEditRepo() {
  syncStore.showEditRepo = true
}

// WebDAV configure leaves repoUrl empty, so "configured" depends on backend.
const isSyncConfigured = computed(() =>
  syncStore.config.backend !== 'git'
    ? !!syncStore.config.remote?.server
    : !!syncStore.config.repoUrl
)

async function handleSyncNow() {
  const result = await syncStore.doSync()
  if (!result) {
    msg.error(syncStore.lastResult || t('settings.syncFailed'))
    return
  }
  if (result.direction === 3) {
    return  // conflict — handled by SyncConflictDialog
  }
  msg.success(result.message || t('settings.syncSuccess'))
}

async function handleAutoSyncToggle() {
  try {
    await syncStore.saveConfig()
  } catch (e) {
    console.error('Failed to save auto sync toggle:', e)
  }
}

// nil scope = legacy default: the always-on set only, opt-in entries
// (settings/skills/commands/mcp_clients) unchecked — shared with the store
// so the picker can never disagree with syncStore's mirror of the backend.
const syncScopeModel = computed<string[]>({
  get: () => syncStore.config.syncScope ?? LEGACY_SCOPE,
  set: (v) => { syncStore.config.syncScope = v },
})

// An empty selection would persist as [] which the backend resolves back to
// the legacy default — the UI would show nothing syncing while the device
// syncs all legacy files. Keep the last non-empty selection instead.
const lastValidScope = ref<string[]>([...syncScopeModel.value])
// Track the store reactively: loadConfig (and any future store reset) replaces
// config.value asynchronously after setup, so a one-time snapshot could go stale.
watch(() => syncStore.config.syncScope, (v) => {
  if (v && v.length) lastValidScope.value = [...v]
})

async function handleScopeChange(v: string[]) {
  if (v.length === 0) {
    syncStore.config.syncScope = [...lastValidScope.value]
    msg.warning(t('settings.syncScopeEmpty'))
    return
  }
  lastValidScope.value = [...v]
  try {
    await syncStore.saveConfig()
  } catch (e) {
    console.error('Failed to save sync scope:', e)
  }
}

async function handleCheckUpdate() {
  await updateCheck.checkForUpdate(true)
}

syncStore.loadConfig()

// ── Terminal fonts ──
// Single source: GetAllFonts returns every installed family with its mono
// flag (the bundled JetBrains Mono Variable is pinned first). The per-select
// "monospace only" checkbox (inside each dropdown) filters this client-side.
const allFonts = ref<{ Name: string; IsMono: boolean }[]>([])
const firstMonoOnly = ref(true)
const secondMonoOnly = ref(true)

const toFontOption = (name: string) => ({ label: name, value: name })
const fontOptions = computed(() =>
  allFonts.value.length > 0
    ? allFonts.value.filter(f => !firstMonoOnly.value || f.IsMono).map(f => toFontOption(f.Name))
    : FONT_OPTIONS
)
const secondFontOptions = computed(() =>
  allFonts.value.length > 0
    ? allFonts.value.filter(f => !secondMonoOnly.value || f.IsMono).map(f => toFontOption(f.Name))
    : FONT_OPTIONS
)

// ── UI fonts ──
// Same source as the terminal fonts but unfiltered: interface fonts are not
// limited to monospace faces. Falls back to common UI faces when the OS list
// is unavailable (matches the --font-ui default stack's families).
const UI_FONT_FALLBACK_OPTIONS = [
  'Microsoft YaHei',
  'PingFang SC',
  'Noto Sans CJK SC',
  'Segoe UI',
  'Helvetica Neue',
  'Arial',
]
const uiFontOptions = computed(() =>
  allFonts.value.length > 0 ? allFonts.value.map(f => f.Name) : UI_FONT_FALLBACK_OPTIONS
)
// Quote spaced family names so the option previews as a single family.
const uiFontPreview = (name: string) => (/\s/.test(name) ? `"${name}"` : name)

// Monospace subset for the UI mono font picker. Filtered by the OS-reported
// IsMono flag; when filtering empties the list (mis-detected fonts) or the
// OS list is unavailable, fall back to the unfiltered list so the picker
// never goes blank. Includes the bundled default so '' (Default) has a
// visible counterpart.
const uiMonoFontOptions = computed(() => {
  const names = allFonts.value.length > 0 ? allFonts.value.map(f => f.Name) : UI_FONT_FALLBACK_OPTIONS
  const mono = allFonts.value.filter(f => f.IsMono).map(f => f.Name)
  return mono.length > 0 ? mono : names
})

const { terminalThemeGroups, isCustomTheme } = useTerminalThemeOptions()

const cursorStyleOptions = CURSOR_STYLES

const highlightColorsDialogVisible = ref(false)

const themeEditorVisible = ref(false)
const themeEditorSourceId = ref<string | undefined>(undefined)
function openThemeEditor(sourceThemeId?: string) {
  themeEditorSourceId.value = sourceThemeId
  themeEditorVisible.value = true
}

// ── Sidebar collapse ──
// The category sidebar (11.25rem) pushes the settings panel off-screen on
// narrow windows (phone portrait). Collapse to icons-only below the width
// where the expanded layout stops fitting; the button toggles it manually
// and the auto rule re-applies whenever the window crosses the threshold.
const settingsTabRef = ref<HTMLElement | null>(null)
// Estimate the collapse decision from the window width so the very first
// paint is already correct — the element itself is not measurable before
// mount, and a post-mount correction is what reads as a "slide-in".
const sidebarCollapsed = ref(
  window.innerWidth < 42 * parseFloat(getComputedStyle(document.documentElement).fontSize)
)
// Suppress the width transition until the first post-mount correction has
// landed, covering the case where the estimate above was off (docked
// sidebars make the tab narrower than the window).
const sidebarAnimReady = ref(false)
// Below the same threshold the side-by-side setting cards (info + fixed-width
// control) cannot fit either, so the panel stacks them vertically.
const isNarrow = ref(false)

function updateSidebarCollapse() {
  const el = settingsTabRef.value
  if (!el) return
  const rem = parseFloat(getComputedStyle(document.documentElement).fontSize)
  // Expanded layout needs ~13.1rem sidebar + ~29rem panel => 42rem minimum.
  isNarrow.value = el.clientWidth < 42 * rem
  sidebarCollapsed.value = isNarrow.value
}

let sidebarResizeObserver: ResizeObserver | null = null

onMounted(() => {
  updateSidebarCollapse()
  requestAnimationFrame(() => {
    requestAnimationFrame(() => sidebarAnimReady.value = true)
  })
  if (settingsTabRef.value) {
    sidebarResizeObserver = new ResizeObserver(updateSidebarCollapse)
    sidebarResizeObserver.observe(settingsTabRef.value)
  }
})

onUnmounted(() => {
  sidebarResizeObserver?.disconnect()
  sidebarResizeObserver = null
})

// <KeepAlive> detaches the tab while another one is shown, and the browser
// drops scroll offsets with it. The DOM is already detached by the time
// onDeactivated runs, so record the offsets while the user scrolls.
const settingsPanelRef = ref<HTMLElement | null>(null)
const scrollTops = new Map<HTMLElement, number>()

function rememberScroll(event: Event) {
  const el = event.target as HTMLElement
  scrollTops.set(el, el.scrollTop)
}

// An offset belongs to the category it was recorded in: don't carry it over
// when the category is changed from outside while the tab is hidden.
watch(() => settingsStore.activeCategory, () => {
  if (settingsPanelRef.value) scrollTops.delete(settingsPanelRef.value)
})

onActivated(() => {
  scrollTops.forEach((top, el) => { el.scrollTop = top })
})

// The tab lives inside <KeepAlive>: re-opening it re-attaches the DOM, which
// fires the ResizeObserver and can flip the collapsed decision while the
// width transition is already enabled. Re-suppress the transition across
// each re-activation so the correction lands instantly, without sliding.
onActivated(() => {
  sidebarAnimReady.value = false
  updateSidebarCollapse()
  requestAnimationFrame(() => {
    requestAnimationFrame(() => sidebarAnimReady.value = true)
  })
})

// ── MCP server (external AI agents) ─────────────────────────────
// Config round-trips through localStateStore.state.mcp (Go struct
// store.LocalState.MCP) — per device, never synced; tokens live in
// mcp.json via the app bindings. Token creation opens the setup wizard
// dialog (token + per-client onboarding snippets) instead of expanding
// blocks inline.
const mcp = reactive({ ...DEFAULT_MCP_SETTINGS })
const mcpPort = ref(DEFAULT_MCP_SETTINGS.port || 61207)
const mcpStatus = ref<MCPStatus>({ running: false, port: 0 })
const mcpSaving = ref(false)
const mcpTokens = ref<MCPTokenView[]>([])
const newTokenName = ref('')
const newTokenScope = ref<'full' | 'read'>('full')
const mcpAllowedHostsText = ref('')
const mcpAllowedOriginsText = ref('')
const mcpTokenCreated = ref('')
const mcpSetupVisible = ref(false)

function parseMcpList(value: string): string[] {
  return value.split(/[\s,;]+/).map((item) => item.trim()).filter(Boolean)
}

// Mirror persisted settings into the reactive form once loaded.
watch(() => localStateStore.state.mcp, (v) => {
  if (v) {
    Object.assign(mcp, DEFAULT_MCP_SETTINGS, v)
    mcp.maxConcurrentCommands = normalizeMcpConcurrency(v.maxConcurrentCommands)
    mcpPort.value = v.port || 61207
    mcp.allowedOrigins = [...(v.allowedOrigins || [])]
    mcpAllowedOriginsText.value = (v.allowedOrigins || []).join(', ')
    mcp.allowedHosts = [...(v.allowedHosts || [])]
    mcpAllowedHostsText.value = (v.allowedHosts || []).join(', ')
  }
}, { immediate: true })

async function refreshMcpState() {
  try { mcpStatus.value = await GetMCPStatus() } catch { mcpStatus.value = { running: false, port: 0 } }
  try { mcpTokens.value = (await ListMCPTokens()) || [] } catch { mcpTokens.value = [] }
}

function normalizeMcpConcurrency(value: number | undefined): number {
  if (!Number.isFinite(value) || !value || value < 1) return 8
  return Math.min(64, Math.floor(value))
}

async function saveMcp() {
  mcp.maxConcurrentCommands = normalizeMcpConcurrency(mcp.maxConcurrentCommands)
  mcpSaving.value = true
  try {
    await localStateStore.update({
      mcp: {
        enabled: mcp.enabled,
        allowRemote: mcp.allowRemote ?? false,
        port: mcpPort.value,
        policy: mcp.policy,
        execMode: mcp.execMode || 'background',
        focusNewTab: mcp.focusNewTab ?? false,
        maxConcurrentCommands: mcp.maxConcurrentCommands,
        allowedHosts: parseMcpList(mcpAllowedHostsText.value),
        allowedOrigins: parseMcpList(mcpAllowedOriginsText.value),
      },
    })
    mcp.allowedHosts = parseMcpList(mcpAllowedHostsText.value)
    mcp.allowedOrigins = parseMcpList(mcpAllowedOriginsText.value)
    await refreshMcpState()
  } finally {
    mcpSaving.value = false
  }
}

// Turning remote access on exposes the HTTP endpoint on every interface in
// cleartext, so confirm the risk before saving; cancelling reverts the switch.
async function onAllowRemoteChange(value: string | number | boolean) {
  if (Boolean(value)) {
    try {
      await ElMessageBox.confirm(
        t('settings.mcpAllowRemoteConfirm'),
        t('settings.mcpAllowRemoteConfirmTitle'),
        {
          type: 'warning',
          confirmButtonText: t('settings.mcpAllowRemoteConfirmOk'),
          cancelButtonText: t('common.cancel'),
        }
      )
    } catch {
      mcp.allowRemote = false
      return
    }
  }
  await saveMcp()
}

async function generateToken() {
  const name = newTokenName.value.trim()
  if (!name) { msg.error(t('settings.mcpTokenName')); return }
  try {
    const token = await GenerateMCPTokenWithScope(name, newTokenScope.value)
    mcpTokenCreated.value = token
    newTokenName.value = ''
    newTokenScope.value = 'full'
    mcpSetupVisible.value = true
    refreshMcpState()
  } catch (e: any) {
    msg.error(backendErrorText(e))
  }
}

// A token's plaintext exists only until the setup dialog closes; the wizard
// cannot be reopened for an old token (hash-only storage) — regenerate it.
function onMcpSetupClose() {
  mcpSetupVisible.value = false
  mcpTokenCreated.value = ''
}

async function revokeToken(name: string) {
  try {
    await ElMessageBox.confirm(
      t('settings.mcpRevokeConfirm', { name }),
      t('settings.mcpRevoke')
    )
  } catch {
    return // user cancelled
  }
  try {
    await RevokeMCPToken(name)
    if (mcpTokens.value.length === 1 && mcpTokens.value[0].name === name) mcpTokenCreated.value = ''
    refreshMcpState()
  } catch (e: any) {
    msg.error(backendErrorText(e))
  }
}

onMounted(refreshMcpState)

// ── MCP client (uniTerm connects to external servers) ──────────
// List persisted in mcp_clients.json via app bindings; live health comes from
// MCPClientStatuses. Separate from the MCP server block above.
interface MCPClientForm {
  name: string
  transport: string
  command: string
  url: string
  headersText: string
  enabled: boolean
}
const mcpClients = ref<any[]>([])
const mcpClientHealth = ref<Record<string, { connected: boolean; tools: number; error: string }>>({})
const mcpClientTransports = [
  { value: 'streamable-http', label: 'settings.mcpClientTransportHttp', description: 'settings.mcpClientTransportHttpDesc' },
  { value: 'stdio', label: 'settings.mcpClientTransportStdio', description: 'settings.mcpClientTransportStdioDesc' },
  { value: 'sse', label: 'settings.mcpClientTransportSse', description: 'settings.mcpClientTransportSseDesc' },
]

function mcpClientTransportLabel(value: string): string {
  const option = mcpClientTransports.find(option => option.value === value)
  return option ? t(option.label) : value
}
const mcpClientForm = reactive<MCPClientForm>({
  name: '', transport: 'streamable-http', command: '', url: '', headersText: '', enabled: true,
})

const showMcpClientForm = ref(false)
const mcpClientSaving = ref(false)
const mcpClientTesting = ref(false)
const editingMcpClient = ref<any | null>(null)
const mcpClientNameExists = computed(() => mcpClients.value.some(c => c.name === mcpClientForm.name.trim() && c.name !== editingMcpClient.value?.name))
const canAddMcpClient = computed(() => !!mcpClientForm.name.trim() && !mcpClientNameExists.value && !!(
  mcpClientForm.transport === 'stdio' ? mcpClientForm.command.trim() : mcpClientForm.url.trim()
))

function formatMcpCommand(c: any): string {
  return [c.command || '', ...(c.args || [])].map((part: string) => {
    if (part && !/[\s"']/.test(part)) return part
    if (!part.includes("'")) return "'" + part + "'"
    return '"' + part.replace(/"/g, '\\"') + '"'
  }).join(' ')
}

function mcpClientEndpoint(c: any): string {
  return c.transport === 'stdio' ? formatMcpCommand(c) : c.url || ''
}

function openMcpClientForm(client?: any) {
  editingMcpClient.value = client ? { ...client } : null
  Object.assign(mcpClientForm, client ? {
    name: client.name, transport: client.transport, command: formatMcpCommand(client), url: client.url || '',
    headersText: Object.keys(client.headers || {}).length ? JSON.stringify(client.headers, null, 2) : '', enabled: client.enabled,
  } : { name: '', transport: 'streamable-http', command: '', url: '', headersText: '', enabled: true })
  showMcpClientForm.value = true
}

function mcpClientStatus(name: string) {
  return mcpClientHealth.value[name]
}

async function refreshMcpClients() {
  try {
    mcpClients.value = (await ListMCPClients()) || []
  } catch { mcpClients.value = [] }
  try {
    const statuses = (await MCPClientStatuses()) || []
    const map: Record<string, { connected: boolean; tools: number; error: string }> = {}
    for (const s of statuses) map[s.name] = { connected: s.connected, tools: s.tools, error: s.error || '' }
    mcpClientHealth.value = map
  } catch { /* health optional */ }
}

// A sync pull may rewrite mcp_clients.json — refresh the list and health
// view when it lands.
const unsubMcpClientsChanged = Events.On('store:mcpClients:changed', () => { void refreshMcpClients() })
onUnmounted(() => { unsubMcpClientsChanged() })

async function saveMcpClient(c: any) {
  try {
    await SaveMCPClient({ ...c, headers: parseHeaders(c) })
    refreshMcpClients()
  } catch (e: any) {
    msg.error(backendErrorText(e))
  }
}

function mcpClientFormConfig() {
  const isStdio = mcpClientForm.transport === 'stdio'
  const original = editingMcpClient.value
  const tokens = !isStdio ? [] : original && mcpClientForm.command === formatMcpCommand(original)
    ? [original.command, ...(original.args || [])] : splitCommandLine(mcpClientForm.command)
  const cfg = {
    ...editingMcpClient.value,
    name: mcpClientForm.name.trim(),
    transport: mcpClientForm.transport,
    command: tokens[0] ?? '',
    args: tokens.slice(1),
    url: isStdio ? '' : mcpClientForm.url.trim(),
    headers: isStdio ? original?.headers || {} : parseHeaders(mcpClientForm),
    enabled: mcpClientForm.enabled,
  }
  return cfg
}

async function submitMcpClient() {
  if (mcpClientSaving.value || mcpClientTesting.value || !canAddMcpClient.value) return
  mcpClientSaving.value = true
  try {
    const cfg = mcpClientFormConfig()
    if (editingMcpClient.value) await UpdateMCPClient(editingMcpClient.value.name, cfg)
    else await SaveMCPClient(cfg)
    await refreshMcpClients()
    showMcpClientForm.value = false
  } catch (e: any) {
    msg.error(backendErrorText(e))
  } finally {
    mcpClientSaving.value = false
  }
}

function parseHeaders(src: { headersText?: string; headers?: Record<string,string> }): Record<string, string> {
  const merged: Record<string, string> = { ...src.headers }
  const text = (src.headersText || '').trim()
  if (!text) return merged
  let parsed: unknown
  try { parsed = JSON.parse(text) } catch { throw new Error(t('settings.mcpClientHeadersInvalid')) }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed) || Object.values(parsed).some(v => typeof v !== 'string')) {
    throw new Error(t('settings.mcpClientHeadersInvalid'))
  }
  return { ...merged, ...parsed as Record<string, string> }
}

function splitCommandLine(command: string): string[] {
  const out: string[] = []
  let word = '', quote = '', started = false
  for (let i = 0; i < command.length; i++) {
    const char = command[i]
    if (quote) {
      if (char === quote) quote = ''
      else if (quote === '"' && char === '\\' && command[i + 1] === '"') word += command[++i]
      else word += char
    } else if (char === '"' || char === "'") {
      quote = char
      started = true
    } else if (/\s/.test(char)) {
      if (started) { out.push(word); word = ''; started = false }
    } else { word += char; started = true }
  }
  if (quote) throw new Error(t('settings.mcpClientCommandInvalid'))
  if (started) out.push(word)
  return out
}

async function testMcpClientForm() {
  if (mcpClientSaving.value || mcpClientTesting.value || !canAddMcpClient.value) return
  mcpClientTesting.value = true
  try {
    const cfg = mcpClientFormConfig()
    const tools = await TestMCPClient(cfg)
    msg.success(t('settings.mcpClientTestOk', { name: cfg.name, tools: tools.length }))
  } catch (e: any) {
    msg.error(backendErrorText(e))
  } finally {
    mcpClientTesting.value = false
  }
}

async function removeMcpClient(name: string) {
  try {
    await ElMessageBox.confirm(t('settings.mcpClientRemoveConfirm', { name }), t('settings.mcpClientRemove'))
  } catch { return }
  try {
    await RemoveMCPClient(name)
    refreshMcpClients()
  } catch (e: any) {
    msg.error(backendErrorText(e))
  }
}

onMounted(refreshMcpClients)
watch(() => settingsStore.activeCategory, category => {
  if (category === 'mcp-client') void refreshMcpClients()
})

onMounted(async () => {
  try {
    platform.value = await GetPlatform()
    if (modelForm.protocol === 'copilot' && copilotDesktopAvailable.value) {
      void loadCopilotAccounts()
    }
  } catch {
    platform.value = ''
  }
  // Populate the external-editor dropdown with editors actually installed on
  // this host; fall back to the curated presets if detection returns nothing.
  try {
    const editors = await ListExternalEditors()
    detectedEditors.value = (editors || []).map(e => ({ label: e.label, value: e.value }))
  } catch {
    detectedEditors.value = []
  }
  try {
    const fonts = await GetAllFonts()
    if (fonts && fonts.length > 0) {
      allFonts.value = fonts
      // Migrate a legacy full-stack fontFamily down to its bare family name so
      // it matches a dropdown option (and the new single-name default) — the
      // old stored value was a raw CSS stack this picker can't show cleanly.
      const names = new Set(allFonts.value.map(f => f.Name))
      const app = settingsStore.settings
      const terminal = app.terminal
      let changed = false

      const normalizedPrimary = normalizeFontFamilyValue(terminal.fontFamily, names)
      if (normalizedPrimary !== terminal.fontFamily) {
        terminal.fontFamily = normalizedPrimary
        changed = true
      }
      const normalizedFallback = normalizeOptionalFontFamilyValue(terminal.fallbackFont, names)
      if (normalizedFallback !== terminal.fallbackFont) {
        terminal.fallbackFont = normalizedFallback
        changed = true
      }
      for (const key of ['uiFontFamily', 'uiFallbackFont', 'uiMonoFontFamily'] as const) {
        const normalized = normalizeOptionalFontFamilyValue(app[key], names)
        if (normalized !== app[key]) {
          app[key] = normalized
          changed = true
        }
      }
      if (changed) {
        settingsStore.save()
      }
    }
  } catch {
    // Fall back to FONT_OPTIONS
  }
  try {
    defaultLogDir.value = await GetDefaultSessionLogDir()
  } catch {
    defaultLogDir.value = ''
  }
  try {
    await refreshBgPreview()
  } catch {
    // Ignore preview errors
  }
  try {
    await identityStore.load()
  } catch {
    // Ignore identity load errors
  }
  try {
    await proxyStore.load()
  } catch {
    // Ignore proxy load errors
  }
  try {
    await tunnelStore.load()
  } catch {
    // Ignore tunnel load errors
  }
})

// Session log directory: shown as placeholder when the setting is
// empty. Value comes from backend on mount and reflects the OS
// default plus any current override (so if the user cleared their
// override, the placeholder shows the fallback path).
const defaultLogDir = ref('')

// Default word separator for xterm's double-click selection; shown in
// the settings input as a placeholder so the user can see what to
// reset to.
const defaultWordSeparator = '\\ :;~`!@#$%^&*()=+|[]{}\'",<>?'

async function pickLogDir() {
  // Web server mode cannot return a server-side directory from the browser;
  // the path field stays editable but the native picker is hidden.
  if (webServerMode.value) {
    msg.info(t('web.dirPickerUnavailable'))
    return
  }
  try {
    const chosen = await OpenDirectoryDialog()
    if (chosen) {
      settingsStore.settings.terminal.sessionLogDir = chosen
      await settingsStore.save()
    }
  } catch (e: any) {
    msg.error(String(e?.message ?? e))
  }
}

async function pickZmodemDownloadDir() {
  if (webServerMode.value) {
    msg.info(t('web.dirPickerUnavailable'))
    return
  }
  try {
    const chosen = await OpenDirectoryDialog()
    if (chosen) {
      settingsStore.settings.terminal.zmodemDownloadDir = chosen
      await settingsStore.save()
    }
  } catch (e: any) {
    msg.error(String(e?.message ?? e))
  }
}

async function pickSftpDownloadDir() {
  if (webServerMode.value) {
    msg.info(t('web.dirPickerUnavailable'))
    return
  }
  try {
    const current = settingsStore.settings.terminal.sftpDownloadDir
    const chosen = await OpenDirectoryDialog(...(current ? [current] : []))
    if (chosen) {
      settingsStore.settings.terminal.sftpDownloadDir = chosen
      await settingsStore.save()
    }
  } catch (e: any) {
    msg.error(String(e?.message ?? e))
  }
}

watch(() => settingsStore.openCategory, (cat) => {
  if (cat && (cat === 'basic' || cat === 'terminal' || cat === 'ai' || cat === 'sync' || cat === 'about' || (cat === 'keyboard' && !isMobile) || cat === 'identities' || cat === 'proxies' || (cat === 'tunnels' && !webServerMode.value))) {
    settingsStore.activeCategory = cat
    settingsStore.openCategory = null
  }
})

// ── Keyboard rebinding ──
const rebindingAction = ref<ShortcutAction | null>(null)

// Capture mode for the modifier+digit tab/panel-switch rows: unlike
// per-action bindings, only the modifier flags are stored and `key` stays
// empty.
const rebindingTabSwitch = ref(false)
const rebindingPanelSwitch = ref(false)
const rebindingTrayHotkey = ref(false)

// Display grouping for the keyboard settings table: related shortcuts share
// a sub-heading so the long list stays scannable. The two digit-modifier
// rows are hardcoded in the 'tabs' section (custom edit/clear controls).
// Every ShortcutAction must appear exactly once.
// Computed (not a plain const): the web-mode filter for toggleTunnels must
// re-evaluate once isWebServerMode() resolves — at setup time it is still
// false even in a browser.
const shortcutCategories = computed<{ key: string; label: string; actions: ShortcutAction[] }[]>(() => [
  {
    key: 'tabs',
    label: 'shortcut.catTabs',
    actions: ['newConnection', 'nextTab', 'prevTab', 'navigatePrev', 'navigateNext', 'closePanel', 'duplicateSession', 'maximizePanel', 'lockAI'],
  },
  {
    key: 'sidebar',
    label: 'shortcut.catSidebar',
    actions: ['toggleSidebar', 'openQuickCommands', 'toggleNotes', 'focusAI', 'toggleFilePanel', 'toggleMonitor', ...(!webServerMode.value ? ['toggleTunnels'] : []), 'toggleHistory', 'toggleCommandSend', 'openSettings'],
  },
  {
    key: 'terminal',
    label: 'shortcut.catTerminal',
    actions: ['focusTerminal', 'copy', 'paste', 'interrupt', 'terminalSearch', 'zoomFontIn', 'zoomFontOut', 'toggleLineNumbers', 'toggleTimestamps', 'resetOutput', 'clearScrollback'],
  },
])

function bindingDisplay(action: ShortcutAction): string {
  const b = settingsStore.settings.keyboard[action]
  if (!b) return ''
  return formatKeyBinding(b, isMac.value)
}

// Actions without a DEFAULT_KEYBOARD entry are opt-in: their default is the
// cleared binding, so a set binding counts as non-default (the reset button
// shows) and reset clears it back to unbound.
const CLEARED_BINDING: KeyBinding = { ctrl: false, shift: false, alt: false, key: '' }

function isDefaultBinding(action: ShortcutAction): boolean {
  const current = settingsStore.settings.keyboard[action]
  const def = DEFAULT_KEYBOARD[action] ?? CLEARED_BINDING
  if (!current) return true
  return current.ctrl === def.ctrl && current.shift === def.shift
    && current.alt === def.alt && current.key === def.key
}

function resetBinding(action: ShortcutAction) {
  settingsStore.settings.keyboard = {
    ...settingsStore.settings.keyboard,
    [action]: { ...(DEFAULT_KEYBOARD[action] ?? CLEARED_BINDING) }
  }
  settingsStore.save()
}

let rebindListenerActive = false

function startRebind(action: ShortcutAction) {
  rebindingAction.value = action
  uninstallGlobalListener()
  setRebinding(true)
  if (!rebindListenerActive) {
    rebindListenerActive = true
    document.addEventListener('keydown', onRebindKeydown, true)
    window.addEventListener('blur', onRebindBlur)
  }
}

function stopRebind() {
  if (rebindListenerActive) {
    rebindListenerActive = false
    document.removeEventListener('keydown', onRebindKeydown, true)
    window.removeEventListener('blur', onRebindBlur)
  }
  rebindingAction.value = null
  rebindingTabSwitch.value = false
  rebindingPanelSwitch.value = false
  rebindingTrayHotkey.value = false
  setRebinding(false)
  installGlobalListener()
}

function clearBinding(action: ShortcutAction) {
  settingsStore.settings.keyboard = {
    ...settingsStore.settings.keyboard,
    [action]: { ctrl: false, shift: false, alt: false, key: '' }
  }
  settingsStore.save()
  stopRebind()
}

function onRebindKeydown(e: KeyboardEvent) {
  if (rebindingTrayHotkey.value) return onRebindTrayHotkeyKeydown(e)
  if (rebindingTabSwitch.value) return onRebindTabSwitchKeydown(e)
  if (rebindingPanelSwitch.value) return onRebindPanelSwitchKeydown(e)
  if (!rebindingAction.value) return stopRebind()
  e.preventDefault()
  e.stopPropagation()
  const key = e.key
  if (key === 'Escape') return stopRebind()
  if (key === 'Control' || key === 'Shift' || key === 'Alt' || key === 'Meta') return
  if (!e.ctrlKey && !e.metaKey && !e.shiftKey && !e.altKey) {
    // Bare keys are never valid bindings — they would break normal typing.
    msg.warning(t('shortcut.needsModifier'))
    return
  }

  const binding: KeyBinding = {
    // macOS: Cmd is recorded as ctrl — ctrl combos mirror to Cmd at runtime.
    ctrl: e.ctrlKey || e.metaKey,
    shift: e.shiftKey,
    alt: e.altKey,
    key: key.toLowerCase(),
  }

  // Check for conflicts and clear them
  const conflictAction = findConflict(binding)
  const kb = { ...settingsStore.settings.keyboard }
  kb[rebindingAction.value] = binding
  if (conflictAction) {
    kb[conflictAction] = { ctrl: false, shift: false, alt: false, key: '' }
  }
  settingsStore.settings.keyboard = kb as KeyboardSettings
  settingsStore.save()
  stopRebind()
}

function findConflict(binding: KeyBinding): ShortcutAction | null {
  const targetKey = bindingKey(binding)
  const kb = settingsStore.settings.keyboard
  for (const [action, b] of Object.entries(kb) as [ShortcutAction, KeyBinding][]) {
    if (action === rebindingAction.value) continue
    if (!b.key) continue
    if (bindingKey(b) === targetKey) return action
  }
  return null
}

function bindingKey(binding: KeyBinding): string {
  return `${binding.ctrl ? 'ctrl+' : ''}${binding.shift ? 'shift+' : ''}${binding.alt ? 'alt+' : ''}${binding.key.toLowerCase()}`
}

// ── Configurable digit modifiers (tab/panel switching) ──
//
// Only the modifier flags are stored (`key` stays empty). Unset = platform
// default (tabs: Ctrl on Windows/Linux, Cmd on macOS; panels: Alt/Option);
// cleared (no modifier) disables that digit family; any configured combo
// moves it there. When both families resolve to the same combo, tab
// switching wins and the panel digit shortcuts are suppressed (their badges
// hide too — see panelDigitShortcutsSuppressed).

type DigitModifierKey = 'tabSwitchModifier' | 'panelSwitchModifier'

function digitModifierBindingDisplay(key: DigitModifierKey, defaultMods: string): string {
  const b = settingsStore.settings.keyboard[key]
  if (!b) {
    // Effective platform default, shown so the row never reads as "off".
    return `${defaultMods} + ${t('shortcut.digitKeys')}`
  }
  if (!b.ctrl && !b.shift && !b.alt) {
    // Cleared = the family is disabled; show an empty binding.
    return ''
  }
  // formatKeyBinding pushes the (empty) key too, leaving a trailing '+'
  const mods = formatKeyBinding({ ctrl: !!b.ctrl, shift: !!b.shift, alt: !!b.alt, key: '' }, isMac.value).replace(/\++$/, '')
  return `${mods} + ${t('shortcut.digitKeys')}`
}

function tabSwitchBindingDisplay(): string {
  // Mac default shows the ⌘ symbol (not the word "Cmd") so the row matches
  // the symbol style of formatKeyBinding and every other binding row.
  return digitModifierBindingDisplay('tabSwitchModifier', isMac.value ? '⌘' : 'Ctrl')
}

function panelSwitchBindingDisplay(): string {
  return digitModifierBindingDisplay('panelSwitchModifier', isMac.value ? '⌥' : 'Alt')
}

function isTabSwitchModifierUnset(): boolean {
  return !settingsStore.settings.keyboard.tabSwitchModifier
}

function isPanelSwitchModifierUnset(): boolean {
  return !settingsStore.settings.keyboard.panelSwitchModifier
}

function setDigitModifier(key: DigitModifierKey, binding: KeyBinding | null) {
  const kb: KeyboardSettings = { ...settingsStore.settings.keyboard }
  if (binding) {
    const isTab = key === 'tabSwitchModifier'
    // The two digit families are mutually exclusive: assigning one clears the
    // other when it claims the same combo. An unset other family still counts
    // through its own platform default — otherwise e.g. panels set to Ctrl
    // would silently lose to the default tab switching. This runs BEFORE the
    // own-default check below: recording e.g. Ctrl back onto tabs must clear
    // a conflicting panel binding even though Ctrl is also the tab default.
    const otherKey: DigitModifierKey = isTab ? 'panelSwitchModifier' : 'tabSwitchModifier'
    const otherDefault = isTab ? PANEL_DEFAULT_FLAGS : TAB_DEFAULT_FLAGS
    if (digitModifierCollides(kb[otherKey], otherDefault, binding)) {
      kb[otherKey] = { ctrl: false, shift: false, alt: false, key: '' }
    }
    const ownDefault = isTab ? TAB_DEFAULT_FLAGS : PANEL_DEFAULT_FLAGS
    // Recording a family's own platform default (Ctrl for tabs, Alt for
    // panels) is the same as never having configured it — store nothing so
    // the row keeps showing the default and reset stays hidden.
    if (digitModifierFlagsEqual(binding, ownDefault)) {
      delete kb[key]
    } else {
      kb[key] = binding
      // Mirror the per-action conflict rule: an action explicitly bound to
      // the same combo with a digit key would shadow the family for that
      // digit (the global keybinding listener runs before the platform
      // handler), so clear it like findConflict does for regular rebinds.
      for (const [action, b] of Object.entries(kb) as [ShortcutAction, KeyBinding][]) {
        if ((action as string) === key) continue
        if (!b || !b.key || !/^[1-9]$/.test(b.key)) continue
        if (digitModifierFlagsEqual(b, binding)) {
          kb[action] = { ctrl: false, shift: false, alt: false, key: '' }
        }
      }
    }
  } else {
    delete kb[key]
  }
  settingsStore.settings.keyboard = kb
  settingsStore.save()
}

function setTabSwitchModifier(binding: KeyBinding | null) {
  setDigitModifier('tabSwitchModifier', binding)
}

function setPanelSwitchModifier(binding: KeyBinding | null) {
  setDigitModifier('panelSwitchModifier', binding)
}

function resetTabSwitchModifier() {
  // Back to unset = platform default (Ctrl/Cmd+digit tabs, Alt/Option+digit
  // workspace panels).
  setDigitModifier('tabSwitchModifier', null)
}

function resetPanelSwitchModifier() {
  // Back to unset = platform default (Alt/Option+digit workspace panels).
  setDigitModifier('panelSwitchModifier', null)
}

function clearTabSwitchModifier() {
  // All flags off = digit tab switching disabled; panels keep their digits.
  setDigitModifier('tabSwitchModifier', { ctrl: false, shift: false, alt: false, key: '' })
  stopRebind()
}

function clearPanelSwitchModifier() {
  // All flags off = panel digit switching disabled; tabs keep their digits.
  setDigitModifier('panelSwitchModifier', { ctrl: false, shift: false, alt: false, key: '' })
  stopRebind()
}

function startRebindTabSwitch() {
  rebindingTabSwitch.value = true
  uninstallGlobalListener()
  setRebinding(true)
  if (!rebindListenerActive) {
    rebindListenerActive = true
    document.addEventListener('keydown', onRebindKeydown, true)
    window.addEventListener('blur', onRebindBlur)
  }
}

function startRebindPanelSwitch() {
  rebindingPanelSwitch.value = true
  uninstallGlobalListener()
  setRebinding(true)
  if (!rebindListenerActive) {
    rebindListenerActive = true
    document.addEventListener('keydown', onRebindKeydown, true)
    window.addEventListener('blur', onRebindBlur)
  }
}

// Modifier-only capture: bare modifier presses are ignored so the user can
// build the combo (e.g. Ctrl+Alt); the next non-modifier key press confirms
// the held modifiers — its own key is discarded.
function onRebindModifierKeydown(e: KeyboardEvent, apply: (binding: KeyBinding) => void) {
  e.preventDefault()
  e.stopPropagation()
  if (e.key === 'Escape') return stopRebind()
  if (e.key === 'Control' || e.key === 'Shift' || e.key === 'Alt' || e.key === 'Meta') return
  if (!e.ctrlKey && !e.metaKey && !e.shiftKey && !e.altKey) {
    // Bare keys are never valid bindings — they would break normal typing.
    msg.warning(t('shortcut.needsModifier'))
    return
  }
  // macOS: Cmd is recorded as ctrl — ctrl combos mirror to Cmd at runtime.
  apply({ ctrl: e.ctrlKey || e.metaKey, shift: e.shiftKey, alt: e.altKey, key: '' })
  stopRebind()
}

function onRebindTabSwitchKeydown(e: KeyboardEvent) {
  onRebindModifierKeydown(e, setTabSwitchModifier)
}

function onRebindPanelSwitchKeydown(e: KeyboardEvent) {
  onRebindModifierKeydown(e, setPanelSwitchModifier)
}

// ── Global show/hide hotkey (tray, system-wide) ──

function trayHotkeyDisplay(): string {
  const b = settingsStore.settings.keyboard.trayShowHide
  return b ? formatKeyBinding(b, isMac.value) : ''
}

function isTrayHotkeyDefault(): boolean {
  const b = settingsStore.settings.keyboard.trayShowHide
  const def = DEFAULT_KEYBOARD.trayShowHide
  if (!b || !def) return b === def
  return b.ctrl === def.ctrl && b.shift === def.shift && b.alt === def.alt && b.key === def.key
}

function startRebindTrayHotkey() {
  rebindingTrayHotkey.value = true
  rebindingAction.value = null
  rebindingTabSwitch.value = false
  rebindingPanelSwitch.value = false
  uninstallGlobalListener()
  setRebinding(true)
  if (!rebindListenerActive) {
    rebindListenerActive = true
    document.addEventListener('keydown', onRebindKeydown, true)
    window.addEventListener('blur', onRebindBlur)
  }
}

function onRebindTrayHotkeyKeydown(e: KeyboardEvent) {
  e.preventDefault()
  e.stopPropagation()
  if (e.key === 'Escape') return stopRebind()
  if (e.key === 'Control' || e.key === 'Shift' || e.key === 'Alt' || e.key === 'Meta') return
  if (!e.ctrlKey && !e.metaKey && !e.shiftKey && !e.altKey) {
    // Bare keys are never valid bindings — they would break normal typing.
    msg.warning(t('shortcut.needsModifier'))
    return
  }
  // macOS: Cmd is recorded as ctrl — ctrl combos mirror to Cmd at runtime.
  settingsStore.settings.keyboard = {
    ...settingsStore.settings.keyboard,
    trayShowHide: {
      ctrl: e.ctrlKey || e.metaKey,
      shift: e.shiftKey,
      alt: e.altKey,
      key: e.key.toLowerCase()
    }
  }
  settingsStore.save()
  stopRebind()
}

function clearTrayHotkey() {
  // All flags off + empty key = binding removed, hotkey unregistered.
  settingsStore.settings.keyboard = {
    ...settingsStore.settings.keyboard,
    trayShowHide: { ctrl: false, shift: false, alt: false, key: '' }
  }
  settingsStore.save()
  stopRebind()
}

function resetTrayHotkey() {
  const def = DEFAULT_KEYBOARD.trayShowHide
  if (!def) return
  settingsStore.settings.keyboard = {
    ...settingsStore.settings.keyboard,
    trayShowHide: { ...def }
  }
  settingsStore.save()
}

function onRebindBlur() {
  stopRebind()
}

// ── JDBC database plugins (settings) ──
const jdbcEnv = ref<{ found: boolean; version?: string; path?: string }>({ found: false })
const jdbcJars = ref<JdbcDriverJar[]>([])
const jdbcPlugins = ref<any[]>([])
const jdbcDialogVisible = ref(false)
const editingJdbcPlugin = ref<any>(null)

function jarNameOf(jarPath: string): string {
  const i = jarPath.lastIndexOf('/')
  const j = jarPath.lastIndexOf(String.fromCharCode(92))
  return jarPath.slice(Math.max(i, j) + 1)
}

async function loadJdbcPage() {
  try {
    const env = await JdbcGetEnv()
    if (env && env.java) {
      jdbcEnv.value = { found: env.java.found, version: env.java.version, path: env.java.path }
    }
    jdbcJars.value = (await JdbcListJars()) || []
    jdbcPlugins.value = (await JdbcGetPlugins()) || []
    setJDBCPluginLabels(jdbcPlugins.value)
  } catch (e) {
    console.error('load jdbc page:', e)
  }
}

async function openJdbcDialog(pl?: any) {
  // Rescan the plugins directory on every open so a jar dropped while the
  // settings page sat open still shows up in the picker. loadJdbcPage
  // refreshes env + jars + plugin list before the dialog shows.
  await loadJdbcPage()
  editingJdbcPlugin.value = pl ? { ...pl } : null
  jdbcDialogVisible.value = true
}

async function removeJdbcPlugin(row: any) {
  try {
    await ElMessageBox.confirm(t('settings.jdbcDeleteConfirm', { name: row.name }), t('common.delete'), { type: 'warning' })
  } catch {
    return
  }
  try {
    await JdbcDeletePlugin(row.dbType)
    await loadJdbcPage()
  } catch (e: any) {
    ElMessage.error(String(e?.message || e))
  }
}

async function openJdbcPluginDir() {
  try {
    await JdbcOpenPluginDir()
  } catch (e: any) {
    ElMessage.error(String(e?.message || e))
  }
}

watch(() => settingsStore.activeCategory, (cat) => {
  if (cat === 'jdbc-plugins') loadJdbcPage()
}, { immediate: true })

const categories = computed(() => {
  // Explicitly read language to ensure reactivity tracking
  void settingsStore.settings.language
  const cats = [
    { key: 'basic', label: t('settings.basic'), icon: Settings, group: 'app' },
    { key: 'terminal', label: t('settings.terminal'), icon: Monitor, group: 'app' },
    // Keyboard shortcuts still WORK on mobile (physical keyboards), but the
    // rebinding UI is desktop-only and hidden from the category list there.
    ...(!isMobile ? [{ key: 'keyboard', label: t('shortcut.title'), icon: Keyboard, group: 'app' }] : []),
    { key: 'ai', label: t('settings.ai'), icon: MessageCircleMore, group: 'ai' },
    { key: 'skills', label: t('settings.skills'), icon: Wrench, group: 'ai' },
    { key: 'commands', label: t('settings.commands'), icon: SquareSlash, group: 'ai' },
    // MCP features have no mobile backend — hidden from the category list there.
    // Both MCP surfaces are policy-gated feature groups: a default-deny web
    // deployment hides them until the operator enables the group.
    ...(!isMobile && features.enabled('mcpClientProcess') ? [{ key: 'mcp-client', label: t('settings.mcpClient'), icon: Plug, group: 'ai' }] : []),
    // MCP server exposure binds a worker's loopback port and is unreachable
    // from outside the container — pointless in a web deployment even when
    // the operator enables the group, so keep the server-mode hide as well.
    ...(!isMobile && features.enabled('mcpServer') && !webServerMode.value ? [{ key: 'mcp', label: t('settings.mcp'), icon: Server, group: 'ai' }] : []),
    { key: 'identities', label: t('settings.identities'), icon: Key, group: 'net' },
    { key: 'proxies', label: t('settings.proxies'), icon: Network, group: 'net' },
    // Tunnels bind their forward ports on the worker host — desktop-only.
    ...(!webServerMode.value ? [{ key: 'tunnels', label: t('settings.tunnels'), icon: ArrowRightLeft, group: 'net' }] : []),
    // JDBC database plugins (databases that only ship a JDBC driver): the
    // bridge child JVM makes no sense on mobile, so desktop-only. Hidden in
    // server mode too: the operator provisions plugins on the host, and
    // loading tenant-supplied jars inside the multi-tenant container is not
    // exposed through the UI.
    ...(!isMobile && !webServerMode.value ? [{ key: 'jdbc-plugins', label: t('settings.jdbcPlugins'), icon: DatabaseCheck, group: 'net' }] : []),
    // Local data (data dir / encryption / master password) and cloud sync both
    // manage where configuration lives, so they share a group. The local-data
    // tab is desktop-only: on mobile the data dir is OS-managed and keychain
    // encryption is the only supported mode, so nothing is configurable there.
    // Local data (data dir / encryption mode / master password) is managed
    // by the gateway in server mode — the tab has nothing to configure there.
    ...(!isMobile && !webServerMode.value ? [{ key: 'local-data', label: t('settings.localData'), icon: HardDrive, group: 'data' }] : []),
    { key: 'sync', label: t('settings.sync'), icon: RefreshCw, group: 'data' },
    { key: 'about', label: t('settings.about'), icon: Info, group: 'other' },
  ]
  return cats
})

// Nav sidebar rendering: categories sliced into titled groups (app config /
// network & identities / AI / other); an entry without a group renders
// without a header.
const categoryGroups = computed(() => {
  const cats = categories.value as { key: string; label: string; icon: any; group?: string }[]
  const defs = [
    { key: 'app', title: t('settings.groupApp') },
    { key: 'data', title: t('settings.groupData') },
    { key: 'net', title: t('settings.groupNetwork') },
    { key: 'ai', title: t('settings.groupAI') },
    { key: 'other', title: t('settings.groupOther') },
  ]
  const groups = defs
    .map(d => ({ ...d, items: cats.filter(c => c.group === d.key) }))
    .filter(g => g.items.length > 0)
  const rest = cats.filter(c => !c.group)
  if (rest.length > 0) groups.push({ key: 'misc', title: '', items: rest })
  return groups
})

// A persisted desktop-only active category would show an empty settings page
// on mobile — fall back to basic.
watch(categories, (cats) => {
  // A persisted active category that is hidden on this platform (mobile
  // hides keyboard/local-data/mcp tabs; server mode hides the MCP server)
  // would render an empty settings page — fall back to basic.
  const hidden = isMobile
    ? ['keyboard', 'local-data', 'mcp-client', 'mcp']
    : (webServerMode.value ? ['mcp', 'local-data'] : [])
  if (hidden.includes(settingsStore.activeCategory) && !cats.some(c => c.key === settingsStore.activeCategory)) {
    settingsStore.activeCategory = 'basic'
  }
}, { immediate: true })

// ── Identities (密钥库) ──
const identityStore = useIdentityStore()
const identityDialogVisible = ref(false)
const editingIdentity = ref<Identity | null>(null)
function openIdentityDialog(id?: Identity) {
  editingIdentity.value = id ?? null
  identityDialogVisible.value = true
}
async function removeIdentity(row: Identity) {
  await identityStore.remove(row.id)
  ElMessage.success(t('settings.deleted'))
}

// ── Proxies (代理) ──
const proxyStore = useProxyStore()
const proxyDialogVisible = ref(false)
const editingProxy = ref<Proxy | null>(null)
function openProxyDialog(p?: Proxy) {
  editingProxy.value = p ?? null
  proxyDialogVisible.value = true
}
async function removeProxy(row: Proxy) {
  await proxyStore.remove(row.id)
}

// Quick-create proxy from the AI model form's "+" button (mirrors the
// connection form): after saving, select the new proxy immediately.
const modelProxyDialogVisible = ref(false)
function onModelProxySaved(p: Proxy) {
  modelForm.proxyId = p.id
}

// Enable toggle (issue #749): a disabled proxy is skipped on connect and the
// referencing connection dials directly.
async function toggleProxy(row: Proxy, v: boolean) {
  await proxyStore.update({ ...row, enabled: v })
}

// ── Tunnels (隧道) ──
const tunnelStore = useTunnelStore()
const tunnelDialogVisible = ref(false)
const editingTunnelId = ref<string | undefined>(undefined)

// Sidebar tab visibility is configured from the tab-strip right-click menu
// (PanelStripMenu) — no settings-page card for it anymore.
function openTunnelDialog(t?: Tunnel) {
  if (t && tunnelStore.isActive(t.id)) return
  editingTunnelId.value = t?.id
  tunnelDialogVisible.value = true
}
async function removeTunnel(row: Tunnel) {
  await tunnelStore.deleteTunnel(row.id)
}
const modeName = (m: TunnelMode) => t(`tunnels.mode.${m}`)
const effPort = (t: Tunnel) => tunnelStore.states[t.id]?.localPort || t.listenPort
async function toggleRun(row: Tunnel) {
  if (tunnelStore.isActive(row.id)) {
    await tunnelStore.stop(row.id)
  } else {
    // Exit connection without saved credentials: prompt for user/password and
    // pass them inline (backend fills only empty fields). Cancel aborts.
    const creds = await resolveTunnelCredentials(row.sshConnId)
    if (!creds) return
    await tunnelStore.start(row.id, creds.user, creds.password)
  }
}

const showModelForm = ref(false)
const modelSuggestions = ref<Array<{ value: string; label: string }>>([])
// Always surface the currently-set model as an option so el-select renders it
// when editing an existing model (before any fetch) — el-select won't display a
// bound value that has no matching option, and allow-create only creates
// options for values typed during the session, not a pre-set v-model.
const modelSelectOptions = computed(() => {
  const opts = modelSuggestions.value.slice()
  for (const cur of modelForm.models) {
    const name = cur?.trim()
    if (name && !opts.some(o => o.value === name)) {
      opts.unshift({ value: name, label: name })
    }
  }
  return opts
})
const EMPTY_MODEL_SELECTION: string[] = []
function onModelPick(values: string[]) {
  if (!values?.length) return
  const next = new Set(modelForm.models)
  for (const v of values) {
    const name = (v || '').trim()
    if (!name) continue
    // Toggle: picking an already-selected model removes it.
    if (next.has(name)) next.delete(name)
    else next.add(name)
  }
  modelForm.models = Array.from(next)
}
function removeSelectedModel(name: string) {
  modelForm.models = modelForm.models.filter(n => n !== name)
}
const modelAdvancedOpen = ref(false)
const modelFetching = ref(false)
const testingConnection = ref(false)
const testResult = ref<boolean | null>(null)
const testError = ref('')
const editingModel = ref<AIModelConfig | null>(null)
const modelForm = reactive({
  id: '',
  name: '',
  icon: '',
  baseURL: '',
  model: '',
  models: [] as string[],
  apiKey: '',
  protocol: 'anthropic' as 'anthropic' | 'openai' | 'responses' | 'chatgpt' | 'copilot',
  chatGPTAccountID: '' as string,
  copilotAccountID: '' as string,
  userAgent: 'uniTerm' as string,
  requestTimeoutSeconds: DEFAULT_AI_REQUEST_TIMEOUT_SECONDS,
  proxyId: '' as string,
  sessionHeader: '' as string,
})

type ChatGPTAccountSummary = { id: string; email?: string; name?: string; hasCredentials: boolean; canUsePlan: boolean }
const chatGPTAccounts = ref<ChatGPTAccountSummary[]>([])
const chatGPTSigningIn = ref(false)
const chatGPTDisconnecting = ref(false)
const selectedChatGPTAccount = computed(() =>
  chatGPTAccounts.value.find(account => account.id === modelForm.chatGPTAccountID),
)

async function loadChatGPTAccounts() {
  if (webServerMode.value) return false
  try {
    chatGPTAccounts.value = await GetChatGPTAccounts() || []
    return true
  } catch {
    chatGPTAccounts.value = []
    return false
  }
}

async function signInWithChatGPT(existingAccountID = '') {
  if (webServerMode.value) return
  chatGPTSigningIn.value = true
  try {
    const account = await SignInWithChatGPT(existingAccountID)
    await loadChatGPTAccounts()
    modelForm.chatGPTAccountID = account.id
    if (account.canUsePlan) {
      msg.success(t('settings.chatgptConnected'))
    } else {
      msg.warning(t('settings.chatgptPlanNotGrantedHint'))
    }
  } catch (error: any) {
    msg.error(backendErrorText(error))
  } finally {
    chatGPTSigningIn.value = false
  }
}

async function disconnectChatGPTAccount(accountID: string) {
  try {
    await ElMessageBox.confirm(t('settings.chatgptSignOutConfirm'), t('settings.chatgptSignOut'))
    chatGPTDisconnecting.value = true
    let disconnectError: unknown
    try {
      await DisconnectChatGPTAccount(accountID)
    } catch (error) {
      disconnectError = error
    }
    const refreshed = await loadChatGPTAccounts()
    if (!refreshed) {
      msg.error(disconnectError ? backendErrorText(disconnectError) : t('settings.chatgptRefreshFailed'))
      return
    }
    const stillSignedIn = chatGPTAccounts.value.find(account => account.id === accountID)?.hasCredentials ?? false
    if (disconnectError) {
      const text = backendErrorText(disconnectError)
      if (!stillSignedIn && text.includes('signed out locally')) msg.warning(text)
      else msg.error(text)
    } else if (!stillSignedIn) {
      msg.success(t('settings.chatgptSignedOutOk'))
    } else {
      msg.error(t('settings.chatgptStillSignedIn'))
    }
  } catch (error: any) {
    if (error !== 'cancel' && error !== 'close') msg.error(backendErrorText(error))
  } finally {
    chatGPTDisconnecting.value = false
  }
}

type CopilotAccountSummary = {
  id: string
  kind: string
  host: string
  login: string
  label?: string
  active: boolean
  supportsInference: boolean
  usableForInference: boolean
  health?: string
  statusMessage?: string
}
type CopilotLoginChallenge = {
  flowId: string
  userCode: string
  verificationUri: string
  expiresIn: number
  interval: number
}
const copilotAccounts = ref<CopilotAccountSummary[]>([])
const copilotSigningIn = ref(false)
const copilotDisconnecting = ref(false)
const copilotLoginChallenge = ref<CopilotLoginChallenge | null>(null)
const copilotCodeCopied = ref(false)

// CopyCopilotCode copies the device code so the user can paste it on
// github.com/login/device instead of retyping it.
async function copyCopilotCode() {
  const challenge = copilotLoginChallenge.value
  if (!challenge?.userCode) return
  try {
    if (await writeClipboard(challenge.userCode)) {
      copilotCodeCopied.value = true
      setTimeout(() => { copilotCodeCopied.value = false }, 2000)
    } else {
      ElMessage.error(t('settings.copilotCopyFailed'))
    }
  } catch (error) {
    ElMessage.error(String(error))
  }
}
const copilotAccountIDsBeforeLogin = ref<string[]>([])
const selectedCopilotAccount = computed(() =>
  copilotAccounts.value.find(account => account.id === modelForm.copilotAccountID),
)
const copilotDesktopAvailable = computed(() =>
  !webServerMode.value && ['windows', 'darwin', 'linux'].includes(platform.value),
)

async function loadCopilotAccounts() {
  if (!copilotDesktopAvailable.value) return false
  try {
    copilotAccounts.value = await GetCopilotAccounts() || []
    return true
  } catch {
    copilotAccounts.value = []
    return false
  }
}

async function beginCopilotSignIn() {
  if (!copilotDesktopAvailable.value) return
  copilotSigningIn.value = true
  try {
    await loadCopilotAccounts()
    copilotAccountIDsBeforeLogin.value = copilotAccounts.value.map(account => account.id)
    copilotLoginChallenge.value = await BeginCopilotSignIn()
  } catch (error: any) {
    copilotLoginChallenge.value = null
    msg.error(backendErrorText(error))
  } finally {
    copilotSigningIn.value = false
  }
}

async function completeCopilotSignIn() {
  if (!copilotDesktopAvailable.value || !copilotLoginChallenge.value) return
  copilotSigningIn.value = true
  try {
    copilotAccounts.value = await CompleteCopilotSignIn(copilotLoginChallenge.value.flowId) || []
    const previous = new Set(copilotAccountIDsBeforeLogin.value)
    const account = copilotAccounts.value.find(item => !previous.has(item.id) && item.usableForInference)
      || copilotAccounts.value.find(item => item.active && item.usableForInference)
      || copilotAccounts.value.find(item => item.usableForInference)
    copilotLoginChallenge.value = null
    if (account) {
      modelForm.copilotAccountID = account.id
      msg.success(t('settings.copilotConnected'))
    } else {
      msg.warning(t('settings.copilotNotUsable'))
    }
  } catch (error: any) {
    msg.error(backendErrorText(error))
  } finally {
    copilotSigningIn.value = false
  }
}

async function disconnectCopilotAccount(accountID: string) {
  if (!copilotDesktopAvailable.value) return
  try {
    await ElMessageBox.confirm(
      t('settings.copilotSignOutConfirm'),
      t('settings.copilotSignOutTitle'),
    )
    copilotDisconnecting.value = true
    await DisconnectCopilotAccount(accountID)
    const refreshed = await loadCopilotAccounts()
    if (!refreshed) {
      msg.error(t('settings.copilotRefreshFailed'))
      return
    }
    const stillUsable = copilotAccounts.value.find(account => account.id === accountID)?.usableForInference ?? false
    if (stillUsable) {
      msg.error(t('settings.copilotStillAvailable'))
      return
    }
    if (modelForm.copilotAccountID === accountID) modelForm.copilotAccountID = ''
    msg.success(t('settings.copilotSignedOutOk'))
  } catch (error: any) {
    if (error !== 'cancel' && error !== 'close') msg.error(backendErrorText(error))
  } finally {
    copilotDisconnecting.value = false
  }
}

watch(() => modelForm.protocol, protocol => {
  if (protocol === 'chatgpt') void loadChatGPTAccounts()
  if (protocol === 'copilot') void loadCopilotAccounts()
})

// ── Provider quick presets ───────────────────────────────────────
// Provider-level presets: picking an entry fills in the display name,
// protocol and baseURL.  Model IDs churn constantly, so the model field
// is intentionally left empty — use "Fetch models" after entering the
// API key, or type one manually.  Provider and endpoint labels are i18n
// keys (zh locales get Chinese, everything else English).
interface ProviderEndpoint {
  /** i18n key for the label (e.g. pay-as-you-go); omit to use `label` as-is. */
  labelKey?: string
  /** Raw label, kept in English for plan names ("Coding Plan", "Agent Plan"). */
  label?: string
  protocol: 'anthropic' | 'openai' | 'responses' | 'chatgpt' | 'copilot'
  baseURL: string
}

interface ProviderPreset {
  /** Brand name; English by default, localized via nameKey where provided. */
  name: string
  /** i18n key for the brand name (zh-CN / zh-TW only; others fall back to en). */
  nameKey?: string
  endpoints: ProviderEndpoint[]
}

function providerName(provider: ProviderPreset): string {
  return provider.nameKey ? t(provider.nameKey) : provider.name
}

const EP_PAYG = 'settings.endpointPayAsYouGo'

const PROVIDER_PRESETS: Record<string, ProviderPreset> = {
  openai: {
    name: 'OpenAI',
    endpoints: [
      { labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://api.openai.com/v1' },
      { labelKey: 'settings.chatgptPlan', protocol: 'chatgpt', baseURL: '' },
    ],
  },
  github: {
    name: 'GitHub Copilot',
    endpoints: [{ labelKey: 'settings.copilotPlan', protocol: 'copilot', baseURL: '' }],
  },
  anthropic: {
    name: 'Anthropic',
    endpoints: [{ labelKey: EP_PAYG, protocol: 'anthropic', baseURL: 'https://api.anthropic.com' }],
  },
  google: {
    name: 'Google AI',
    endpoints: [{ labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://generativelanguage.googleapis.com/v1beta' }],
  },
  xai: {
    name: 'xAI',
    endpoints: [{ labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://api.x.ai/v1' }],
  },
  mistral: {
    name: 'Mistral AI',
    endpoints: [{ labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://api.mistral.ai/v1' }],
  },
  deepseek: {
    name: 'DeepSeek',
    endpoints: [{ labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://api.deepseek.com/v1' }],
  },
  alibaba: {
    name: 'Alibaba Cloud',
    nameKey: 'settings.providerAlibaba',
    endpoints: [
      { labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://dashscope.aliyuncs.com/compatible-mode/v1' },
      { label: 'Coding Plan', protocol: 'anthropic', baseURL: 'https://coding.dashscope.aliyuncs.com/apps/anthropic' },
    ],
  },
  zhipu: {
    name: 'Zhipu AI',
    nameKey: 'settings.providerZhipu',
    endpoints: [
      { labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://open.bigmodel.cn/api/paas/v4' },
      { label: 'Coding Plan', protocol: 'openai', baseURL: 'https://open.bigmodel.cn/api/coding/paas/v4' },
    ],
  },
  baidu: {
    name: 'Baidu Cloud',
    nameKey: 'settings.providerBaidu',
    endpoints: [
      { labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://qianfan.baidubce.com/v2' },
      { label: 'Token Plan', protocol: 'openai', baseURL: 'https://qianfan.baidubce.com/v2/tokenplan/personal' },
    ],
  },
  moonshot: {
    name: 'Moonshot AI',
    nameKey: 'settings.providerMoonshot',
    endpoints: [
      { labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://api.moonshot.cn/v1' },
      { label: 'Kimi For Coding', protocol: 'anthropic', baseURL: 'https://api.kimi.com/coding/v1' },
    ],
  },
  minimax: {
    name: 'MiniMax',
    endpoints: [
      { labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://api.minimax.cn/v1' },
      { label: 'Coding Plan', protocol: 'anthropic', baseURL: 'https://api.minimax.cn/anthropic' },
    ],
  },
  mimo: {
    name: 'Xiaomi MiMo',
    nameKey: 'settings.providerMimo',
    endpoints: [
      { labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://api.xiaomimimo.com/v1' },
      { label: 'Token Plan', protocol: 'openai', baseURL: 'https://token-plan-cn.xiaomimimo.com/v1' },
    ],
  },
  longcat: {
    name: 'LongCat',
    nameKey: 'settings.providerLongcat',
    endpoints: [{ labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://api.longcat.chat/openai/v1' }],
  },
  volcengine: {
    name: 'Volcengine',
    nameKey: 'settings.providerVolcengine',
    endpoints: [
      { labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://ark.cn-beijing.volces.com/api/v3' },
      { label: 'Coding Plan', protocol: 'openai', baseURL: 'https://ark.cn-beijing.volces.com/api/coding/v3' },
      { label: 'Agent Plan', protocol: 'openai', baseURL: 'https://ark.cn-beijing.volces.com/api/plan/v3' },
    ],
  },
  byteplus: {
    name: 'BytePlus',
    endpoints: [
      { labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://ark.ap-southeast.bytepluses.com/api/v3' },
      { label: 'Coding Plan', protocol: 'openai', baseURL: 'https://ark.ap-southeast.bytepluses.com/api/coding/v3' },
    ],
  },
  tencent: {
    name: 'Tencent Cloud',
    nameKey: 'settings.providerTencent',
    endpoints: [
      { labelKey: EP_PAYG, protocol: 'openai', baseURL: 'https://api.hunyuan.cloud.tencent.com/v1' },
      { label: 'Token Plan', protocol: 'openai', baseURL: 'https://api.lkeap.cloud.tencent.com/plan/v3' },
    ],
  },
}

const selectedProvider = ref('custom')
const providerMenuRef = ref()
const providerMenuVisible = ref(false)

// Menu sections. Cloud vendors (Alibaba/Volcengine/Tencent/Baidu) count as
// model vendors — they all ship first-party models.
const PROVIDER_GROUPS: { key: string; providers: string[] }[] = [
  {
    key: 'model',
    providers: ['openai', 'github', 'anthropic', 'google', 'xai', 'mistral', 'deepseek', 'zhipu', 'moonshot', 'minimax', 'mimo', 'longcat', 'alibaba', 'volcengine', 'byteplus', 'tencent', 'baidu'],
  },
]

const providerGroups = computed(() => PROVIDER_GROUPS.map(group => ({
  ...group,
  entries: group.providers
    .map(key => ({ key, provider: PROVIDER_PRESETS[key] }))
    .filter(e => e.provider)
    // Alphabetical by brand name, so future additions keep the order.
    .sort((a, b) => providerName(a.provider).localeCompare(providerName(b.provider))),
})))

const providerSearch = ref('')
watch(() => providerMenuVisible.value, visible => {
  if (!visible) providerSearch.value = ''
})
const filteredProviderGroups = computed(() => {
  const q = providerSearch.value.trim().toLowerCase()
  if (!q) return providerGroups.value
  return providerGroups.value.map(group => ({
    ...group,
    entries: group.entries.flatMap(e => {
      const nameHit = e.provider.name.toLowerCase().includes(q) || providerName(e.provider).toLowerCase().includes(q) || e.key.toLowerCase().includes(q)
      if (nameHit) return [e]
      const endpoints = e.provider.endpoints.filter(ep => {
        const label = (ep.labelKey ? t(ep.labelKey) : ep.label).toLowerCase()
        return label.includes(q) || (ep.baseURL || '').toLowerCase().includes(q) || ep.protocol.toLowerCase().includes(q)
      })
      return endpoints.length ? [{ ...e, provider: { ...e.provider, endpoints } }] : []
    }),
  })).filter(g => g.entries.length > 0)
})

// Text shown on the trigger button for the current selection.
const providerDisplay = computed(() => {
  if (selectedProvider.value === 'custom') return t('settings.providerCustom')
  const sep = selectedProvider.value.indexOf(':')
  const provider = PROVIDER_PRESETS[selectedProvider.value.slice(0, sep)]
  const endpoint = provider?.endpoints[Number(selectedProvider.value.slice(sep + 1))]
  if (!provider || !endpoint) return t('settings.providerCustom')
  return `${providerName(provider)} / ${endpoint.labelKey ? t(endpoint.labelKey) : endpoint.label}`
})

function brandOptionLabel(opt: { label: string; labelKey?: string }): string {
  return opt.labelKey ? t(opt.labelKey) : opt.label
}

const providerTriggerIcon = computed(() => {
  if (selectedProvider.value === 'custom') return aiBrandIcon(modelForm.icon) || Bot
  return aiBrandIcon(selectedProvider.value.slice(0, selectedProvider.value.indexOf(':')))
})

function onProviderSelect(index: string) {
  providerMenuRef.value?.close()
  selectedProvider.value = index
  // "custom" is the default — the user fills everything manually. Reset
  // protocol + baseURL so nothing leaks over from a previously picked preset.
  if (index === 'custom') {
    modelForm.protocol = '' as typeof modelForm.protocol
    modelForm.baseURL = ''
    modelForm.icon = ''
    return
  }
  const sep = index.indexOf(':')
  const providerKey = index.slice(0, sep)
  const provider = PROVIDER_PRESETS[providerKey]
  const endpoint = provider?.endpoints[Number(index.slice(sep + 1))]
  if (!endpoint) return
  modelForm.name = providerName(provider)
  modelForm.icon = providerKey
  modelForm.protocol = endpoint.protocol
  modelForm.baseURL = endpoint.baseURL
  if (endpoint.protocol === 'chatgpt') {
    modelForm.apiKey = ''
    modelForm.chatGPTAccountID = ''
    modelForm.copilotAccountID = ''
    modelForm.sessionHeader = ''
    void loadChatGPTAccounts()
  }
  if (endpoint.protocol === 'copilot') {
    modelForm.apiKey = ''
    modelForm.chatGPTAccountID = ''
    modelForm.copilotAccountID = ''
    modelForm.sessionHeader = ''
    void loadCopilotAccounts()
  }
  modelForm.model = ''
  modelForm.models = []
  // Clear any stale fetched model suggestions so "Fetch models" starts fresh.
  modelSuggestions.value = []
}

function openNewModelForm() {
  editingModel.value = null
  resetModelForm()
  selectedProvider.value = 'custom'
  testResult.value = null
  testError.value = ''
  showModelForm.value = true
}

function editModel(model: AIModelConfig) {
  editingModel.value = model
  modelSuggestions.value = []
  selectedProvider.value = 'custom'
  testResult.value = null
  testError.value = ''
  const names = effectiveModelNames(model)
  Object.assign(modelForm, { ...model, icon: model.icon || '', models: names, model: names[0] || '', requestTimeoutSeconds: normalizeAIRequestTimeoutSeconds(model.requestTimeoutSeconds) })
  modelAdvancedOpen.value = Boolean(
    model.proxyId || model.sessionHeader ||
    (model.userAgent && model.userAgent !== 'uniTerm') ||
    normalizeAIRequestTimeoutSeconds(model.requestTimeoutSeconds) !== DEFAULT_AI_REQUEST_TIMEOUT_SECONDS
  )
  showModelForm.value = true
}

async function removeModelConfirm(model: AIModelConfig) {
  try {
    await ElMessageBox.confirm(
      t('settings.modelDeleteConfirm', { name: model.name }),
      t('common.delete')
    )
    settingsStore.removeModel(model.id)
  } catch {
    // user cancelled
  }
}

// Copy an existing model as a new entry (name suffixed with "copy"; a
// numeric suffix when that name is taken too). The duplicate starts
// inactive with a fresh id.
function toggleModelEnabled(model: AIModelConfig, enabled: boolean) {
  settingsStore.updateModel(model.id, { enabled })
}

function duplicateModel(model: AIModelConfig) {
  const names = new Set(settingsStore.settings.ai.models.map(m => m.name))
  let name = `${model.name} copy`
  for (let i = 2; names.has(name); i++) name = `${model.name} copy ${i}`
  settingsStore.addModel({
    ...model,
    id: `model-${Date.now()}`,
    name,
  })
}

function saveModel() {
  modelForm.requestTimeoutSeconds = normalizeAIRequestTimeoutSeconds(modelForm.requestTimeoutSeconds)
  const names = effectiveModelNames({ models: modelForm.models, model: modelForm.model })
  const savedModels = { ...modelForm, models: names, model: names[0] || '' }
  if (editingModel.value) {
    settingsStore.updateModel(editingModel.value.id, savedModels)
  } else {
    settingsStore.addModel({
      id: `model-${Date.now()}`,
      name: modelForm.name || 'Unnamed',
      icon: modelForm.icon || undefined,
      baseURL: modelForm.baseURL,
      model: names[0] || '',
      models: names,
      apiKey: modelForm.apiKey,
      protocol: modelForm.protocol,
      chatGPTAccountID: modelForm.chatGPTAccountID || undefined,
      copilotAccountID: modelForm.copilotAccountID || undefined,
      userAgent: modelForm.userAgent || undefined,
      proxyId: modelForm.proxyId || undefined,
      sessionHeader: modelForm.sessionHeader || undefined,
      requestTimeoutSeconds: modelForm.requestTimeoutSeconds
    })
  }
  showModelForm.value = false
  editingModel.value = null
  resetModelForm()
}

function resetModelForm() {
  modelAdvancedOpen.value = false
  modelForm.id = ''
  modelForm.name = ''
  modelForm.icon = ''
  modelForm.baseURL = ''
  modelForm.model = ''
  modelForm.models = []
  modelForm.apiKey = ''
  modelForm.protocol = 'anthropic'
  modelForm.chatGPTAccountID = ''
  modelForm.copilotAccountID = ''
  modelForm.userAgent = 'uniTerm'
  modelForm.requestTimeoutSeconds = DEFAULT_AI_REQUEST_TIMEOUT_SECONDS
  modelForm.proxyId = ''
  modelForm.sessionHeader = ''
  modelSuggestions.value = []
}

function modelCredentialRef() {
  if (modelForm.protocol === 'chatgpt') return modelForm.chatGPTAccountID
  if (modelForm.protocol === 'copilot') return modelForm.copilotAccountID
  return modelForm.apiKey
}

function modelUsesAccountSignIn() {
  return modelForm.protocol === 'chatgpt' || modelForm.protocol === 'copilot'
}

function selectAllModels() {
  const merged = new Set(modelForm.models)
  for (const s of modelSuggestions.value) {
    if (s.value) merged.add(s.value)
  }
  modelForm.models = Array.from(merged)
}
function clearSelectedModels() {
  modelForm.models = []
}

async function fetchModelList() {
  const credentialRef = modelCredentialRef()
  if (!credentialRef || (!modelUsesAccountSignIn() && !modelForm.baseURL)) {
    msg.warning(t('settings.fetchModelsHint'))
    return
  }
  if (modelForm.protocol === 'chatgpt' && !selectedChatGPTAccount.value?.canUsePlan) {
    msg.warning(t('settings.chatgptPlanNotGrantedYet'))
    return
  }
  if (modelForm.protocol === 'copilot' && !selectedCopilotAccount.value?.usableForInference) {
    msg.warning('Select a GitHub account that is available for Copilot inference.')
    return
  }
  modelFetching.value = true
  modelSuggestions.value = []
  try {
    const models = await FetchModels(credentialRef, modelForm.baseURL, modelForm.protocol, modelForm.proxyId || '')
    modelSuggestions.value = (models || []).map((m: { id: string; display_name: string }) => ({
      value: m.id,
      label: m.display_name || m.id
    }))
    msg.success(t('settings.fetchModelsSuccess', { count: modelSuggestions.value.length }))
  } catch (e: any) {
    msg.error(t('settings.fetchModelsFailed'))
  } finally {
    modelFetching.value = false
  }
}

async function testConnection() {
  const credentialRef = modelCredentialRef()
  const probeModel = effectiveModelNames({ models: modelForm.models, model: modelForm.model })[0] || ''
  if (!credentialRef || (!modelUsesAccountSignIn() && !modelForm.baseURL) || !probeModel) {
    msg.warning(t('settings.testConnectionHint'))
    return
  }
  if (modelForm.protocol === 'chatgpt' && !selectedChatGPTAccount.value?.canUsePlan) {
    msg.warning(t('settings.chatgptPlanNotGrantedYet'))
    return
  }
  if (modelForm.protocol === 'copilot' && !selectedCopilotAccount.value?.usableForInference) {
    msg.warning('Select a GitHub account that is available for Copilot inference.')
    return
  }
  testingConnection.value = true
  testResult.value = null
  testError.value = ''
  try {
    const testMsg = JSON.stringify({
      // Issue #1738: probe mode — the backend only waits for the first stream
      // event, so reasoning models (e.g. Kimi For Coding) pass without having
      // to fit a completion into the tiny max_tokens budget.
      _uniterm_connectivity_probe: true,
      model: probeModel,
      request_timeout_seconds: normalizeAIRequestTimeoutSeconds(modelForm.requestTimeoutSeconds),
      max_tokens: 10,
      system: 'Reply with exactly the word: ok',
      messages: [{ role: 'user', content: 'Say ok' }]
    })
    await ChatCompletion(
      credentialRef,
      modelForm.baseURL,
      probeModel,
      testMsg,
      modelForm.protocol,
      modelForm.userAgent || '',
      modelForm.proxyId || '',
      `uniterm-test-${Date.now()}`,
      modelForm.sessionHeader || ''
    )
    testResult.value = true
    msg.success(t('settings.testSuccess'))
  } catch (e: any) {
    testResult.value = false
    testError.value = backendErrorText(e)
    msg.error(t('settings.testFailed'))
  } finally {
    testingConnection.value = false
  }
}

function getShellLabel(path: string): string {
  return getShellLabelBase(path, 'Local')
}

const bgPreview = ref('')

async function refreshBgPreview() {
  const name = localStateStore.state.backgroundImage
  bgPreview.value = name ? await GetBackgroundImage(name).catch(() => '') : ''
}

async function chooseBackground() {
  // Web mode: stage the image into the worker; SetBackgroundImage copies it
  // immediately, so the janitored (non-keep) staging area is fine.
  let path = ''
  if (await isWebServerMode()) {
    const staged = await pickAndStageLocalFileInBrowser('.png,.jpg,.jpeg,.webp')
    if (!staged) return
    path = staged.stagedPath
  } else {
    path = await OpenFileDialogFiltered(
      t('settings.bgChoose'),
      'Images',
      '*.png;*.jpg;*.jpeg;*.webp'
    )
  }
  if (!path) return
  try {
    const name = await SetBackgroundImage(path)
    await localStateStore.update({ backgroundImage: name, backgroundEnabled: true })
    await refreshBgPreview()
  } catch {
    msg.error(t('settings.bgUnsupported'))
  }
}

async function clearBackground() {
  await ClearBackgroundImage()
  await localStateStore.update({ backgroundImage: '' })
  bgPreview.value = ''
}

// The window frame is fixed at startup (Wails limitation) — changing it needs
// a restart. Persist the choice, then offer to relaunch the app.
async function onToggleSystemTitleBar(v: boolean) {
  await localStateStore.update({ systemTitleBar: v })
  try {
    await ElMessageBox.confirm(
      t('settings.titleBarRestartMsg'),
      t('settings.titleBarRestartTitle'),
      { confirmButtonText: t('settings.restartNow'), cancelButtonText: t('common.cancel'), type: 'warning' }
    )
  } catch {
    return
  }
  await RelaunchApp()
}
</script>

<style scoped>
.settings-tab {
  display: flex;
  width: 100%;
  height: 100%;
  background: var(--bg-base);
  color: var(--text-primary);
}

.settings-sidebar {
  width: 11.25rem;
  flex-shrink: 0;
  margin-left: 1.25rem;
  margin-right: 0.625rem;
  padding: 1rem 0;
  border-right: 1px solid var(--border-hover);
  transition: width 0.15s ease;
  /* Scroll independently when the window is too short for every category */
  overflow-y: auto;
  overflow-x: hidden;
}

.sidebar-collapse-btn {
  position: sticky;
  top: 0;
  z-index: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 1.75rem;
  height: 1.75rem;
  margin: 0 0.5rem 0.5rem;
  margin-left: auto;
  padding: 0;
  background: var(--bg-base);
  border: none;
  border-radius: var(--radius-sm);
  color: var(--text-secondary);
  transition: all 0.12s ease;
}

.sidebar-collapse-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

/* Collapsed: icons only, centered */
.settings-sidebar.no-anim,
.settings-sidebar.no-anim .settings-category,
.settings-sidebar.no-anim .sidebar-collapse-btn {
  transition: none;
}

.settings-sidebar.collapsed {
  width: 3.5rem;
  margin-left: 0.625rem;
  margin-right: 0.375rem;
}

.settings-sidebar.collapsed .sidebar-collapse-btn {
  margin-left: auto;
}

.settings-sidebar.collapsed .settings-category {
  justify-content: center;
  padding: 0.625rem 0.5rem;
  margin: 0 0.375rem;
  gap: 0;
}

.settings-nav-group {
  margin-bottom: 0.375rem;
}

.settings-nav-group-title {
  padding: 0.625rem 1.5rem 0.25rem;
  font-size: 0.6875rem;
  font-family: var(--font-ui);
  letter-spacing: 0.05em;
  text-transform: uppercase;
  color: var(--text-muted);
  user-select: none;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.settings-category {
  display: flex;
  align-items: center;
  gap: 0.625rem;
  padding: 0.625rem 1rem;
  margin: 0 0.5rem;
  font-size: 0.8125rem;
  font-family: var(--font-ui);
  user-select: none;
  color: var(--text-secondary);
  border-radius: var(--radius-sm);
  transition: all 0.12s ease;
  border-left: 0.1875rem solid transparent;
}

.settings-category:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

.settings-category.active {
  background: var(--accent-subtle);
  color: var(--accent);
  border-left-color: var(--accent);
  backdrop-filter: blur(0.5rem);
}

.category-icon {
  font-size: 1rem;
}

.category-label {
  line-height: 1;
}

.settings-panel {
  flex: 1;
  padding: 1.5rem 2rem;
  overflow-y: auto;
}

.settings-section {
  min-width: min(25rem, 100%);
  max-width: 1000px;
  margin: 0 auto;
}

/* Narrow windows (phone portrait): stack each setting card vertically so the
   control gets the full row instead of squeezing the title into one char
   per line. */
.settings-tab.narrow .setting-card {
  flex-direction: column;
  align-items: stretch;
  gap: 0.625rem;
}

.settings-tab.narrow .setting-control {
  min-width: 0;
}

.settings-tab.narrow .setting-control .el-select,
.settings-tab.narrow .setting-control .editor-select.el-select {
  width: 100%;
}

.section-title {
  font-size: 1.125rem;
  font-weight: 600;
  font-family: var(--font-ui);
  margin: 1.25rem 0 1.25rem 0;
  color: var(--text-primary);
}

/* A group heading inside a section, for options that belong to one feature.
   Matches top-level section headings so every group reads as a category. */
.subsection-title {
  font-size: 1.125rem;
  font-weight: 600;
  font-family: var(--font-ui);
  margin: 1.25rem 0 1.25rem 0;
  color: var(--text-primary);
}

/* One bordered surface per logical group; rows inside are separated by
   hairline dividers instead of each carrying its own box. */
.settings-group {
  display: flex;
  flex-direction: column;
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  overflow: hidden;
  backdrop-filter: blur(0.5rem);
}

.settings-group > * + * {
  border-top: 1px solid var(--border-subtle);
}

.setting-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding: 0.875rem 1.125rem;
  background: transparent;
  transition: background-color 0.12s ease;
}

.setting-card:hover {
  background: var(--bg-hover);
}

.setting-info {
  flex: 1;
  min-width: 0;
}

.setting-title {
  font-size: 0.8125rem;
  font-weight: 500;
  font-family: var(--font-ui);
  color: var(--text-primary);
  margin-bottom: 0.125rem;
}

.setting-desc {
  font-size: 0.6875rem;
  font-family: var(--font-ui);
  color: var(--text-muted);
  line-height: 1.4;
}

.mcp-concurrency-warning {
  color: var(--el-color-warning);
  margin-top: 0.375rem;
}

.mcp-client-field {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  width: 100%;
  min-width: 0;
}

.setting-control {
  flex-shrink: 0;
  min-width: 13.125rem;
}

.radius-slider {
  display: flex;
  align-items: center;
  gap: 0.625rem;
}

.radius-slider .el-slider {
  flex: 1;
}

.radius-value {
  min-width: 1.25rem;
  text-align: right;
  font-variant-numeric: tabular-nums;
  color: var(--text-secondary);
  font-size: 0.8125rem;
}

.theme-color-control {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 0.375rem;
}

.theme-swatches {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  align-items: center;
  gap: 0.375rem;
  /* 5 per row: the 10 presets form a tidy 5x2 grid. */
  max-width: 9rem;
}

.theme-swatch {
  position: relative;
  width: 1.375rem;
  height: 1.375rem;
  padding: 0;
  border: 1px solid var(--border-subtle);
  border-radius: 50%;
  cursor: pointer;
  background: var(--bg-surface);
  transition: transform 0.12s ease, box-shadow 0.12s ease;
}

.theme-swatch:hover {
  transform: scale(1.1);
}

.theme-swatch.default {
  background: linear-gradient(135deg, var(--bg-surface) 0 45%, var(--accent) 45% 100%);
}

.theme-swatch.active {
  box-shadow: 0 0 0 2px var(--bg-base), 0 0 0 3.5px var(--accent);
}

.theme-swatch.active::after {
  content: '';
  position: absolute;
  left: 38%;
  top: 22%;
  width: 22%;
  height: 42%;
  border: solid #fff;
  border-width: 0 1.5px 1.5px 0;
  transform: rotate(45deg);
  filter: drop-shadow(0 0 1px rgba(0, 0, 0, 0.5));
}

.theme-color-name {
  font-size: 0.75rem;
  color: var(--text-muted);
}

.theme-custom-row {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 0.5rem;
}

.theme-custom-row .hue-range {
  width: 6.5rem;
}

.theme-custom-dot {
  width: 1.125rem;
  height: 1.125rem;
  flex-shrink: 0;
  border: 1px solid var(--border-subtle);
  border-radius: 50%;
  box-sizing: border-box;
}

/* Action-button controls (e.g. the model list's "Add model") hug the right
   edge too — the select-oriented min-width leaves a lone button floating
   mid-card otherwise. */
.setting-control.action-control {
  min-width: 0;
  display: flex;
  justify-content: flex-end;
}

/* Keep the external-editor combobox the same width as the other select
   controls instead of the default 100% (the free-input form stretches). */
.setting-control .editor-select.el-select {
  width: 13.125rem;
}


/* The append button's width adds to the input's, so pin the whole group to
   the 13.125rem the sibling selects render at instead of letting it overflow. */
.setting-control .dir-input {
  width: 13.125rem;
}

.config-value {
  font-size: 0.8125rem;
  color: var(--text-secondary);
}

.settings-form { display: flex; flex-direction: column; gap: 0.25rem; }
.switch-mode-hint { font-size: 0.75rem; color: var(--text-muted); line-height: 1.4; }
.verify-field { display: flex; flex-direction: column; gap: 0.25rem; width: 100%; }

.form-error { color: var(--el-color-danger); font-size: 0.8125rem; margin-top: 0.5rem; }

.setting-control .el-select,
.setting-control .el-input-number {
  width: 100%;
}

.theme-select-row {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  width: 100%;
}

.theme-select-row .el-select {
  flex: 1;
  min-width: 0;
  width: auto;
}

/* Model cards live inside a settings group, so they are rows like the
   setting cards — separated by dividers rather than boxed individually. */
.model-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding: 0.75rem 1.125rem;
  background: transparent;
  transition: background-color 0.12s ease;
}

.model-card:hover {
  background: var(--bg-hover);
}

.model-card.disabled .model-main {
  opacity: 0.5;
}

.model-main {
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
  flex: 1;
  min-width: 0;
}

.model-name {
  font-size: 0.8125rem;
  font-weight: 500;
  color: var(--text-primary);
}

.model-detail {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.6875rem;
  font-family: var(--font-mono);
  color: var(--text-muted);
}

.model-actions {
  display: flex;
  align-items: center;
  gap: 0.125rem;
  flex-shrink: 0;
}

/* Icon-only link buttons: the global .el-button padding (0.875rem per side)
   is far too wide for a 14px icon; keep the hit area compact. */
.model-actions .el-button.is-link {
  width: 1.5rem;
  height: 1.5rem !important;
  padding: 0.25rem !important;
}

/* Unified right-side action spacing: Element Plus adds a 12px margin-left
   between adjacent buttons, which stacks on top of flex gaps. Reset it in
   every action row so one gap value controls the spacing. */
.model-actions .el-button + .el-button,
.settings-row-actions .el-button + .el-button,
.kb-actions .el-button + .el-button,
.repo-actions .el-button + .el-button,
.repo-actions-left .el-button + .el-button,
.bg-image-row .el-button + .el-button,
.inline-add-row .el-button + .el-button,
.theme-select-row .el-button + .el-button,
.model-fetch-row .el-button + .el-button,
.model-dialog-footer .el-button + .el-button {
  margin-left: 0;
}

.settings-row-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.375rem;
}

.mcp-client-card { gap: 0.75rem; }
.mcp-client-icon { flex-shrink: 0; color: var(--text-muted); }
.mcp-client-main { flex: 1; min-width: 0; }
.mcp-client-heading, .mcp-client-details { display: flex; align-items: center; gap: 0.625rem; min-width: 0; }
.mcp-client-details { margin-top: 0.25rem; font-size: 0.6875rem; color: var(--text-muted); }
.mcp-client-name, .mcp-client-endpoint, .mcp-client-status { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.mcp-client-name { min-width: 0; }
.mcp-client-transport { flex-shrink: 0; padding: 0.0625rem 0.375rem; border-radius: var(--radius-sm); background: var(--bg-hover); color: var(--text-secondary); font-size: 0.625rem; line-height: 1.5; white-space: nowrap; }
.mcp-client-endpoint { min-width: 0; font-family: var(--font-mono); }
.mcp-client-status { flex-shrink: 0; max-width: 45%; }
.mcp-client-status.connected { color: var(--el-color-success); }
.mcp-client-actions { align-items: center; }

/* MCP settings */
.mcp-running {
  color: var(--el-color-success);
}
.mcp-running.mcp-error {
  color: var(--el-color-danger);
}
.mcp-token-controls {
  display: flex;
  gap: 0.5rem;
  align-items: center;
}
.mcp-token-icon {
  margin-right: 0.5rem;
  color: var(--text-muted);
}
.mcp-token-scope {
  margin-left: 0.5rem;
  padding: 0.0625rem 0.375rem;
  border-radius: 0.25rem;
  font-size: 0.75em;
  color: var(--text-muted);
  background: var(--el-fill-color-light);
}

/* Token cards reuse .model-main (column layout for AI models); force the
   icon and name onto one row. */
.mcp-token-main {
  flex-direction: row;
  align-items: center;
}

.about-content {
  text-align: left;
  padding: 1.25rem 0;
}
.about-appname {
  font-size: 1.75rem;
  font-weight: 600;
  color: var(--text-primary);
  margin-bottom: 0.75rem;
}
.about-desc {
  font-size: 0.875rem;
  color: var(--text-secondary);
  margin: 0 0 1.5rem 0;
  line-height: 1.6;
  max-width: 25rem;
}
.about-version {
  font-size: 0.75rem;
  color: var(--text-muted);
  font-family: var(--font-mono);
}
.about-links {
  display: flex;
  flex-wrap: wrap;
  gap: 1rem;
  margin-top: 0.75rem;
}
.about-link {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  font-size: 0.75rem;
  color: var(--accent);
  text-decoration: none;
  transition: opacity 0.12s ease;
}
.about-link:hover {
  opacity: 0.8;
  text-decoration: underline;
}
.about-link-icon {
  width: 0.875rem;
  height: 0.875rem;
  flex-shrink: 0;
  opacity: 0.7;
}

.section-desc {
  font-size: 0.8125rem;
  color: var(--text-secondary);
  margin: 0.75rem 0;
  line-height: 1.5;
}

.sync-card {
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  margin-bottom: 1rem;
  overflow: hidden;
}

.sync-card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 0.8125rem;
  font-weight: 600;
  font-family: var(--font-ui);
  color: var(--text-primary);
  padding: 0.5rem 0.75rem 0.5rem 1.125rem;
  background: var(--bg-hover);
  border-bottom: 1px solid var(--border-subtle);
}

.sync-card-body {
  padding: 1rem 1.125rem;
}

.sync-card-body.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.75rem;
  padding: 1.75rem 1.125rem;
}

.empty-text {
  font-size: 0.8125rem;
  color: var(--text-muted);
  margin: 0;
}

/* Repo config */
.repo-info {
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
  margin-bottom: 0.75rem;
}

.repo-info-row {
  display: flex;
  gap: 0.75rem;
  font-size: 0.8125rem;
}

.repo-label {
  color: var(--text-muted);
  min-width: 4.375rem;
  flex-shrink: 0;
}

.repo-value {
  color: var(--text-primary);
  font-family: var(--font-mono);
  word-break: break-all;
}

.repo-warning {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.625rem 0.875rem;
  background: var(--el-color-warning-light-9);
  border: 1px solid var(--el-color-warning-light-5);
  border-radius: var(--radius-sm);
  margin-bottom: 0.875rem;
  color: var(--el-color-warning-dark-2);
  font-size: 0.75rem;
  line-height: 1.5;
}

.repo-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.375rem;
}

.repo-actions-left {
  display: flex;
  align-items: center;
  gap: 0.375rem;
}

/* Sync status */
.sync-status {
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
  margin-bottom: 0.875rem;
}

.sync-status-row {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  font-size: 0.8125rem;
}

.sync-label {
  color: var(--text-muted);
  min-width: 4.375rem;
  flex-shrink: 0;
}

.sync-value {
  color: var(--text-primary);
}

.sync-tag {
  font-size: 0.6875rem;
  padding: 0.125rem 0.5rem;
  border-radius: var(--radius-sm);
  font-weight: 500;
}

.sync-tag.success {
  background: var(--el-color-success-light-9);
  color: var(--el-color-success-dark-2);
}

.sync-tag.failed {
  background: var(--el-color-danger-light-9);
  color: var(--el-color-danger-dark-2);
}

.sync-error {
  align-items: flex-start;
}

.error-text {
  color: var(--el-color-danger);
}

.sync-actions-row {
  margin-bottom: 0.875rem;
}

.sync-auto-row {
  display: flex;
  align-items: center;
  gap: 0.625rem;
  padding-top: 0.875rem;
  padding-bottom: 0.875rem;
  border-top: 1px solid var(--border-subtle);
}

.sync-auto-label {
  font-size: 0.8125rem;
  font-weight: 500;
  color: var(--text-primary);
}

.sync-auto-desc {
  font-size: 0.75rem;
  color: var(--text-muted);
  flex: 1;
}

.sync-scope-row {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0.5rem;
  padding-top: 0.875rem;
  border-top: 1px solid var(--border-subtle);
}

.sync-scope-row :deep(.el-checkbox-group) {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem 1rem;
}

.sync-scope-header {
  display: flex;
  align-items: baseline;
  gap: 0.5rem;
}

.scope-hint {
  font-size: 0.75rem;
  color: var(--text-muted);
  line-height: 1.4;
}

.model-dialog-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 0.375rem;
}

.model-dialog-footer-right {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  flex-shrink: 0;
}

.model-test-result {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  margin: -0.25rem 0 0.75rem 5rem;
  font-size: 0.8125rem;
}

.model-dialog-test-error {
  font-size: 0.75rem;
  color: var(--error);
  word-break: break-all;
}

.model-advanced {
  margin-bottom: 0.75rem;
}

.model-advanced-toggle {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--text-secondary);
  font-family: var(--font-ui);
  font-size: 0.8125rem;
  cursor: pointer;
}

.model-advanced-toggle:hover {
  color: var(--text-primary);
}

.model-advanced-arrow {
  transition: transform 0.15s ease;
}

.model-advanced-arrow.open {
  transform: rotate(90deg);
}

.model-advanced-body {
  margin-top: 0.75rem;
}

.model-form-row {
  display: flex;
  gap: 0.75rem;
}

.model-form-row > .el-form-item {
  flex: 1;
  min-width: 0;
}

.model-fetch-row {
  display: flex;
  gap: 0.375rem;
  width: 100%;
}

.model-fetch-row .el-button,
.model-dialog-footer .el-button {
  margin-left: 0;
}
.model-autocomplete {
  flex: 1;
}

.model-option-row {
  display: flex;
  align-items: center;
  gap: 0.375rem;
}

.model-option-check {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 0.875rem;
  height: 0.875rem;
  flex-shrink: 0;
  color: var(--accent);
}

.model-selected-list {
  width: 100%;
  display: flex;
  flex-wrap: wrap;
  gap: 0.375rem;
  margin-top: 0.5rem;
  max-height: 8rem;
  overflow-y: auto;
  padding-right: 0.25rem;
}

.model-selected-tag {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  padding: 0.125rem 0.3125rem 0.125rem 0.5rem;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: var(--bg-hover);
  color: var(--text-secondary);
  font-size: 0.75rem;
  line-height: 1.4;
}

.model-selected-name {
  max-width: 16rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.model-selected-remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
}

.model-selected-remove:hover {
  color: var(--error);
}

/* ── Inline select + "+" rows (proxy quick-create, mirrors ConnectionForm) ── */
.inline-add-row {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  width: 100%;
}
.inline-add-btn {
  flex-shrink: 0;
  width: 2rem;
  height: 2rem;
  padding: 0;
}

.about-update-actions {
  margin-top: 1.25rem;
}
.about-auto-check {
  margin-top: 0.75rem;
  font-size: 0.8125rem;
  font-family: var(--font-ui);
}
.about-update-source {
  margin-top: 0.625rem;
  display: flex;
  align-items: center;
  gap: 0.5rem;
  font-size: 0.8125rem;
  font-family: var(--font-ui);
}
.about-update-source-select {
  width: 11.875rem;
}

.kb-key {
  display: inline-block;
  padding: 0.125rem 0.5rem;
  background: var(--bg-overlay);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  /* UI font so macOS modifier symbols (⌘⌥⇧) render with their native
     system-font shapes instead of the thin mono fallback glyphs. */
  font-family: var(--font-ui);
  font-size: 0.75rem;
  color: var(--text-primary);
}

.kb-table {
  width: 100%;
  /* min-width keeps the columns (and the action buttons row) from being
     squeezed on narrow panes; percentages keep the five tables aligned. */
  min-width: 22rem;
  table-layout: fixed;
  border-collapse: collapse;
  font-size: 0.8125rem;
}

.kb-table th:first-child {
  width: 30%;
}

.kb-table th:nth-child(2) {
  width: 38%;
}

.kb-table th:nth-child(3) {
  width: 25%;
}

.kb-table th, .kb-table td {
  padding: 0.625rem 0.75rem;
  text-align: left;
  border-bottom: 1px solid var(--border-subtle);
}

.kb-table th {
  color: var(--text-muted);
  font-weight: 500;
  font-size: 0.75rem;
  text-transform: uppercase;
}

.kb-table tbody tr:hover {
  background: var(--bg-hover);
}

.kb-hint {
  margin-top: 0.125rem;
  font-size: 0.75rem;
  color: var(--text-muted);
}

.kb-modifier-note {
  margin: 0 0 0.625rem;
}

/* Must stay a table-cell: display:flex on the <td> removes it from the row's
   shared-height layout and the column drifts out of line when buttons wrap. */
.kb-actions {
  vertical-align: middle;
  white-space: normal;
}

.kb-actions .el-button {
  margin: 0 0.375rem 0.375rem 0;
}

.kb-actions .el-button + .el-button {
  margin-left: 0;
}

.bg-image-row { display: flex; align-items: center; gap: 0.375rem; }
.bg-thumb {
  width: 4rem; height: 2.5rem; border-radius: var(--radius-sm);
  background-size: cover; background-position: center;
  border: 1px solid var(--border-subtle);
}

/* Provider picker trigger — styled like the surrounding form inputs. */
.provider-trigger {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.375rem;
  width: 100%;
  padding: 0.375rem 0.625rem;
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  color: var(--text-secondary);
  font-size: 0.8125rem;
  /* <button> doesn't inherit the document font by default — match the inputs. */
  font-family: inherit;
  cursor: pointer;
  transition: border-color 0.1s ease;
}
.provider-trigger:hover {
  background: var(--bg-hover);
}

.provider-trigger-main {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  min-width: 0;
}

.provider-trigger-icon {
  flex-shrink: 0;
  font-size: 0.9375rem;
}

.model-icon-option {
  display: inline-flex;
  align-items: center;
  gap: 0.5rem;
}

.model-card-title {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
}

.model-card-icon {
  font-size: 0.9375rem;
  color: var(--text-secondary);
}

.provider-menu-search {
  position: sticky;
  top: 0;
  z-index: 1;
  padding: 0.25rem 0.375rem 0.375rem;
  background: var(--bg-surface);
}

.provider-menu-search .el-input {
  width: 13rem;
}

.provider-menu-empty {
  padding: 0.5rem 0.875rem;
  font-size: 0.75rem;
  color: var(--text-muted);
}

.provider-trigger-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* Non-clickable section header inside the provider menu. */
.menu-group-label {
  padding: 0.375rem 0.875rem 0.125rem;
  font-size: 0.6875rem;
  color: var(--text-muted, var(--text-disabled));
  user-select: none;
  white-space: nowrap;
}
</style>
