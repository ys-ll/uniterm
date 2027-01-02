<template>
  <el-dialog append-to-body v-model="visible" :title="isEdit ? t('conn.editTitle') : t('conn.newTitle')" width="45rem" class="conn-dialog" @opened="onDialogOpened" @closed="onDialogClosed">
    <div class="conn-layout">
      <!-- Left sidebar: category icons -->
      <div class="conn-categories">
        <div
          v-for="cat in categories"
          :key="cat.key"
          class="cat-item"
          :class="{ active: category === cat.key }"
          @click="onCategorySelect(cat.key)"
        >
          <component :is="cat.icon" :size="'1.25rem'" />
          <span>{{ cat.label }}</span>
        </div>
      </div>

      <!-- Right content: sub-type grid + form -->
      <div class="conn-main">
        <!-- Sub-type icon grid. Other categories lay out every entry directly.
             The SQL category pins one row — 5 fixed databases, a live mirror
             slot, and the toggle fixed at the row's right edge — and expanded,
             the remaining types flow alphabetically on their own rows below. -->
        <div v-if="category !== 'sql'" class="subtype-grid">
          <button
            v-for="st in currentSubTypes"
            :key="st.type + (st.dbType || '') + (st.containerRuntime || '')"
            class="subtype-btn"
            :class="{ active: isSubTypeActive(st) }"
            @click="selectType(st)"
          >
            <el-icon size="1.125rem"><component :is="st.icon" /></el-icon>
            <span>{{ st.label }}</span>
          </button>
        </div>
        <template v-else>
          <!-- SQL block: pinned row + (expanded) filterable extra rows. The
               block wrapper carries the full-width divider, and the expanded
               area renders as a form row with its own field label. -->
          <div class="sql-types-block">
            <div class="subtype-grid">
              <button
                v-for="st in sqlPinnedRow"
                :key="st.type + (st.dbType || '') + (st.containerRuntime || '')"
                class="subtype-btn"
                :class="{ active: isSubTypeActive(st) }"
                @click="selectType(st)"
              >
                <el-icon size="1.125rem"><component :is="st.icon" /></el-icon>
                <span>{{ st.label }}</span>
              </button>
              <button
                class="subtype-btn more-toggle"
                :class="{ active: sqlTypesExpanded }"
                @click="onToggleSqlExpanded"
              >
                <component :is="sqlTypesExpanded ? ChevronUp : ChevronDown" :size="'1.125rem'" />
                <span>{{ sqlTypesExpanded ? t('conn.fewerDbTypes') : t('common.more') }}</span>
              </button>
            </div>
            <!-- Same top-label structure and styling as the form items below;
                 label-position is set explicitly since this sits outside el-form. -->
            <el-form-item
              v-if="sqlTypesExpanded"
              label-position="top"
              :label="t('conn.dbTypeLabel')"
              class="subtype-more-item"
            >
              <el-input
                v-model="sqlTypeFilter"
                class="subtype-more-filter"
                clearable
                :placeholder="t('conn.searchDbTypes')"
              />
              <div v-if="sqlMoreSubTypes.length > 0" class="subtype-grid subtype-grid-more">
                <button
                  v-for="st in sqlMoreSubTypes"
                  :key="'more-' + st.type + (st.dbType || '') + (st.containerRuntime || '')"
                  class="subtype-btn"
                  :class="{ active: st.type !== 'add-database' && isSubTypeActive(st) }"
                  @click="onSubTypeClick(st)"
                >
                  <el-icon size="1.125rem"><component :is="st.icon" /></el-icon>
                  <span>{{ st.label }}</span>
                </button>
              </div>
              <div v-else class="subtype-more-empty">{{ t('conn.noMatchingDbTypes') }}</div>
            </el-form-item>
          </div>
        </template>

        <!-- Form fields -->
        <div class="conn-fields">
          <el-form label-position="top" :model="form" require-asterisk-position="right" @submit.prevent="onSave">
            <div class="name-group-row">
              <el-form-item :label="t('conn.icon')" class="icon-field">
                <button
                  type="button"
                  class="icon-edit-btn"
                  :style="{ color: iconPreviewColor }"
                  :title="t('conn.iconAppearance')"
                  :aria-label="t('conn.iconAppearance')"
                  @click="iconPickerVisible = true"
                >
                  <el-icon size="1rem"><component :is="iconPreview" /></el-icon>
                </button>
              </el-form-item>
              <el-form-item :label="t('conn.name')" class="name-field">
                <el-input v-model="form.name" :placeholder="t('conn.namePlaceholder')" class="name-input" />
              </el-form-item>
              <el-form-item :label="t('conn.group')" class="group-field">
                <el-tree-select
                  v-model="selectedGroupId" filterable
                  :data="groupSelectTreeData"
                  :render-after-expand="false"
                  check-strictly
                  clearable
                  :placeholder="t('conn.noGroup')"
                  class="group-select"
                  @change="onGroupSelect"
                />
              </el-form-item>
              <el-form-item :label="t('conn.tabColor')" class="tab-color-field">
                <el-popover
                  v-model:visible="tabColorPopoverVisible"
                  trigger="click"
                  placement="bottom-end"
                  width="auto"
                >
                  <template #reference>
                    <button
                      type="button"
                      class="icon-edit-btn tab-color-btn"
                      :class="{ 'has-color': !!tabColorPreviewRgb }"
                      :title="t('conn.tabColor')"
                      :aria-label="t('conn.tabColor')"
                    >
                      <span
                        class="tab-color-preview"
                        :style="tabColorPreviewRgb ? { background: `rgb(${tabColorPreviewRgb})` } : undefined"
                      ></span>
                    </button>
                  </template>
                  <div class="tab-color-row">
                    <button
                      type="button"
                      class="tab-color-swatch tab-color-none"
                      :class="{ selected: !form.color }"
                      :title="t('conn.colorNone')"
                      :aria-label="t('conn.colorNone')"
                      @click="selectTabColor('')"
                    ><Check v-if="!form.color" :size="14" /></button>
                    <button
                      v-for="opt in TAB_COLOR_OPTIONS"
                      :key="opt.key"
                      type="button"
                      class="tab-color-swatch"
                      :class="{ selected: form.color === opt.key }"
                      :style="{ background: `rgb(${opt.rgb})` }"
                      :title="t(opt.i18nKey)"
                      :aria-label="t(opt.i18nKey)"
                      @click="selectTabColor(opt.key)"
                    ><Check v-if="form.color === opt.key" :size="14" /></button>
                  </div>
                </el-popover>
              </el-form-item>
            </div>
            <!-- ── Local/WSL file browser: distro ── -->
            <template v-if="form.type === 'local-file' || form.type === 'wsl-file'">
              <el-form-item v-if="form.type === 'wsl-file'" :label="t('conn.wslDistro')" required>
                <el-select v-model="form.shellPath" filterable allow-create clearable>
                  <el-option
                    v-for="sh in wslShellOptions"
                    :key="sh.value"
                    :label="sh.label"
                    :value="sh.value"
                  />
                </el-select>
              </el-form-item>
            </template>
            <el-form-item v-if="form.type === 'redis' || form.type === 'valkey'" :label="t('conn.redisMode')">
              <el-radio-group v-model="form.redisMode">
                <el-radio-button value="standalone">{{ t('conn.redisModeStandalone') }}</el-radio-button>
                <el-radio-button value="sentinel">{{ t('conn.redisModeSentinel') }}</el-radio-button>
              </el-radio-group>
            </el-form-item>
            <div v-if="isRedisSentinel" class="field-row">
              <el-form-item :label="t('conn.redisMasterName')" required>
                <el-input v-model="form.redisMasterName" placeholder="mymaster" />
              </el-form-item>
              <el-form-item :label="t('conn.redisSentinels')" required>
                <el-input v-model="form.redisSentinels" :placeholder="t('conn.redisSentinelsPlaceholder')" />
              </el-form-item>
            </div>
            <div v-if="!isSqliteDb && form.type !== 'local' && form.type !== 'wsl' && form.type !== 'local-file' && form.type !== 'wsl-file' && form.type !== 'serial' && form.type !== 'k8s' && form.type !== 'container' && !isRedisSentinel" class="host-port-row">
              <el-form-item :label="form.type === 's3' ? 'Endpoint' : form.type === 'webdav' || form.type === 'web' ? 'URL' : t('conn.host')" :required="form.type !== 'web'" class="host-field">
                <el-input ref="hostInputRef" v-model="form.host" class="host-input" :placeholder="form.type === 's3' ? 'e.g. https://s3.amazonaws.com' : form.type === 'webdav' ? 'https://dav.example.com/dav/' : form.type === 'web' ? t('conn.webUrlPlaceholder') : t('conn.hostPlaceholder')" />
                <div v-if="form.type === 'web'" class="field-hint">{{ t('conn.webUrlHint') }}</div>
              </el-form-item>
              <el-form-item v-if="form.type !== 's3' && form.type !== 'webdav' && form.type !== 'web'" :label="t('conn.port')" class="port-field">
                <el-input-number v-model="form.port" :min="0" :max="65535" class="port-input" />
              </el-form-item>
            </div>
            <el-form-item v-if="isSqliteDb" :label="t('db.sqlitePath')" required>
              <div class="host-port-row">
                <el-input v-model="form.host" style="flex: 1; min-width: 0" :placeholder="t('db.sqlitePathPlaceholder')" />
                <el-button @click="selectSqliteFile">{{ t('db.sqliteBrowse') }}</el-button>
              </div>
            </el-form-item>
            <div v-if="supportsIdentityAuth" class="auth-type-row">
              <el-form-item :label="t('conn.authType')" class="auth-type-item">
                <el-radio-group v-model="form.authType">
                  <el-radio-button v-if="supportsIdentityAuth" value="identity">{{ t('conn.identity') }}</el-radio-button>
                  <el-radio-button value="password">{{ t('conn.password') }}</el-radio-button>
                  <el-radio-button v-if="!webServerMode && (form.type === 'ssh' || form.type === 'scp' || form.type === 'sftp' || form.type === 'mosh' || form.type === 'x11-desktop')" value="key">{{ t('conn.keyPath') }}</el-radio-button>
                  <el-radio-button v-if="form.type === 'ssh' || form.type === 'scp' || form.type === 'sftp' || form.type === 'mosh' || form.type === 'x11-desktop'" value="keyText">{{ t('conn.keyText') }}</el-radio-button>
                  <el-radio-button v-if="((form.type === 'ssh' || form.type === 'scp' || form.type === 'sftp' || form.type === 'mosh' || form.type === 'x11-desktop') || form.type === 'winrm') && !isMobilePlatform() && !webServerMode" value="kerberos">{{ t('conn.kerberos') }}</el-radio-button>
                  <el-radio-button v-if="(isWindows || isMac) && (form.type === 'ssh' || form.type === 'scp' || form.type === 'sftp' || form.type === 'mosh' || form.type === 'x11-desktop')" value="agent">{{ t('conn.sshAgent') }}</el-radio-button>
                  <el-radio-button v-if="isElasticsearch" value="apikey">{{ t('conn.esAuthApiKey') }}</el-radio-button>
                </el-radio-group>
              </el-form-item>
              <el-form-item v-if="isSSHAlgoType && form.authType !== 'kerberos'" :label="t('conn.otp')" class="totp-toggle-item">
                <el-switch v-model="otpEnabled" />
              </el-form-item>
            </div>
            <div v-if="form.authType === 'identity' && !otpEnabled && selectedIdentityHasOTP" class="field-hint otp-inherit-hint">
              {{ t('conn.otpFromIdentity') }}
            </div>
            <div v-if="form.authType === 'identity' && supportsIdentityAuth" class="field-row">
              <el-form-item :label="t('conn.identity')">
                <el-select v-model="form.identityId" filterable style="width: 100%" @change="onIdentitySelect">
                  <el-option :label="`+ ${t('conn.newIdentity')}`" value="__new__" />
                  <el-option v-for="id in selectableIdentities" :key="id.id" :label="`${id.name} (${id.username})`" :value="id.id" />
                </el-select>
              </el-form-item>
              <el-form-item v-if="showsIdentityUserField" :label="t('conn.identityUserOverride')">
                <el-input v-model="form.user" :placeholder="t('conn.identityUserOverrideHint')" />
              </el-form-item>
            </div>
            <div class="field-row">
              <el-form-item v-if="form.authType !== 'identity' && !(form.type === 'winrm' && form.authType === 'kerberos') && form.type !== 'spice' && !(form.type === 'database' && form.dbType === 'rqlite') && !isSqliteDb && form.type !== 'local' && form.type !== 'wsl' && form.type !== 'local-file' && form.type !== 'wsl-file' && form.type !== 'serial' && form.type !== 'tcp' && form.type !== 'k8s' && form.type !== 'container' && form.type !== 'web' && !isEsApiKey" :label="form.type === 's3' ? 'Access Key' : t('conn.user')">
                <el-input v-model="form.user" :placeholder="form.type === 's3' ? 'Access Key ID' : (form.type === 'vnc' ? t('conn.vncUserPlaceholder') : t('conn.userPlaceholder'))" />
              </el-form-item>
              <el-form-item v-if="form.type !== 'local' && form.type !== 'wsl' && form.type !== 'local-file' && form.type !== 'wsl-file' && form.type !== 'serial' && form.type !== 'tcp' && form.type !== 'k8s' && form.type !== 'container' && form.type !== 'web' && form.authType !== 'identity' && ((form.authType === 'password') || (form.type === 'winrm' && form.authType !== 'kerberos') || form.type === 'vnc' || form.type === 'spice' || form.type === 'database' || form.type === 'telnet' || form.type === 'ftp' || form.type === 'smb' || form.type === 'webdav' || form.type === 's3' || isElasticsearch) && !(form.type === 'database' && form.dbType === 'rqlite') && !isSqliteDb" :label="form.type === 's3' ? 'Secret Key' : (isEsApiKey ? t('conn.esApiKey') : t('conn.password'))">
                <el-input v-model="form.password" type="password" show-password :key="passwordInputKey" :placeholder="form.type === 's3' ? 'Secret Access Key' : (isEsApiKey ? t('conn.esApiKeyPlaceholder') : '')" />
              </el-form-item>
            </div>
            <el-form-item v-if="form.authType === 'kerberos' && !isMobilePlatform() && !webServerMode" :label="t('conn.kerberos')">
              <div class="field-hint">{{ t('conn.kerberosHint') }}</div>
            </el-form-item>
            <el-form-item v-if="form.authType === 'kerberos' && !isMobilePlatform() && !webServerMode" :label="t('conn.kerberosRealm')">
              <el-input v-model="form.kerberosRealm" :placeholder="t('conn.kerberosRealmPlaceholder')" />
              <div class="field-hint">{{ t('conn.kerberosRealmHint') }}</div>
            </el-form-item>
            <template v-if="isElasticsearch">
              <el-form-item :label="t('conn.esUseSsl')">
                <el-switch v-model="form.esUseSsl" />
              </el-form-item>
              <el-form-item v-if="form.esUseSsl" :label="t('conn.esSkipVerify')">
                <div class="nla-row">
                  <el-switch v-model="form.esSkipVerify" />
                  <span class="field-hint hint-after-switch">{{ t('conn.esSkipVerifyHint') }}</span>
                </div>
              </el-form-item>
            </template>
            <div v-if="isRedisSentinel" class="field-row">
              <el-form-item :label="t('conn.sentinelUser')">
                <el-input v-model="form.sentinelUser" :placeholder="t('conn.sentinelAuthHint')" />
              </el-form-item>
              <el-form-item :label="t('conn.sentinelPassword')">
                <el-input v-model="form.sentinelPassword" type="password" show-password :key="passwordInputKey" :placeholder="t('conn.sentinelAuthHint')" />
              </el-form-item>
            </div>
            <el-form-item v-if="!webServerMode && form.authType === 'key' && (form.type === 'ssh' || form.type === 'scp' || form.type === 'sftp' || form.type === 'mosh' || form.type === 'x11-desktop')" :label="t('conn.keyPath')">
              <el-input v-model="form.keyPath" :placeholder="t('conn.keyPathPlaceholder')">
                <template #append>
                  <div class="key-path-actions">
                    <el-tooltip :content="t('conn.selectKeyFile')" placement="top">
                      <el-button :aria-label="t('conn.selectKeyFile')" @click="selectKeyFile">
                        <el-icon size="1rem"><FolderOpen /></el-icon>
                      </el-button>
                    </el-tooltip>
                    <span class="key-path-divider" aria-hidden="true"></span>
                    <el-tooltip :content="t('conn.useDefaultKey')" placement="top">
                      <el-button :aria-label="t('conn.useDefaultKey')" @click="useDefaultKeyPath">
                        <el-icon size="1rem"><KeyRound /></el-icon>
                      </el-button>
                    </el-tooltip>
                  </div>
                </template>
              </el-input>
            </el-form-item>
            <el-form-item v-if="form.authType === 'keyText' && (form.type === 'ssh' || form.type === 'scp' || form.type === 'sftp' || form.type === 'mosh' || form.type === 'x11-desktop')" :label="t('conn.keyContent')">
              <template v-if="!keyContentRevealed">
                <el-button size="small" @click="keyContentRevealed = true">
                  <el-icon size="0.875rem"><Eye /></el-icon>
                  <span style="margin-left: 0.25rem">{{ t('conn.keyTextReveal') }}</span>
                </el-button>
              </template>
              <template v-else>
                <el-input
                  v-model="form.keyContent"
                  type="textarea"
                  :rows="7"
                  class="key-text-area mono"
                  :placeholder="t('conn.keyContentPlaceholder')"
                  spellcheck="false"
                />
                <div class="key-content-actions">
                  <el-button size="small" @click="keyContentRevealed = false">
                    <el-icon size="0.875rem"><EyeOff /></el-icon>
                    <span style="margin-left: 0.25rem">{{ t('conn.keyTextHide') }}</span>
                  </el-button>
                  <el-button size="small" @click="importKeyText">
                    <el-icon size="0.875rem"><FolderOpen /></el-icon>
                    <span style="margin-left: 0.25rem">{{ t('conn.importFromFile') }}</span>
                  </el-button>
                </div>
              </template>
            </el-form-item>
            <el-form-item v-if="(form.authType === 'key' || form.authType === 'keyText') && (form.type === 'ssh' || form.type === 'scp' || form.type === 'sftp' || form.type === 'mosh' || form.type === 'x11-desktop')" :label="t('conn.keyPassphrase')">
              <el-input v-model="form.password" type="password" show-password :key="passwordInputKey" :placeholder="t('conn.keyPassphrasePlaceholder')" />
            </el-form-item>
            <template v-if="isSSHAlgoType && form.authType !== 'kerberos' && otpEnabled">
              <el-form-item :label="t('conn.otpType')">
                <el-select v-model="otpType">
                  <el-option value="separate" :label="t('conn.otpSeparate')" />
                  <template v-if="canAppendOTP">
                    <el-option value="append" :label="t('conn.otpAppend')" />
                    <el-option value="append-ask" :label="t('conn.otpAppendAsk')" />
                  </template>
                </el-select>
                <div v-if="form.totpMode === 'append'" class="field-hint">{{ t('conn.otpAppendHint') }}</div>
              </el-form-item>
              <el-form-item v-if="form.totpMode === 'append'" :label="t('conn.otpReuse')">
                <el-input-number v-model="form.totpReuseMinutes" :min="0" :max="1440" :step="1" />
                <div class="field-hint">{{ t('conn.otpReuseHint') }}</div>
              </el-form-item>
              <el-form-item v-if="form.totpEnabled" :label="t('conn.totpSecret')" required>
                <el-input v-model="form.totpSecret" type="password" show-password :key="passwordInputKey" autocomplete="new-password" :placeholder="t('conn.totpSecretPlaceholder')" />
                <div class="field-hint">{{ t('conn.totpHint') }}</div>
                <!-- Live code for bastion web-console binding (#1583). Uses the
                     secret as typed, so it also works before the host is saved. -->
                <div v-if="form.totpSecret" class="totp-current">
                  <div class="totp-current-label">{{ t('conn.totpCurrentCode') }}</div>
                  <TotpCodePanel :secret="form.totpSecret" :active="visible" />
                  <div class="field-hint">{{ t('conn.totpCodeHint') }}</div>
                </div>
              </el-form-item>
            </template>
            <el-form-item v-if="(form.type === 'database' && form.dbType !== 'rqlite' && form.dbType !== 'sqlite' && form.dbType !== 'redis' && form.dbType !== 'elasticsearch') || form.type === 'mongodb'" :label="form.type === 'database' && form.dbType === 'oracle' ? t('db.serviceName') : t('db.databases')" :required="requiresDbName(form.dbType) || (form.type === 'database' && form.dbType === 'oracle')">
              <el-input v-model="form.dbName" :placeholder="form.type === 'database' && form.dbType === 'oracle' ? t('db.serviceNamePlaceholder') : t('db.databases')" />
            </el-form-item>
            <el-form-item v-if="form.type === 'local' || form.type === 'wsl'" :label="t('conn.shell')">
              <el-select v-model="form.shellPath" filterable allow-create clearable>
                <template #label="{ label, value }">
                  <span class="select-option">
                    <el-icon size="1rem"><component :is="shellOptionIcon(value || form.shellPath)" /></el-icon>
                    {{ label }}
                  </span>
                </template>
                <el-option
                  v-for="sh in shellOptionsForType"
                  :key="sh.value"
                  :label="sh.label"
                  :value="sh.value"
                >
                  <span class="select-option">
                    <el-icon size="1rem"><component :is="shellOptionIcon(sh.value)" /></el-icon>
                    {{ sh.label }}
                  </span>
                </el-option>
              </el-select>
            </el-form-item>
            <template v-if="form.type === 'serial'">
              <el-form-item :label="t('serial.portLabel')" required>
                <div style="display:flex;gap:0.5rem;width:100%">
                  <el-select v-model="form.serialPort" :placeholder="portPlaceholder" :disabled="serialPorts.length === 0 || serialScanning" :loading="serialScanning" style="flex:1">
                    <el-option v-for="p in serialPorts" :key="p.name" :label="p.label" :value="p.name" />
                  </el-select>
                  <el-button :icon="RefreshCw" :loading="serialScanning" @click="scanSerialPorts()">
                    {{ t('serial.scan') }}
                  </el-button>
                </div>
              </el-form-item>
              <SerialFields :form="form" section="basic" />
            </template>
            <div v-if="form.type === 'smb'" class="field-row">
              <el-form-item :label="t('conn.smbDomain')" required>
                <el-input v-model="form.smbDomain" placeholder="e.g. WORKGROUP" />
              </el-form-item>
              <el-form-item :label="t('conn.smbShare')">
                <el-input v-model="form.smbShare" placeholder="Share name (leave empty to browse all)" />
              </el-form-item>
            </div>
            <template v-if="form.type === 's3'">
              <div class="field-row">
                <el-form-item :label="t('conn.s3Region')" required>
                  <el-input v-model="form.s3Region" :placeholder="t('conn.s3RegionPlaceholder')" />
                </el-form-item>
                <el-form-item :label="t('conn.s3Bucket')">
                  <el-input v-model="form.s3Bucket" placeholder="my-bucket (leave empty to list all buckets)" />
                </el-form-item>
              </div>
              <el-form-item :label="t('conn.s3UrlStyle')">
                <el-select v-model="form.s3UrlStyle">
                  <el-option label="Virtual-hosted (https://bucket.endpoint/key)" value="virtual" />
                  <el-option label="Path (https://endpoint/bucket/key)" value="path" />
                </el-select>
              </el-form-item>
            </template>
            <!-- ── K8s 字段 ── -->
            <template v-if="form.type === 'k8s'">
              <el-form-item :label="t('conn.k8sConfigSource')">
                <el-radio-group v-model="k8sSourceMode">
                  <el-radio-button value="inline">{{ t('conn.k8sConfigSourceInline') }}</el-radio-button>
                  <el-radio-button value="file">{{ t('conn.k8sConfigSourceFile') }}</el-radio-button>
                </el-radio-group>
              </el-form-item>

              <el-form-item v-if="k8sSourceMode === 'file'" :label="t('conn.k8sConfigPath')">
                <el-input v-model="form.k8sConfigPath" placeholder="~/.kube/config">
                  <template #append>
                    <el-button @click="pickKubeconfigFile">
                      <el-icon size="1rem"><FolderOpen /></el-icon>
                    </el-button>
                  </template>
                </el-input>
              </el-form-item>

              <el-form-item v-else :label="t('conn.k8sConfigInline')">
                <template v-if="!k8sConfigRevealed">
                  <el-button size="small" @click="k8sConfigRevealed = true">
                    <el-icon size="0.875rem"><Eye /></el-icon>
                    <span style="margin-left: 0.25rem">{{ t('conn.k8sConfigReveal') }}</span>
                  </el-button>
                </template>
                <template v-else>
                  <SyntaxEditor
                    :model-value="form.k8sConfigInline ?? ''"
                    lang="yaml"
                    class="kubeconfig-editor"
                    @update:model-value="form.k8sConfigInline = $event"
                  />
                  <div class="key-content-actions">
                    <el-button size="small" @click="k8sConfigRevealed = false">
                      <el-icon size="0.875rem"><EyeOff /></el-icon>
                      <span style="margin-left: 0.25rem">{{ t('conn.k8sConfigHide') }}</span>
                    </el-button>
                    <el-button size="small" @click="importKubeconfigText">
                      <el-icon size="0.875rem"><FolderOpen /></el-icon>
                      <span style="margin-left: 0.25rem">{{ t('conn.importFromFile') }}</span>
                    </el-button>
                  </div>
                </template>
              </el-form-item>

              <el-form-item :label="t('conn.k8sContext')">
                <div style="display: flex; align-items: center; gap: 0.5rem; width: 100%">
                  <el-select v-model="form.k8sContext" filterable :placeholder="k8sContextsError || ''" :loading="k8sContextsLoading" style="flex: 1">
                    <el-option v-for="c in k8sContexts" :key="c.name" :value="c.name" :label="c.current ? c.name + ' (current)' : c.name" />
                  </el-select>
                  <el-button @click="reloadK8sContexts" :loading="k8sContextsLoading" :title="t('conn.k8sReloadContexts')">
                    <el-icon size="1rem"><RefreshCw /></el-icon>
                  </el-button>
                </div>
              </el-form-item>

              <el-form-item :label="t('conn.k8sNamespace')">
                <el-select
                  v-model="form.k8sNamespace"
                  filterable
                  allow-create
                  default-first-option
                  clearable
                  placeholder="Namespace"
                  style="width: 100%"
                  @change="onK8sNamespaceInput"
                >
                  <el-option v-for="ns in k8sNamespaceOptions" :key="ns" :value="ns" :label="ns" />
                </el-select>
              </el-form-item>
            </template>
            <!-- ── Container 字段 ── -->
            <template v-if="form.type === 'container'">
              <el-form-item :label="t('conn.containerTransport')">
                <el-radio-group v-model="form.containerTransport">
                  <el-radio-button value="ssh">{{ t('conn.transportSSH') }}</el-radio-button>
                  <el-radio-button value="local">{{ t('conn.transportLocal') }}</el-radio-button>
                </el-radio-group>
              </el-form-item>
              <el-form-item v-if="form.containerTransport === 'ssh'" :label="t('conn.containerSSHRef')" required>
                <el-select
                  v-model="form.containerSSHConnId"
                  :placeholder="t('conn.containerSSHRefPlaceholder')"
                  filterable
                >
                  <el-option
                    v-for="c in sshConnections"
                    :key="c.id"
                    :label="`${c.name} (${c.user}@${c.host}:${c.port})`"
                    :value="c.id"
                  />
                </el-select>
                <div class="field-hint">
                  {{ sshConnections.length ? t('conn.containerSSHRefHint') : t('conn.containerNoSSH') }}
                </div>
              </el-form-item>
              <el-form-item v-if="form.containerTransport === 'local'">
                <div class="field-hint">{{ t('conn.containerLocalHint') }}</div>
              </el-form-item>
              <el-form-item
                v-if="form.containerTransport === 'ssh' || (form.containerTransport === 'local' && platform === 'linux')"
                :label="t('conn.containerRunMode')"
              >
                <el-select v-model="form.containerRunMode" style="width: 100%">
                  <el-option :label="t('conn.containerRunModeUser')" value="user" />
                  <el-option :label="t('conn.containerRunModeSudo')" value="sudo" />
                </el-select>
              </el-form-item>
            </template>
            <template v-if="form.type === 'web'">
              <el-form-item :label="t('conn.webInsecureTls')">
                <el-switch v-model="form.webInsecureTls" />
                <span class="field-hint hint-after-switch">{{ t('conn.webInsecureTlsHint') }}</span>
              </el-form-item>
            </template>
            <template v-if="form.type === 'x11-desktop'">
              <el-form-item :label="t('conn.x11DesktopDE')" required>
                <el-select v-model="form.x11DesktopDesktopType">
                  <el-option label="GNOME" value="gnome" />
                  <el-option label="KDE" value="kde" />
                  <el-option label="XFCE" value="xfce" />
                  <el-option label="MATE" value="mate" />
                  <el-option label="Cinnamon" value="cinnamon" />
                  <el-option label="Openbox" value="openbox" />
                  <el-option :label="t('conn.x11DesktopDECustom')" value="custom" />
                </el-select>
              </el-form-item>
              <el-form-item v-if="form.x11DesktopDesktopType === 'custom'"
                            :label="t('conn.x11DesktopCustomCmd')" required>
                <el-input v-model="form.x11DesktopCustomCmd"
                          :placeholder="t('conn.x11DesktopCustomCmdPlaceholder')" />
                <div class="field-hint">{{ t('conn.x11DesktopCustomCmdHint') }}</div>
              </el-form-item>
            </template>
            <!-- Scene preset sits in the basic section: it fills terminal and
                 protocol-related options that live across advanced groups. -->
            <el-form-item v-if="supportsTerminalScene" :label="t('conn.scenePreset')">
              <el-select v-model="scenePreset" class="scene-preset-select">
                <el-option :label="t('conn.scenePresetDefault')" value="default" />
                <el-option :label="t('conn.scenePresetBbs')" value="bbs" />
                <el-option :label="t('conn.scenePresetLegacy')" value="legacy-network" />
                <el-option :label="t('conn.scenePresetLegacyUnix')" value="legacy-unix" />
                <el-option :label="t('conn.scenePresetGbk')" value="gbk-console" />
                <el-option v-if="scenePreset === 'custom'" :label="t('conn.scenePresetCustom')" value="custom" disabled />
              </el-select>
              <div class="field-hint">{{ t('conn.scenePresetHint') }}</div>
            </el-form-item>
            <el-form-item :label="t('conn.remark')">
              <el-input v-model="form.remark" type="textarea" :rows="3" />
            </el-form-item>
            <div v-if="showAdvancedToggle" class="advanced-toggle" @click="showAdvanced = !showAdvanced">
              <el-icon size="0.875rem" class="advanced-arrow" :class="{ expanded: showAdvanced }"><ChevronRight /></el-icon>
              <span>{{ t('conn.advanced') }}</span>
            </div>
            <div v-if="showAdvanced" class="adv-tabs">
              <div class="adv-tab-bar" role="tablist">
                <button
                  v-for="tab in visibleAdvancedTabs"
                  :key="tab.key"
                  type="button"
                  role="tab"
                  class="adv-tab"
                  :class="{ active: advancedTab === tab.key }"
                  :aria-selected="advancedTab === tab.key"
                  @click="advancedTab = tab.key"
                >{{ t(tab.labelKey) }}</button>
              </div>
              <div v-if="advancedTab === 'aiPrompt' && advGroupAIPrompt" class="adv-tab-pane" role="tabpanel">
                <el-input v-model="form.aiPrompt" type="textarea" :rows="5"
                          :aria-label="t('conn.aiPrompt')" :placeholder="t('conn.aiPromptPlaceholder')" />
                <div class="field-hint">{{ t('conn.aiPromptHint') }}</div>
              </div>
              <div v-if="advancedTab === 'protocol' && advGroupProtocol" class="adv-tab-pane" role="tabpanel">
              <div class="adv-grid">
                <SerialFields v-if="form.type === 'serial'" :form="form" section="protocol" />
                <div v-if="form.type === 'local' || form.type === 'wsl'" class="field-row">
                  <el-form-item :label="t('conn.shellArgs')">
                    <el-input v-model="form.shellArgs" :placeholder="t('conn.shellArgsPlaceholder')" clearable />
                  </el-form-item>
                  <el-form-item :label="t('conn.workingDir')">
                    <el-input v-model="form.cwd" :placeholder="t('conn.workingDirPlaceholder')" clearable />
                  </el-form-item>
                </div>
                <!-- File-panel start paths: the local pane (left) and the remote
                     pane (right). Empty keeps the respective home default;
                     opening the panel from a terminal still lands at the shell's
                     cwd. -->
                <div v-if="hasFileStartPaths" class="field-row">
                  <!-- The local pane (and with it this start path) does not exist in web -->
                  <el-form-item v-if="!webServerMode" :label="t('conn.localStartPath')">
                    <el-input v-model="form.localDir" :placeholder="t('conn.localStartPathPlaceholder')" clearable />
                  </el-form-item>
                  <el-form-item :label="t('conn.remoteStartPath')">
                    <el-input v-model="form.cwd" :placeholder="t('conn.remoteStartPathPlaceholder')" clearable />
                  </el-form-item>
                </div>
                <el-form-item v-if="isSSHAlgoType" :label="t('conn.sshAlgoMode')">
                  <el-radio-group v-model="sshAlgoMode">
                    <el-radio-button value="compatible">{{ t('conn.sshAlgoModeCompatible') }}</el-radio-button>
                    <el-radio-button value="secure">{{ t('conn.sshAlgoModeSecure') }}</el-radio-button>
                    <el-radio-button value="custom">{{ t('conn.sshAlgoModeCustom') }}</el-radio-button>
                  </el-radio-group>
                  <el-button v-if="sshAlgoMode === 'custom'" size="small" style="margin-left: 0.75rem;" @click="sshAlgoDialogVisible = true">
                    {{ t('conn.sshAlgoConfigure') }}
                  </el-button>
                </el-form-item>
                <el-form-item v-if="form.type === 'ssh'" :label="t('conn.agentForwarding')">
                  <el-switch v-model="form.agentForwarding" />
                  <span class="field-hint hint-after-switch">{{ t('conn.agentForwardingDesc') }}</span>
                </el-form-item>
                <el-form-item v-if="form.type === 'ssh'" :label="t('conn.sshDiscovery')">
                  <el-switch v-model="form.sshDiscoveryEnabled" />
                  <span class="field-hint hint-after-switch">{{ t('conn.sshDiscoveryDesc') }}</span>
                </el-form-item>
                <div v-if="form.type === 'ssh'" class="field-row">
                  <el-form-item :label="t('conn.sshKeepAlive')">
                    <el-switch v-model="sshKeepAliveOn" />
                  </el-form-item>
                  <el-form-item v-if="sshKeepAliveOn" :label="`${t('conn.sshKeepAliveInterval')} (s)`">
                    <el-input-number v-model="sshKeepAliveIntervalSec" :min="10" :max="3600" :step="10" controls-position="right" style="width: 8rem" />
                  </el-form-item>
                </div>
                <el-form-item v-if="form.type === 'ssh' && !isMobilePlatform() && !webServerMode" :label="t('conn.x11Forwarding')">
                  <el-switch v-model="form.x11Forwarding" />
                  <span v-if="x11HintKey" class="field-hint hint-after-switch">{{ t(x11HintKey) }}</span>
                </el-form-item>
                <template v-if="form.type === 'rdp'">
                  <!-- rdpDomain stays connection-local even under identity auth:
                       the keystore identity carries no domain. -->
                  <div class="field-row">
                    <el-form-item :label="t('conn.rdpDomain')">
                      <el-input v-model="form.rdpDomain" placeholder="e.g. WORKGROUP or WIN-ABC123" />
                    </el-form-item>
                    <el-form-item :label="t('conn.rdpAdminSession')">
                      <el-select v-model="form.rdpAdminSession" style="width: 100%">
                        <el-option :value="false" :label="t('conn.rdpAdminSessionOff')" />
                        <el-option :value="true" :label="t('conn.rdpAdminSessionOn')" />
                      </el-select>
                    </el-form-item>
                  </div>
                  <div class="field-row">
                    <el-form-item :label="t('remoteDesktop.resolution')">
                      <el-select v-model="rdpResolution" placeholder="1280×720">
                        <el-option
                          v-for="r in rdpResolutionOptions"
                          :key="r.value"
                          :label="r.label"
                          :value="r.value"
                        />
                      </el-select>
                    </el-form-item>
                    <el-form-item :label="t('conn.rdpQuality')">
                      <el-select v-model="form.rdpQuality" style="width: 100%">
                        <el-option value="high" :label="t('conn.rdpQualityHigh')" />
                        <el-option value="balanced" :label="t('conn.rdpQualityBalanced')" />
                        <el-option value="low" :label="t('conn.rdpQualityLow')" />
                      </el-select>
                    </el-form-item>
                  </div>
                  <el-form-item v-if="rdpResolution === RDP_CUSTOM_RESOLUTION" :label="t('rdp.customResolution')">
                    <div class="rdp-custom-resolution">
                      <el-input-number v-model="rdpCustomWidth" :min="320" :max="7680" :step="8" controls-position="right" />
                      <span class="rdp-custom-resolution-x">×</span>
                      <el-input-number v-model="rdpCustomHeight" :min="240" :max="4320" :step="8" controls-position="right" />
                    </div>
                  </el-form-item>
                  <div class="field-row">
                    <el-form-item :label="t('conn.rdpSecurityMode')">
                      <el-select v-model="form.rdpSecurityMode" style="width: 100%">
                        <el-option value="nla-prefer" :label="t('conn.rdpSecurityNlaPrefer')" />
                        <el-option value="nla" :label="t('conn.rdpSecurityNla')" />
                        <el-option value="tls" :label="t('conn.rdpSecurityTls')" />
                        <el-option value="unencrypted" :label="t('conn.rdpSecurityUnencrypted')" />
                      </el-select>
                    </el-form-item>
                    <el-form-item :label="t('conn.rdpKeyboardCapture')">
                      <el-switch v-model="form.rdpKeyboardCapture" />
                      <span class="field-hint hint-after-switch">{{ t('conn.rdpKeyboardCaptureDesc') }}</span>
                    </el-form-item>
                  </div>
                </template>
                <div class="field-row">
                  <el-form-item v-if="form.type === 'ssh'" :label="t('conn.fileTransferProto')">
                    <el-radio-group v-model="form.fileTransferProto">
                      <el-radio-button value="sftp">SFTP</el-radio-button>
                      <el-radio-button value="scp">SCP</el-radio-button>
                      <el-radio-button value="none">{{ t('conn.fileTransferProtoNone') }}</el-radio-button>
                    </el-radio-group>
                  </el-form-item>
                  <el-form-item v-if="(form.type === 'ssh' && form.fileTransferProto !== 'none') || form.type === 'sftp' || form.type === 'scp'" :label="t('conn.sftpMaxConcurrency')">
                    <el-input-number v-model="form.sftpMaxConcurrency" :min="0" :max="20" controls-position="right" style="width: 8rem" />
                  </el-form-item>
                </div>
                <el-form-item v-if="form.type === 'database' || form.type === 'mongodb'" :label="t('db.params')">
                  <el-input v-model="form.dbParams" :placeholder="defaultParamsHint" style="width:100%" />
                </el-form-item>
                <el-form-item v-if="form.type === 'redis' || form.type === 'valkey'" :label="t('conn.redisKeySeparator')">
                  <el-input v-model="form.redisKeySeparator" style="width: 100%" />
                </el-form-item>
                <el-form-item v-if="isElasticsearch" :label="t('conn.esPathPrefix')">
                  <el-input v-model="form.esPathPrefix" placeholder="/es" />
                </el-form-item>
                <template v-if="form.type === 'ftp'">
                  <el-form-item :label="t('conn.ftpEncryption')">
                    <el-select v-model="form.ftpEncryption">
                      <el-option :label="t('conn.ftpEncryptionNone')" value="none" />
                      <el-option :label="t('conn.ftpEncryptionAuto')" value="auto" />
                      <el-option :label="t('conn.ftpEncryptionRequired')" value="required" />
                    </el-select>
                  </el-form-item>
                  <el-form-item v-if="form.ftpEncryption !== 'none'" :label="t('conn.ftpSkipVerify')">
                    <el-switch v-model="form.ftpSkipVerify" />
                    <span class="field-hint hint-after-switch">{{ t('conn.ftpSkipVerifyDesc') }}</span>
                  </el-form-item>
                  <el-form-item
                    v-if="form.type === 'ftp'"
                    :label="t('conn.encoding')"
                  >
                    <el-select v-model="form.encoding" placeholder="Unicode (UTF-8)">
                      <el-option label="Unicode (UTF-8)" value="utf-8" />
                      <el-option label="Simplified Chinese (GBK)" value="gbk" />
                      <el-option label="Simplified Chinese (GB2312)" value="gb2312" />
                      <el-option label="Simplified Chinese (GB18030)" value="gb18030" />
                      <el-option label="Traditional Chinese (Big5)" value="big5" />
                      <el-option label="Japanese (Shift-JIS)" value="shift-jis" />
                      <el-option label="Japanese (EUC-JP)" value="euc-jp" />
                      <el-option label="Korean (EUC-KR)" value="euc-kr" />
                      <el-option label="Latin-1" value="latin-1" />
                    </el-select>
                  </el-form-item>

                </template>
                <template v-if="form.type === 'vnc'">
                  <div class="field-row">
                    <el-form-item :label="t('conn.vncSecurity')">
                      <el-select v-model="form.vncSecurity">
                        <el-option :label="t('conn.vncSecurityAuto')" value="auto" />
                        <el-option :label="t('conn.vncSecurityTls')" value="tls" />
                        <el-option :label="t('conn.vncSecurityNone')" value="none" />
                      </el-select>
                    </el-form-item>
                    <el-form-item :label="t('conn.vncAuthType')">
                      <el-select v-model="form.vncAuthType">
                        <el-option :label="t('conn.vncAuthAuto')" value="auto" />
                        <el-option :label="t('conn.vncAuthNone')" value="none" />
                        <el-option :label="t('conn.vncAuthVnc')" value="vnc" />
                        <el-option :label="t('conn.vncAuthPlain')" value="plain" />
                      </el-select>
                    </el-form-item>
                  </div>
                  <el-form-item v-if="form.vncSecurity !== 'none'" :label="t('conn.vncSkipVerify')">
                    <el-switch v-model="form.vncSkipVerify" />
                    <span class="field-hint hint-after-switch">{{ t('conn.vncSkipVerifyDesc') }}</span>
                  </el-form-item>
                  <div class="field-row">
                    <el-form-item :label="t('conn.vncEncoding')">
                      <el-select v-model="form.vncEncoding">
                        <el-option :label="t('conn.vncEncodingAuto')" value="auto" />
                        <el-option label="Tight" value="tight" />
                        <el-option label="ZRLE" value="zrle" />
                        <el-option label="Hextile" value="hextile" />
                        <el-option label="Raw" value="raw" />
                      </el-select>
                    </el-form-item>
                    <el-form-item :label="t('conn.vncClipboardEncoding')">
                      <el-select v-model="form.vncClipboardEncoding">
                        <el-option :label="t('conn.vncClipboardEncodingDefault')" value="auto" />
                        <el-option label="Unicode (UTF-8)" value="utf-8" />
                        <el-option label="Simplified Chinese (GBK)" value="gbk" />
                        <el-option label="Simplified Chinese (GB2312)" value="gb2312" />
                        <el-option label="Simplified Chinese (GB18030)" value="gb18030" />
                        <el-option label="Traditional Chinese (Big5)" value="big5" />
                        <el-option label="Japanese (Shift-JIS)" value="shift-jis" />
                        <el-option label="Japanese (EUC-JP)" value="euc-jp" />
                        <el-option label="Korean (EUC-KR)" value="euc-kr" />
                        <el-option label="Latin-1" value="latin1" />
                      </el-select>
                    </el-form-item>
                  </div>
                  <div class="field-row">
                    <el-form-item :label="t('conn.vncQuality')">
                      <el-input-number v-model="form.vncQuality" :min="0" :max="9" :step="1" controls-position="right" style="width: 100%" />
                    </el-form-item>
                    <el-form-item :label="t('conn.vncCompression')">
                      <el-input-number v-model="form.vncCompression" :min="0" :max="9" :step="1" controls-position="right" style="width: 100%" />
                    </el-form-item>
                  </div>
                  <div class="field-row">
                    <el-form-item :label="t('conn.vncShared')">
                      <el-switch v-model="form.vncShared" />
                    </el-form-item>
                    <el-form-item :label="t('conn.vncResizeSession')">
                      <el-switch v-model="form.vncResizeSession" />
                    </el-form-item>
                    <el-form-item :label="t('conn.vncViewOnly')">
                      <el-switch v-model="vncDefaultViewOnly" />
                    </el-form-item>
                  </div>
                  <el-form-item :label="t('conn.vncRepeaterID')">
                    <el-input v-model="form.vncRepeaterID" :placeholder="t('conn.vncRepeaterIDPlaceholder')" />
                  </el-form-item>
                </template>
                <template v-if="form.type === 'winrm'">
                  <div v-if="form.authType !== 'kerberos'" class="field-row">
                    <el-form-item :label="t('conn.winrmAuthType')">
                      <el-radio-group v-model="form.winrmAuthType">
                        <el-radio-button value="ntlm">NTLM</el-radio-button>
                        <el-radio-button value="basic">Basic</el-radio-button>
                      </el-radio-group>
                    </el-form-item>
                    <el-form-item :label="t('conn.rdpDomain')">
                      <el-input v-model="form.rdpDomain" placeholder="e.g. CORP" clearable />
                    </el-form-item>
                  </div>
                  <div class="field-row">
                    <el-form-item :label="t('conn.winrmUseHttps')">
                      <div class="nla-row">
                        <el-switch v-model="form.winrmUseHttps" />
                        <span class="field-hint hint-after-switch">{{ t('conn.winrmUseHttpsHint') }}</span>
                      </div>
                    </el-form-item>
                    <el-form-item v-if="form.winrmUseHttps" :label="t('conn.winrmSkipVerify')">
                      <el-switch v-model="form.winrmSkipVerify" />
                    </el-form-item>
                  </div>
                </template>
                <div v-if="form.type === 'telnet'" class="field-row">
                  <el-form-item :label="t('conn.telnetNegotiationMode')">
                    <el-select v-model="form.telnetNegotiationMode">
                      <el-option :label="t('conn.telnetNegotiationActive')" value="active" />
                      <el-option :label="t('conn.telnetNegotiationPassive')" value="passive" />
                    </el-select>
                  </el-form-item>
                  <el-form-item :label="t('conn.telnetSendMode')">
                    <el-select v-model="form.telnetSendMode">
                      <el-option :label="t('conn.telnetSendModeChar')" value="character" />
                      <el-option :label="t('conn.telnetSendModeLine')" value="line" />
                    </el-select>
                  </el-form-item>
                </div>
                <div v-if="form.type === 'mosh'" class="field-row">
                  <el-form-item :label="t('conn.moshPort')">
                    <el-input v-model="form.moshPort" :placeholder="t('conn.moshPortPlaceholder')" clearable />
                  </el-form-item>
                  <el-form-item :label="t('conn.moshLang')">
                    <el-input v-model="form.moshLang" :placeholder="t('conn.moshLangPlaceholder')" clearable />
                  </el-form-item>
                </div>
              </div>
              </div>
              <div v-if="advancedTab === 'postLogin' && advGroupPostLogin" class="adv-tab-pane" role="tabpanel">
              <div class="adv-grid">
              <el-form-item :label="t('conn.postLoginScript')">
                <div class="post-login-config">
                  <el-radio-group v-if="form.type === 'ssh'" v-model="postLoginMode" size="small">
                    <el-radio-button value="script">{{ t('conn.postLoginModeScript') }}</el-radio-button>
                    <el-radio-button value="expect">{{ t('conn.postLoginModeExpect') }}</el-radio-button>
                  </el-radio-group>
                  <el-input
                    v-if="form.type !== 'ssh' || postLoginMode === 'script'"
                    v-model="form.postLoginScript"
                    type="textarea"
                    :rows="3"
                    :placeholder="t('conn.postLoginScriptPlaceholder')"
                  />
                  <div v-else class="expect-steps">
                    <div class="expect-table">
                      <div class="expect-row expect-head">
                        <span></span>
                        <span>{{ t('conn.expectColExpect') }}</span>
                        <span>{{ t('conn.expectColSend') }}</span>
                        <span>{{ t('conn.expectColTimeout') }}</span>
                        <span>{{ t('conn.expectEnter') }}</span>
                        <span></span>
                      </div>
                      <div
                        v-for="(step, idx) in form.postLoginExpectSteps"
                        :key="idx"
                        class="expect-row"
                      >
                        <span class="step-index">{{ idx + 1 }}</span>
                        <el-input
                          v-model="step.expect"
                          :placeholder="t('conn.expectPlaceholder')"
                          class="expect-input"
                        />
                        <el-input
                          v-model="step.send"
                          :placeholder="t('conn.sendPlaceholder')"
                          class="send-input"
                        />
                        <el-input-number
                          v-model="step.timeoutSecond"
                          :min="1"
                          :max="120"
                          :controls="false"
                          class="timeout-input"
                        />
                        <el-checkbox v-model="step.enter" class="enter-check" />
                        <el-button
                          link
                          type="danger"
                          class="remove-step-btn"
                          :title="t('conn.expectRemoveStep')"
                          @click="removeExpectStep(idx)"
                        >
                          <Trash2 :size="'0.875rem'" />
                        </el-button>
                      </div>
                    </div>
                    <el-button class="add-step-btn" @click="addExpectStep">
                      <Plus :size="'0.875rem'" />
                      {{ t('conn.expectAddStep') }}
                    </el-button>
                    <div class="expect-help">{{ t('conn.expectVariableHint') }}</div>
                  </div>
                </div>
              </el-form-item>
              <el-form-item
                v-if="!webServerMode && ['ssh','telnet','serial','mosh','local','wsl','tcp'].includes(form.type)"
                :label="t('conn.logOnConnect')"
              >
                <el-switch v-model="form.logOnConnect" />
                <span class="field-hint hint-after-switch">{{ t('conn.logOnConnectDesc') }}</span>
              </el-form-item>
              </div>
              </div>
              <div v-if="advancedTab === 'terminal' && advGroupTerminal" class="adv-tab-pane" role="tabpanel">
              <div class="adv-grid">
                <div class="field-row">
                  <el-form-item
                    v-if="form.type === 'ssh' || form.type === 'telnet' || form.type === 'serial' || form.type === 'mosh' || form.type === 'local' || form.type === 'wsl' || form.type === 'tcp'"
                    :label="canSetSendEncoding ? t('conn.receiveEncoding') : t('conn.encoding')"
                  >
                    <el-select v-model="form.encoding" placeholder="Unicode (UTF-8)">
                      <el-option v-for="c in terminalCodecs" :key="c.value" :label="c.label" :value="c.value" />
                    </el-select>
                  </el-form-item>
                  <el-form-item v-if="canSetSendEncoding" :label="t('conn.sendEncoding')">
                    <el-select v-model="form.sendEncoding" :placeholder="t('conn.sameEncoding')">
                      <el-option :label="t('conn.sameEncoding')" value="" />
                      <el-option v-for="c in terminalCodecs" :key="c.value" :label="c.label" :value="c.value" />
                    </el-select>
                  </el-form-item>

                  <el-form-item
                    v-if="form.type === 'ssh' || form.type === 'telnet' || form.type === 'local'"
                    :label="t('conn.termType')"
                  >
                    <el-select v-model="form.termType">
                      <el-option label="xterm-256color" value="xterm-256color" />
                      <el-option label="xterm" value="xterm" />
                      <el-option label="vt100" value="vt100" />
                      <el-option label="vt220" value="vt220" />
                      <el-option label="vt320" value="vt320" />
                      <el-option label="ansi" value="ansi" />
                      <el-option label="linux" value="linux" />
                    </el-select>
                  </el-form-item>
                  <el-form-item
                    v-if="form.type === 'ssh' || form.type === 'telnet' || form.type === 'serial' || form.type === 'mosh' || form.type === 'tcp'"
                    :label="t('conn.backspaceKey')"
                  >
                    <el-select v-model="form.backspaceKey">
                      <el-option label="Backspace (Ctrl+H)" value="bs" />
                      <el-option label="ASCII 127 (Ctrl+?)" value="del" />
                      <el-option label="VT220 Del (Esc[3~)" value="vt220" />
                    </el-select>
                  </el-form-item>
                </div>
                <template v-if="form.type === 'telnet' || form.type === 'serial' || form.type === 'tcp'">
                  <div class="field-row">
                    <el-form-item :label="t('conn.localEcho')">
                      <el-switch v-model="form.localEcho" />
                    </el-form-item>
                    <el-form-item :label="t(form.type === 'serial' ? 'serial.tx' : 'conn.newlineMode')">
                      <el-select v-model="form.newlineMode">
                        <el-option label="CR" value="cr" />
                        <el-option label="CR+LF" value="crlf" />
                        <el-option label="LF" value="lf" />
                      </el-select>
                    </el-form-item>
                  </div>
                  <template v-if="form.type === 'serial'">
                    <div class="field-row">
                      <el-form-item :label="t('serial.rx')">
                        <el-select v-model="form.serialReceiveMode" :placeholder="t('serial.auto')">
                          <el-option :label="t('serial.auto')" value="auto" />
                          <el-option :label="t('serial.raw')" value="raw" />
                          <el-option label="CR" value="cr" />
                          <el-option label="LF" value="lf" />
                          <el-option label="CR+LF" value="crlf" />
                        </el-select>
                      </el-form-item>
                      <el-form-item :label="t('conn.telnetSendMode')">
                        <el-select v-model="form.serialSendMode" :placeholder="t('conn.telnetSendModeChar')">
                          <el-option :label="t('conn.telnetSendModeChar')" value="character" />
                          <el-option :label="t('conn.telnetSendModeLine')" value="line" />
                        </el-select>
                      </el-form-item>
                    </div>
                    <div class="field-row">
                      <el-form-item :label="t('serial.charDelay')">
                        <el-input-number v-model="form.serialCharDelay" :min="0" :max="60000" :precision="0" placeholder="0" />
                      </el-form-item>
                      <el-form-item :label="t('serial.lineDelay')">
                        <el-input-number v-model="form.serialLineDelay" :min="0" :max="60000" :precision="0" placeholder="0" />
                      </el-form-item>
                    </div>
                  </template>
                </template>
                <template v-if="supportsTerminalScene">
                  <div class="field-row">
                    <el-form-item :label="t('conn.fixedGrid')">
                      <el-select v-model="gridSizeModel">
                        <el-option
                          v-for="p in GRID_PRESETS"
                          :key="p.value"
                          :label="p.value ? `${p.cols} × ${p.rows} · ${t(p.labelKey)}` : t('conn.gridAuto')"
                          :value="p.value"
                        />
                        <el-option
                          v-if="customGridSize"
                          :label="`${form.gridCols} × ${form.gridRows}`"
                          :value="customGridSize"
                        />
                      </el-select>
                    </el-form-item>
                    <el-form-item :label="t('conn.symbolWidth')">
                      <el-select v-model="form.symbolWidth">
                        <el-option :label="t('conn.symbolWidthUnicode')" value="" />
                        <el-option :label="t('conn.symbolWidthLegacy')" value="legacy-double" />
                      </el-select>
                    </el-form-item>
                  </div>
                  <div class="field-row">
                    <el-form-item :label="t('conn.inputAssist')">
                      <el-select v-model="form.inputAssist">
                        <el-option :label="t('conn.inputAssistDefault')" value="" />
                        <el-option :label="t('conn.inputAssistRaw')" value="raw" />
                      </el-select>
                    </el-form-item>
                    <el-form-item :label="t('settings.clearToScrollback')">
                      <el-select v-model="clearToScrollbackModel">
                        <el-option :label="t('conn.followGlobal')" value="" />
                        <el-option :label="t('conn.optionOn')" value="true" />
                        <el-option :label="t('conn.optionOff')" value="false" />
                      </el-select>
                    </el-form-item>
                  </div>
                  <div class="field-row scene-option-wide">
                    <el-form-item :label="t('conn.shortcutMode')">
                      <el-select v-model="form.shortcutMode">
                        <el-option :label="t('conn.shortcutModeDefault')" value="" />
                        <el-option :label="t('conn.shortcutModeTerminalOnly')" value="terminal-only" />
                      </el-select>
                      <div class="field-hint">{{ t('conn.shortcutModeHint') }}</div>
                    </el-form-item>
                  </div>
                  <div v-if="form.type === 'ssh' || form.type === 'telnet'" class="field-row scene-option-wide">
                    <el-form-item label="BBS">
                      <el-checkbox v-model="bbsEnabled">{{ t('conn.bbsControls') }}</el-checkbox>
                      <el-checkbox v-if="bbsEnabled" v-model="form.bbsKeepAlive">{{ t('conn.bbsKeepAlive') }}</el-checkbox>
                    </el-form-item>
                  </div>
                </template>
                <el-form-item v-if="supportsTerminalScene" :label="t('conn.terminalFont')">
                  <el-select v-model="form.fontFamily" filterable allow-create default-first-option clearable :placeholder="t('conn.followGlobal')">
                    <el-option :label="t('conn.followGlobal')" value="" />
                    <el-option v-for="name in terminalFontOptions" :key="name" :label="name" :value="name" />
                  </el-select>
                </el-form-item>
              </div>
              </div>
              <div v-if="advancedTab === 'network' && advGroupNetwork" class="adv-tab-pane" role="tabpanel">
              <div class="adv-grid">
                <div class="field-row">
                  <el-form-item v-if="showTunnel" :label="t('conn.tunnel')">
                    <el-select
                      v-model="form.tunnelSSHConnId"
                      :placeholder="t('conn.tunnelPlaceholder')"
                      clearable
                      filterable
                      style="width: 100%"
                    >
                      <el-option
                        v-for="c in sshConnections"
                        :key="c.id"
                        :label="`${c.name} (${c.user}@${c.host}:${c.port})`"
                        :value="c.id"
                      />
                    </el-select>
                    <div class="field-hint">{{ t('conn.tunnelChainHint') }}</div>
                  </el-form-item>
                </div>
                <div class="field-row">
                  <el-form-item v-if="showProxy" :label="t('conn.proxy')">
                    <el-select v-model="form.proxyId" :placeholder="t('conn.proxyPlaceholder')" clearable filterable style="width: 100%" @change="onProxySelect">
                      <el-option :label="`+ ${t('conn.newProxy')}`" value="__new__" />
                      <el-option :label="t('conn.proxySystemOption')" value="system" />
                      <el-option
                        v-for="p in proxyStore.proxies"
                        :key="p.id"
                        :label="proxyOptionLabel(p)"
                        :value="p.id"
                        :disabled="p.enabled === false"
                      />
                    </el-select>
                  </el-form-item>
                </div>
              </div>
              </div>
            </div>
          </el-form>
        </div>
      </div>
    </div>
    <template #footer>
      <el-button @click="visible = false">{{ t('common.cancel') }}</el-button>
      <el-button
        v-if="canTest"
        :loading="testStatus === 'checking'"
        :icon="testStatus === 'success' ? CircleCheck : testStatus === 'error' ? CircleX : undefined"
        :class="{ 'test-success': testStatus === 'success', 'test-error': testStatus === 'error' }"
        class="test-status-btn"
        @click="onTest"
      >
        {{ t('conn.test') }}
      </el-button>
      <el-button v-if="!isEdit && form.type !== 'container'" @click="onConnectOnly">{{ t('conn.connect') }}</el-button>
      <el-button @click="onSave">{{ t('common.save') }}</el-button>
      <el-button type="primary" @click="onConnect">{{ t('conn.saveConnect') }}</el-button>
    </template>
  </el-dialog>

  <!-- New group dialog -->
  <GroupDialog v-model:visible="showNewGroupDialog" @saved="onGroupSaved" />

  <!-- New identity / keychain dialog (reuses the settings one) -->
  <IdentityEditDialog v-model:visible="identityDialogVisible" :identity="null" @saved="onIdentitySaved" />
  <!-- New proxy dialog (reuses the settings one) -->
  <ProxyEditDialog v-model:visible="proxyDialogVisible" :proxy="null" @saved="onProxySaved" />
  <!-- SSH algorithm editor for custom mode -->
  <SSHAlgorithmsDialog v-model:visible="sshAlgoDialogVisible" :config="form.sshAlgorithms" @save="onSSHAlgoSaved" />
  <IconPickerDialog v-model="iconPickerVisible" v-model:color="form.customIconColor" :selected="form.customIcon || undefined" :default-icon="iconDefault" @pick="form.customIcon = $event || ''" />
</template>

<script setup lang="ts">
import { reactive, computed, watch, ref, nextTick, onMounted } from 'vue'
import { useConnectionStore } from '../stores/connectionStore'
import { useTabStore } from '../stores/tabStore'
import { usePanelStore } from '../stores/panelStore'
import { useSettingsStore } from '../stores/settingsStore'
import { useIdentityStore } from '../stores/identityStore'
import { useProxyStore } from '../stores/proxyStore'
import { isBbs } from '../services/bbs'
import { useI18n } from '../i18n'
import type { ConnectionConfig, ConnectionGroup, PostLoginExpectStep, SSHAlgoConfig } from '../types/session'
import { OpenFileDialog, OpenFileDialogFiltered, OpenPrivateKeyFile, OpenKubeconfigFile, GetPlatform, GetAllFonts, SerialPortDetails, TestConnection, GetDefaultSSHKeyPaths } from '../../bindings/github.com/ys-ll/uniterm/app'
import { ElInput } from 'element-plus'
import { msg } from '../services/message'
import { Plus, Trash2, ChevronDown, ChevronRight, ChevronUp, FolderOpen, Eye, EyeOff, RefreshCw, CircleCheck, CircleX, KeyRound, Check, Database, SquareTerminal } from '@lucide/vue'
import { listContexts } from '../services/k8sClient'
import SerialFields from './SerialFields.vue'
import SyntaxEditor from './SyntaxEditor.vue'
import type { K8sContextInfo } from '../types/k8s'
import IdentityEditDialog from './IdentityEditDialog.vue'
import GroupDialog from './GroupDialog.vue'
import ProxyEditDialog from './ProxyEditDialog.vue'
import SSHAlgorithmsDialog from './SSHAlgorithmsDialog.vue'
import TotpCodePanel from './TotpCodePanel.vue'
import IconPickerDialog from './IconPickerDialog.vue'
import { setOtpEnabled, setOtpType, normalizeTotpSecret, otpEnabledOf, otpTypeOf, type OtpType } from '../utils/otpSettings'
import { isSqlDbType } from '../utils/quickConnect'
import {
  isWebServerMode,
  pickBrowserFiles,
  pickAndStageLocalFileInBrowser,
  readBrowserFileAsText,
} from '../services/webSftpBridge'
import { RDP_RESOLUTION_PRESETS } from '../utils/rdpResolutions'
import { isIconColorKey } from '../utils/iconPalette'
import { TAB_COLOR_OPTIONS, tabColorRgb } from '../utils/tabColors'
import { brandIcon, CATEGORY_META, CATEGORY_ORDER, CONNECTION_TYPES, connectionDisplayColor, connectionDisplayIcon, connectionTypeFormLabel, connectionTypeIcon, connectionTypeInfo, defaultPortFor, localShellMarkId, OS_BRAND_ICONS, setJDBCPluginLabels, SHELL_BRAND_ICONS } from '../utils/connectionTypes'
import { JdbcGetPlugins } from '../../bindings/github.com/ys-ll/uniterm/app'
import { getShellLabel as getShellLabelBase } from '../utils/shellLabel'
import { backendErrorText } from '../utils/backendError'
import { isMobilePlatform, supportsLocalTerminal } from '../utils/platform'
import type { Identity } from '../types/identity'
import type { Proxy } from '../types/proxy'

const { t } = useI18n()
const connectionStore = useConnectionStore()
const settingsStore = useSettingsStore()
const tabStore = useTabStore()
const panelStore = usePanelStore()
const identityStore = useIdentityStore()
const proxyStore = useProxyStore()

// Gates the keyText paste area: the private key stays hidden behind a single
// "show" button until the user reveals it. Declared early (top of setup) so
// resetForm — fired by an immediate watch during setup — can read it without
// hitting the temporal dead zone (a late declaration there caused a ReferenceError
// that blanked the whole form in dev).
const keyContentRevealed = ref(false)
// Gates the inline kubeconfig paste area, mirroring keyContentRevealed: hidden
// behind a single "show" button so a stored kubeconfig isn't dumped on screen
// the moment the form opens.
const k8sConfigRevealed = ref(false)

onMounted(() => {
  identityStore.load()
  proxyStore.load()
  void loadTerminalFonts()
})

// ── Platform detection (before allSubTypes so it's available in computed closures) ──
const isWindows = ref(/windows/i.test(navigator.userAgent) || /win32/i.test(navigator.platform))
const isMac = ref(/mac/i.test(navigator.platform))
const platform = ref<string>('')
// Private-key files live on the user's machine; a browser deployment has no
// usable key path — hide the key-file auth option (key-text paste still works).
const webServerMode = ref(false)
isWebServerMode().then((v) => { webServerMode.value = v })
GetPlatform().then(p => {
  platform.value = p
  isWindows.value = p === 'windows'
  isMac.value = p === 'darwin'
})

// ── Categories & sub-types ──
interface SubTypeInfo {
  type: string
  dbType?: string
  containerRuntime?: string
  label: string
  icon: any
  pinned?: boolean
}

// Category sidebar and subtype cards derive from the connectionTypes registry.
const categories = computed(() => CATEGORY_ORDER.map(key => ({
  key,
  label: t(CATEGORY_META[key].labelKey),
  icon: CATEGORY_META[key].icon,
})))

// Configured JDBC plugins register database types at runtime (dbType
// "jdbc_<id>"); the form appends them to the SQL "more" grid.
const jdbcPlugins = ref<{ dbType: string; name: string; icon?: string; defaultPort?: number }[]>([])
// In server mode the form hides plugin management surfaces (jars are
// provisioned on the host by the operator); pre-configured plugin types above
// stay selectable. `webServerMode` is declared near the top of setup.

// JDBC plugins are re-fetched every time this dialog opens: the
// form component stays mounted for the app lifetime, so an onMounted-only
// fetch would never see plugins configured after launch.
async function reloadJdbcPlugins() {
  try {
    type JdbcPluginInfo = { dbType: string; name: string; icon?: string; defaultPort?: number }
    const plugins = ((await JdbcGetPlugins()) || []) as JdbcPluginInfo[]
    jdbcPlugins.value = plugins
    setJDBCPluginLabels(plugins)
  } catch (e) {
    // Web/server deployments or older backends without the binding: skip.
    console.error('load jdbc plugins:', e)
  }
}

onMounted(reloadJdbcPlugins)

const allSubTypes = computed((): Record<string, SubTypeInfo[]> => {
  const groups: Record<string, SubTypeInfo[]> = {}
  for (const cat of CATEGORY_ORDER) groups[cat] = []
  for (const info of CONNECTION_TYPES) {
    if (info.formHidden) continue
    if (info.windowsOnly && !isWindows.value) continue
    if (info.type === 'local' && !supportsLocalTerminal()) continue
    // Serial hardware and a local X server remain desktop-only; in a browser
    // deployment they would touch the worker's hardware/display instead.
    if ((isMobilePlatform() || webServerMode.value) && (info.type === 'serial' || info.type === 'x11-desktop')) continue
    // Embedded browser tabs need the app's own loopback proxy, which does not
    // exist in a browser deployment (the backend runs on the server host).
    if (webServerMode.value && info.type === 'web') continue
    groups[info.category].push({
      type: info.type,
      dbType: info.dbType,
      containerRuntime: info.containerRuntime,
      label: connectionTypeFormLabel(info, t),
      icon: info.icon,
      pinned: !!info.formPinned,
    })
  }
  // Configured JDBC plugins appear as extra SQL subtypes (Database icon, SQL
  // category) once configured in settings. Mobile skips them entirely: the
  // JVM bridge child process never runs there, so plugin connections could
  // never be opened.
  if (!isMobilePlatform()) {
    for (const pl of jdbcPlugins.value) {
      groups.sql.push({
        type: 'database',
        dbType: pl.dbType,
        label: pl.name,
        icon: brandIcon(pl.icon) ?? Database,
        pinned: false,
      })
    }
  }
  return groups
})

const currentSubTypes = computed(() => allSubTypes.value[category.value] || allSubTypes.value.terminal)

// PostgreSQL-family dbTypes bind a connection to a single database, so the
// database field is required just like plain PostgreSQL.
const pgFamilyDbTypes = ['postgres', 'kingbase', 'opengauss']
function requiresDbName(dbType?: string): boolean {
  return !!dbType && pgFamilyDbTypes.includes(dbType)
}

// ── SQL category's collapsed pinned row ──
// Collapsed shows only the pinned SQL types; the toggle at the row's end
// expands the full grid. The last pinned slot (ClickHouse) is a mirror:
// every time the row collapses it takes on the selected non-pinned SQL
// type, so the current selection always stays visible once the extra rows
// are hidden. The mirror keeps its captured type across expand/collapse
// cycles — it never reverts to the default (ClickHouse) on its own.
// Expanded state lives for the session only.
const sqlTypesExpanded = ref(false)

const sqlPinnedSubTypes = computed(() =>
  (allSubTypes.value.sql || []).filter(st => st.pinned)
)

// The pinned type whose slot doubles as the dynamic mirror.
const SQL_MIRROR_DEFAULT = 'clickhouse'

// null → the mirror slot shows its default (ClickHouse).
const sqlMirrorDbType = ref<string | null>(null)

// Capture the selected SQL type into the mirror slot: a non-pinned type
// takes the slot over; a pinned selection clears it back to its default (DM).
// Called when the pinned row collapses and when the dialog opens (edit load)
// — never a reactive watcher, since `form` is declared further down in setup
// and any watch getter would hit the temporal dead zone at registration.
function captureSqlMirror() {
  const selectedDbType = form.type === 'database' ? form.dbType : undefined
  if (selectedDbType && !sqlPinnedSubTypes.value.some(st => st.dbType === selectedDbType)) {
    sqlMirrorDbType.value = selectedDbType
  } else {
    sqlMirrorDbType.value = null
  }
}

function onToggleSqlExpanded() {
  if (sqlTypesExpanded.value) {
    sqlTypesExpanded.value = false
    sqlTypeFilter.value = ''
    captureSqlMirror()
  } else {
    sqlTypesExpanded.value = true
  }
}

const sqlPinnedRow = computed(() => {
  const row = sqlPinnedSubTypes.value.slice()
  const mirrorDbType = sqlMirrorDbType.value
  if (!mirrorDbType || row.some(st => st.dbType === mirrorDbType)) return row
  const mirrorIdx = row.findIndex(st => st.dbType === SQL_MIRROR_DEFAULT)
  const match = (allSubTypes.value.sql || []).find(st => st.dbType === mirrorDbType)
  if (mirrorIdx >= 0 && match) row[mirrorIdx] = match
  return row
})

// Extra SQL types shown below the pinned row while expanded, alphabetically
// sorted so the grown family stays scannable, narrowed by the filter input.
// Types already visible in the pinned row (including the live mirror slot)
// are not repeated.
const sqlTypeFilter = ref('')

const sqlMoreSubTypes = computed(() => {
  if (category.value !== 'sql' || !sqlTypesExpanded.value) return []
  const shown = new Set(sqlPinnedRow.value.map(st => st.dbType))
  const q = sqlTypeFilter.value.trim().toLowerCase()
  const list = currentSubTypes.value
    .filter(st => !shown.has(st.dbType))
    .filter(st => q === '' || st.label.toLowerCase().includes(q) || (st.dbType || '').toLowerCase().includes(q))
    .sort((a, b) => a.label.localeCompare(b.label))
  // Sentinel action entry (not a selectable type): opens the database plugin
  // settings so JDBC-driver-only databases can be added from here. Hidden on
  // mobile (no JVM bridge) and in server mode — plugin management lives on
  // the host, not in the UI.
  if (!isMobilePlatform() && !webServerMode.value) {
    list.push({
      type: 'add-database',
      label: t('db.addDatabase'),
      icon: Plus,
      pinned: false,
    })
  }
  return list
})

function isSubTypeActive(st: SubTypeInfo): boolean {
  if (st.dbType) {
    return form.type === 'database' && form.dbType === st.dbType
  }
  if (st.containerRuntime) {
    return form.type === 'container' && form.containerRuntime === st.containerRuntime
  }
  return form.type === st.type
}

function onSubTypeClick(st: SubTypeInfo) {
  if (st.type === 'add-database') {
    // Jump to the plugin settings and close this dialog: the user is leaving
    // to configure a plugin, not picking a type to fill in.
    openDatabasePluginSettings()
    visible.value = false
    return
  }
  selectType(st)
}

// Jump to settings → 数据库插件 (same tab-reuse logic as App.openSettings).
function openDatabasePluginSettings() {
  const existingTab = tabStore.tabs.find(t => t.type === 'settings')
  if (existingTab) {
    tabStore.setActiveTab(existingTab.id)
  } else {
    const panel = panelStore.createPanel(null, 'settings')
    panelStore.updateTitle(panel.id, t('settings.title'))
    const tab = tabStore.createTab('settings', t('settings.title'), panel.id)
    panelStore.movePanelToTab(panel.id, tab.id)
  }
  settingsStore.activeCategory = 'jdbc-plugins'
}

function selectType(st: SubTypeInfo) {
  if (st.dbType) {
    form.type = 'database'
    form.dbType = st.dbType
  } else if (st.containerRuntime) {
    form.type = 'container'
    form.containerRuntime = st.containerRuntime as 'docker' | 'podman' | 'nerdctl' | 'wslc'
  } else {
    form.type = st.type
  }
  // Picking a type from the expanded extra rows is done: collapse back to the
  // pinned row and let the mirror slot take over the selection.
  if (category.value === 'sql' && sqlTypesExpanded.value) {
    sqlTypesExpanded.value = false
    captureSqlMirror()
  }
}

function onCategorySelect(catKey: string) {
  if (category.value === catKey) return
  const subs = allSubTypes.value[catKey]
  if (subs && subs.length > 0) {
    selectType(subs[0])
  }
}

function getShellLabel(path: string): string {
  return getShellLabelBase(path)
}

// Local-shell options exclude WSL entries: the ordinary local terminal type
// never surfaces `wsl://<distro>` shells (those belong to the wsl type).
const localShellOptions = computed(() =>
  settingsStore.availableShells
    .filter(sh => !sh.toLowerCase().startsWith('wsl://'))
    .map(sh => ({ label: getShellLabel(sh), value: sh }))
)

// WSL options reuse the terminal "shell" field: their value is the `wsl://<distro>`
// shell path (which carries the distro on the backend), not a separate field.
const wslShellOptions = computed(() =>
  settingsStore.availableShells
    .filter(sh => sh.toLowerCase().startsWith('wsl://'))
    .map(sh => ({ label: getShellLabel(sh), value: sh }))
)

const shellOptionsForType = computed(() =>
  form.type === 'wsl' ? wslShellOptions.value : localShellOptions.value
)

// Per-shell brand mark for the dropdown row, falling back to the generic
// terminal glyph for shells without a dedicated mark (cmd, nushell...).
function shellOptionIcon(path: string) {
  const id = localShellMarkId(path)
  return id ? SHELL_BRAND_ICONS[id] ?? OS_BRAND_ICONS[id] ?? SquareTerminal : SquareTerminal
}

const x11HintKey = computed(() => {
  if (platform.value === 'darwin') return 'conn.x11ForwardingDescMac'
  return ''
})
const passwordInputKey = ref(0)

const postLoginMode = ref<'script' | 'expect'>('script')
const showAdvanced = ref(false)

// Connection types that support the "test connection" button (issue #377).
// local/serial/mosh/vnc/rdp/spice/x11-desktop don't have a non-interactive probe.
const TESTABLE_TYPES = ['ssh', 'telnet', 'winrm', 'ftp', 'sftp', 'scp', 's3', 'webdav', 'smb', 'database', 'mongodb', 'redis', 'elasticsearch', 'opensearch', 'valkey', 'k8s', 'container', 'tcp', 'rdp', 'vnc', 'spice', 'x11-desktop']
// Test-connection result state: 'checking' shows a spinner; 'success'/'error'
// keep a colored status icon on the button until the next test or a reopen.
const testStatus = ref<'idle' | 'checking' | 'success' | 'error'>('idle')
const canTest = computed(() => TESTABLE_TYPES.includes(form.type))

const serialPorts = ref<{ name: string; label: string }[]>([])
const serialScanning = ref(false)
let scanPending = false
const portPlaceholder = computed(() => {
  if (serialScanning.value) return t('serial.scanning')
  if (serialPorts.value.length === 0) return t('serial.noPorts')
  return t('serial.portLabel')
})

async function scanSerialPorts(quiet = false) {
  if (scanPending) return
  scanPending = true
  serialScanning.value = !quiet
  try {
    const ports: { name: string; product: string; vid: string; pid: string }[] = await SerialPortDetails()
    serialPorts.value = ports.map(({ name, product, vid, pid }) => ({
      name,
      label: [name, product, vid && pid ? [vid, pid].join(':') : ''].filter(Boolean).join(' · '),
    }))
  } catch (error) {
    if (!quiet) msg.error(String(error))
  } finally {
    scanPending = serialScanning.value = false
  }
}

const props = defineProps<{
  modelValue: boolean
  editConfig?: ConnectionConfig
  defaultGroupId?: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  save: [config: ConnectionConfig]
  connect: [config: ConnectionConfig]
  connectOnly: [config: ConnectionConfig]
  cancel: []
}>()

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v)
})

// Re-fetch enabled JDBC plugins on every dialog open: the form component
// stays mounted for the app lifetime, so an onMounted-only fetch would never
// see plugins configured after launch.
watch(visible, (v) => {
  if (v) reloadJdbcPlugins()
}, { immediate: true })

// Dismissal bookkeeping: close routed through save/connect/connectOnly is
// "handled" (the host already cleared its state); any other close — cancel
// button, X, Esc, overlay click — reports `cancel` so the host can reset the
// edited config. Reset on every open.
let handled = false
// Form reset is deferred to the dialog's @closed event: resetting while the
// close transition is still fading out would flash default values (port 22,
// no group) for a frame. Reopening the dialog cancels the pending reset.
let pendingReset = false
watch(visible, (v) => {
  if (v) {
    handled = false
    pendingReset = false
  } else if (!handled) {
    emit('cancel')
  }
}, { immediate: true })

// Fires after the close transition finishes, so the reset below can't flash
// default values (port 22, no group) while the dialog is still fading out.
function onDialogClosed() {
  if (!pendingReset) return
  pendingReset = false
  resetForm()
  if (props.defaultGroupId) {
    selectedGroupId.value = props.defaultGroupId
    form.groupId = props.defaultGroupId
  }
}

const hostInputRef = ref<InstanceType<typeof ElInput> | null>(null)

function onDialogOpened() {
  // Every open starts collapsed: the SQL extra-types grid never carries over
  // from a previous dialog session.
  sqlTypesExpanded.value = false
  sqlTypeFilter.value = ''
  // Sync the mirror slot with a loaded non-pinned SQL type (edit) so the
  // collapsed row always shows the current selection.
  captureSqlMirror()
  // New connections: focus the host field by default. The dialog's @opened
  // event fires after the open transition, so the host input is mounted.
  if (!isEdit.value) {
    nextTick(() => hostInputRef.value?.focus())
  }
}

const isEdit = computed(() => !!props.editConfig?.id)

// Category comes from the connectionTypes registry; only the discriminated
// 'database' type needs the dbType check (SQL vs NoSQL).
const category = computed(() => {
  if (form.type === 'database') return isSqlDbType(form.dbType) ? 'sql' : 'nosql'
  return connectionTypeInfo(form.type)?.category || 'terminal'
})

const sshConnections = computed(() =>
  connectionStore.connections
    .filter(c => c.type === 'ssh' && c.id !== form.id)
    .sort((a, b) => a.name.localeCompare(b.name))
)

const isSqliteDb = computed(() =>
  form.type === 'database' && form.dbType === 'sqlite'
)

const TUNNEL_UNSUPPORTED = ['mosh', 'local', 'wsl', 'serial', 'container']
// SQLite is an embedded file database — an SSH tunnel forwards TCP streams,
// which cannot reach it.
const showTunnel = computed(() =>
  !TUNNEL_UNSUPPORTED.includes(form.type) && !isSqliteDb.value
)
// Types whose first outbound TCP dial routes through the configured proxy.
// Excluded: no network egress (local/wsl/serial), UDP-only (mosh), special
// paths (container inherits its referenced SSH connection's proxy silently),
// and driver limits (sqlite file db, rqlite, redis sentinel — no dialer hook).
const PROXY_UNSUPPORTED = ['mosh', 'local', 'wsl', 'wsl-file', 'serial', 'container']
const showProxy = computed(() =>
  !PROXY_UNSUPPORTED.includes(form.type) &&
  !isSqliteDb.value &&
  form.dbType !== 'rqlite' &&
  !isRedisSentinel.value
)
const showAdvancedToggle = computed(() =>
  showTunnel.value || form.type === 'ssh' || form.type === 'sftp' || form.type === 'scp' || form.type === 'telnet' || form.type === 'winrm' || form.type === 'mosh' || form.type === 'local' || form.type === 'wsl' || form.type === 'serial' || form.type === 'ftp' || form.type === 'database' || isElasticsearch.value || form.type === 'x11-desktop' || form.type === 'rdp'
)

const isRedisSentinel = computed(() =>
  (form.type === 'redis' || form.type === 'valkey') && form.redisMode === 'sentinel'
)
const isElasticsearch = computed(() =>
  form.type === 'elasticsearch' || form.type === 'opensearch'
)
const isEsApiKey = computed(() =>
  isElasticsearch.value && form.authType === 'apikey'
)

const defaultParamsHint = computed(() => {
  // Standalone MongoDB form carries no dbType — key off the type itself.
  // Mirrors buildMongoURI's built-in defaults. The prefix is localized; the
  // parameter examples themselves stay literal.
  if (form.type === 'mongodb') return `${t('db.paramsDefault')}: authSource=admin&directConnection=true`
  switch (form.dbType) {
    case 'mysql': return `${t('db.paramsDefault')}: charset=utf8mb4`
    case 'postgres': return `${t('db.paramsDefault')}: sslmode=disable`
    case 'sqlserver': return `${t('db.paramsDefault')}: encrypt=disable`
    case 'gbase8s': return `${t('db.paramsExample')}: GBASEDBTSERVER=<服务名>`
    case 'sqlite': return `${t('db.paramsExample')}: journal_mode=WAL`
    default: return ''
  }
})

const form = reactive<ConnectionConfig>({
  id: '',
  name: '',
  remark: '',
  aiPrompt: '',
  color: '',
  customIcon: '',
  customIconColor: undefined,
  type: 'ssh',
  host: '',
  port: 22,
  user: '',
  authType: 'password',
  kerberosRealm: '',
  password: '',
  keyPath: '',
  keyContent: '',
  totpEnabled: false,
  totpSecret: '',
  totpMode: '',
  totpReuseMinutes: 0,
  groupId: undefined,
  rdpFixedWidth: -2,
  rdpFixedHeight: -2,
  rdpDomain: '',
  rdpEnableNLA: true,
  rdpSecurityMode: 'nla-prefer',
  rdpAdminSession: false,
  rdpQuality: 'balanced',
  rdpKeyboardCapture: true,
  dbType: '',
  dbName: '',
  dbParams: '',
  esUseSsl: false,
  esPathPrefix: '',
  esSkipVerify: false,
  redisMode: 'standalone',
  redisMasterName: '',
  redisSentinels: '',
  redisKeySeparator: ':',
  sentinelUser: '',
  sentinelPassword: '',
  postLoginScript: '',
  postLoginExpectSteps: [],
  sftpMaxConcurrency: 5,
  fileTransferProto: 'sftp' as 'sftp' | 'scp' | 'none',
  x11Forwarding: false,
  agentForwarding: false,
  sshDiscoveryEnabled: true,
  sshKeepAliveEnabled: null as boolean | null,
  sshKeepAliveInterval: 0,
  ftpEncryption: 'none',
  ftpSkipVerify: false,
  // Web connections target appliances with self-signed certificates in the
  // overwhelmingly common case, so skip-verify defaults to on.
  webInsecureTls: true,
  vncShared: true,
  desktopPreferences: undefined,
  desktopView: undefined,
  vncRepeaterID: '',
  vncClipboardEncoding: 'auto',
  vncSecurity: 'auto',
  vncSkipVerify: false,
  vncAuthType: 'auto',
  vncQuality: 6,
  vncCompression: 2,
  vncEncoding: 'auto',
  vncResizeSession: false,
  encoding: 'utf-8',
  termType: 'xterm-256color',
  fontFamily: '',
  backspaceKey: 'del',
  gridCols: 0,
  gridRows: 0,
  symbolWidth: '',
  inputAssist: '',
  shortcutMode: '',
  clearToScrollback: undefined,
  moshPort: '',
  moshLang: '',
  telnetNegotiationMode: 'active' as 'active' | 'passive',
  telnetSendMode: 'character' as 'character' | 'line',
  winrmUseHttps: false,
  winrmSkipVerify: false,
  winrmAuthType: 'ntlm' as 'ntlm' | 'basic',
  localEcho: false,
  newlineMode: 'cr' as 'cr' | 'crlf' | 'lf',
  shellPath: '',
  shellArgs: '',
  cwd: '',
  localDir: '',
  smbDomain: 'WORKGROUP',
  smbShare: '',
  s3Region: 'us-east-1',
  s3Bucket: '',
  s3UrlStyle: 'virtual',
  logOnConnect: false,
  k8sConfigPath: '~/.kube/config',
  k8sConfigInline: '',
  k8sContext: '',
  k8sNamespace: 'default',
  containerTransport: 'ssh',
  containerSSHConnId: undefined,
  containerRuntime: 'docker',
  containerRunMode: 'user',
  proxyId: undefined,
  x11DesktopDesktopType: 'gnome',
  x11DesktopCustomCmd: '',
  sshAlgorithms: undefined,
})

// ── Terminal scene presets ──
// A preset only fills the explicit terminal options below; it is never
// persisted or read at runtime. Editing any option turns the selection into
// "custom" automatically.
const TERMINAL_SCENE_TYPES = ['ssh', 'telnet', 'mosh', 'local', 'wsl', 'serial', 'tcp']
const supportsTerminalScene = computed(() => TERMINAL_SCENE_TYPES.includes(form.type))

interface ScenePresetState {
  gridCols: number
  gridRows: number
  symbolWidth: string
  inputAssist: string
  shortcutMode: string
  clearToScrollback: boolean | undefined
  encoding: string
  termType: string
  backspaceKey: string
  fontFamily: string
}
type ScenePresetId = 'default' | 'bbs' | 'legacy-network' | 'legacy-unix' | 'gbk-console' | 'custom'
const SCENE_PRESETS: Record<Exclude<ScenePresetId, 'custom'>, ScenePresetState> = {
  default: {
    gridCols: 0, gridRows: 0, symbolWidth: '', inputAssist: '', shortcutMode: '',
    clearToScrollback: undefined, encoding: 'utf-8', termType: 'xterm-256color', backspaceKey: 'del', fontFamily: '',
  },
  bbs: {
    gridCols: 80, gridRows: 24, symbolWidth: 'legacy-double', inputAssist: 'raw', shortcutMode: 'terminal-only',
    clearToScrollback: false, encoding: 'gbk', termType: 'xterm-256color', backspaceKey: 'del', fontFamily: 'NSimSun',
  },
  'legacy-network': {
    gridCols: 0, gridRows: 0, symbolWidth: '', inputAssist: 'raw', shortcutMode: 'normal',
    clearToScrollback: undefined, encoding: 'utf-8', termType: 'vt100', backspaceKey: 'bs', fontFamily: '',
  },
  'legacy-unix': {
    gridCols: 80, gridRows: 24, symbolWidth: '', inputAssist: 'raw', shortcutMode: 'normal',
    clearToScrollback: undefined, encoding: 'utf-8', termType: 'vt100', backspaceKey: 'del', fontFamily: '',
  },
  'gbk-console': {
    gridCols: 0, gridRows: 0, symbolWidth: 'legacy-double', inputAssist: '', shortcutMode: '',
    clearToScrollback: undefined, encoding: 'gbk', termType: 'xterm-256color', backspaceKey: 'del', fontFamily: '',
  },
}

function currentSceneState(): ScenePresetState {
  return {
    gridCols: form.gridCols || 0,
    gridRows: form.gridRows || 0,
    symbolWidth: form.symbolWidth || '',
    inputAssist: form.inputAssist || '',
    shortcutMode: form.shortcutMode || '',
    clearToScrollback: form.clearToScrollback ?? undefined,
    encoding: form.encoding || 'utf-8',
    termType: form.termType || 'xterm-256color',
    backspaceKey: form.backspaceKey || 'del',
    fontFamily: form.fontFamily || '',
  }
}

const bbsEnabled = computed({
  get: () => isBbs(form),
  set: (on: boolean) => {
    form.bbsMode = on ? 'on' : 'off'
    if (!on) form.bbsKeepAlive = undefined
  },
})

const canSetSendEncoding = computed(() => form.type === 'ssh' || form.type === 'telnet')
const terminalCodecs = [
  { label: 'Unicode (UTF-8)', value: 'utf-8' },
  { label: 'Simplified Chinese (GBK)', value: 'gbk' },
  { label: 'Simplified Chinese (GB2312)', value: 'gb2312' },
  { label: 'Simplified Chinese (GB18030)', value: 'gb18030' },
  { label: 'Traditional Chinese (Big5)', value: 'big5' },
  { label: 'Japanese (Shift-JIS)', value: 'shift-jis' },
  { label: 'Japanese (EUC-JP)', value: 'euc-jp' },
  { label: 'Korean (EUC-KR)', value: 'euc-kr' },
  { label: 'Latin-1', value: 'latin-1' },
]
const scenePreset = computed<ScenePresetId>({
  get: () => {
    const state = currentSceneState()
    for (const id of Object.keys(SCENE_PRESETS) as Array<Exclude<ScenePresetId, 'custom'>>) {
      const preset = SCENE_PRESETS[id]
      if ((Object.keys(preset) as Array<keyof ScenePresetState>).every(k => state[k] === preset[k])) return id
    }
    return 'custom'
  },
  set: (id) => {
    if (id === 'custom') return
    form.bbsMode = id === 'bbs' ? 'on' : undefined
    if (id !== 'bbs') form.bbsKeepAlive = undefined
    const preset = SCENE_PRESETS[id]
    form.gridCols = preset.gridCols
    form.gridRows = preset.gridRows
    form.symbolWidth = preset.symbolWidth as ConnectionConfig['symbolWidth']
    form.inputAssist = preset.inputAssist as ConnectionConfig['inputAssist']
    form.shortcutMode = preset.shortcutMode as ConnectionConfig['shortcutMode']
    form.clearToScrollback = preset.clearToScrollback
    form.sendEncoding = undefined
    form.encoding = preset.encoding
    form.termType = preset.termType
    form.backspaceKey = preset.backspaceKey as ConnectionConfig['backspaceKey']
    form.fontFamily = preset.fontFamily
  },
})

// Per-connection terminal font. Installed families come from the backend;
// an arbitrary family can still be typed via allow-create.
const installedFonts = ref<string[]>([])
const terminalFontOptions = computed(() =>
  installedFonts.value.length > 0 ? installedFonts.value : ['JetBrains Mono Variable']
)
async function loadTerminalFonts() {
  try {
    const fonts = await GetAllFonts()
    installedFonts.value = (fonts || [])
      .map(f => f?.Name)
      .filter((name): name is string => !!name)
      .sort((a, b) => a.localeCompare(b))
  } catch {
    installedFonts.value = []
  }
}

// Fixed terminal grid presets. The server owns the grid (e.g. 80x24 for
// traditional BBS); 0x0 means fit the pane.
const GRID_PRESETS = [
  { value: '', cols: 0, rows: 0, labelKey: '' },
  { value: '80x24', cols: 80, rows: 24, labelKey: 'conn.grid80x24' },
  { value: '80x25', cols: 80, rows: 25, labelKey: 'conn.grid80x25' },
  { value: '132x24', cols: 132, rows: 24, labelKey: 'conn.grid132x24' },
]
const gridSizeModel = computed({
  get: () => {
    const cols = form.gridCols || 0
    const rows = form.gridRows || 0
    return cols > 0 && rows > 0 ? `${cols}x${rows}` : ''
  },
  set: (value: string) => {
    const preset = GRID_PRESETS.find(p => p.value === value)
    if (!preset) return
    form.gridCols = preset.cols
    form.gridRows = preset.rows
  },
})
const customGridSize = computed(() => {
  const value = gridSizeModel.value
  return value && !GRID_PRESETS.some(p => p.value === value) ? value : ''
})

const clearToScrollbackModel = computed({
  get: () => form.clearToScrollback === undefined ? '' : String(form.clearToScrollback),
  set: (value: string) => {
    form.clearToScrollback = value === '' ? undefined : value === 'true'
  },
})

const iconPickerVisible = ref(false)
const tabColorPopoverVisible = ref(false)
// Current tab tint, shown as the square swatch on the tab-color button.
const tabColorPreviewRgb = computed(() => tabColorRgb(form.color))

function selectTabColor(key: string) {
  form.color = key
  tabColorPopoverVisible.value = false
}
// Live preview of the icon/color the connection will show in the sidebar.
const iconPreview = computed(() =>
  connectionDisplayIcon(form, undefined) ?? connectionTypeIcon(form) ?? Database)
const iconDefault = computed(() =>
  connectionDisplayIcon({ ...form, customIcon: undefined }) ?? connectionTypeIcon(form) ?? Database)
const iconPreviewColor = computed(() =>
  connectionDisplayColor(form) ?? 'var(--text-secondary)')

// SSH algorithm mode: a connection-level preference stored in
// sshAlgorithms. undefined = compatible (the built-in full set); custom
// mode opens the algorithm editor to fill the four preference lists.
const isSSHAlgoType = computed(() => ['ssh', 'scp', 'sftp', 'mosh', 'x11-desktop'].includes(form.type))

// One-time password: totpEnabled = uniTerm generates the code from a secret,
// totpMode 'append' = password+code go out as one password (RHEL IdM).
// Appending needs a password login, so key/agent logins don't offer it.
const canAppendOTP = computed(() => form.authType === 'password' || form.authType === 'identity')
const otpEnabled = computed({
  get: () => otpEnabledOf(form),
  set: (v: boolean) => setOtpEnabled(form, v),
})
const otpType = computed({
  get: () => otpTypeOf(form),
  set: (v: OtpType) => setOtpType(form, v),
})
watch(canAppendOTP, (ok) => {
  if (!ok && form.totpMode === 'append') setOtpType(form, 'separate')
})
// SSH keepalive (issue #1696): the switch maps to a tri-state field where
// null/undefined = enabled (the historical default) and false = explicitly
// off, so old saved connections keep the keepalive without a stored value.
// The interval mirrors that: 0 = backend default (90s), otherwise seconds.
const sshKeepAliveOn = computed({
  get: () => form.sshKeepAliveEnabled !== false,
  set: (v: boolean) => { form.sshKeepAliveEnabled = v ? null : false },
})
const sshKeepAliveIntervalSec = computed({
  get: () => form.sshKeepAliveInterval || 90,
  set: (v: number | undefined) => { form.sshKeepAliveInterval = (v && v !== 90) ? v : 0 },
})

// Connection types whose companion file panel has both a local pane and a
// remote pane (the sftp-family panel renders both regardless of the wire
// protocol behind it). These get the local/remote start-path fields.
const hasFileStartPaths = computed(() =>
  ['scp', 'sftp', 'ftp', 's3', 'smb', 'webdav', 'container', 'local-file', 'wsl-file'].includes(form.type))

// Identity (密钥库) auth extends beyond the SSH family (issues #1389/#1440):
// every protocol that authenticates with a username+password pair can
// reference a password-type identity. VNC can use a username for macOS account
// login; SPICE hides the user-override field. SQLite/rqlite
// carry no credentials at all. Key-type identities only make sense for the
// SSH family — the identity select filters to password entries elsewhere.
const IDENTITY_USERLESS_TYPES = ['spice']
const IDENTITY_EXTRA_TYPES = ['rdp', 'telnet', 'winrm', 'ftp', 'smb', 'webdav', 's3', 'vnc', 'spice', 'redis', 'mongodb', 'elasticsearch', 'opensearch', 'valkey']
const supportsIdentityAuth = computed(() => {
  if (isSSHAlgoType.value) return true
  if (form.type === 'database') return form.dbType !== 'sqlite' && form.dbType !== 'rqlite'
  return IDENTITY_EXTRA_TYPES.includes(form.type)
})
const showsIdentityUserField = computed(() =>
  supportsIdentityAuth.value && !IDENTITY_USERLESS_TYPES.includes(form.type)
)
const selectableIdentities = computed(() =>
  isSSHAlgoType.value
    ? identityStore.identities
    : identityStore.identities.filter(i => i.authType === 'password')
)
// Identity login with the OTP switch off inherits the identity's OTP; tell
// the user only when that identity actually has OTP configured.
const selectedIdentityHasOTP = computed(() => {
  const id = selectableIdentities.value.find(i => i.id === form.identityId)
  return !!id && otpEnabledOf(id)
})

// Advanced tabs: a pane renders only when at least one of its fields applies
// to the selected type. Individual fields keep their own v-if conditions —
// these only gate whole panes.
const advGroupTerminal = computed(() =>
  ['ssh', 'telnet', 'serial', 'mosh', 'local', 'wsl', 'tcp'].includes(form.type)
)
const advGroupNetwork = computed(() =>
  showProxy.value || showTunnel.value
)
const advGroupProtocol = computed(() =>
  ['database', 'mongodb', 'redis', 'elasticsearch', 'opensearch', 'valkey', 'ftp', 'vnc', 'serial', 'telnet', 'winrm', 'mosh', 'rdp', 'local', 'wsl',
   's3', 'smb', 'webdav', 'container', 'local-file', 'wsl-file'].includes(form.type) ||
  isSSHAlgoType.value
)

const vncDefaultViewOnly = computed<boolean>({
  get: () => Boolean(form.desktopPreferences?.viewOnly),
  set: (val: boolean) => {
    form.desktopPreferences = {
      ...(form.desktopPreferences || {}),
      viewOnly: val,
    }
  },
})

const advGroupAIPrompt = computed(() => advGroupTerminal.value || form.type === 'winrm')
type AdvancedTab = 'protocol' | 'terminal' | 'postLogin' | 'network' | 'aiPrompt'
interface AdvancedTabItem { key: AdvancedTab; labelKey: string }
const advancedTab = ref<AdvancedTab>('protocol')
const advGroupPostLogin = computed(() =>
  ['ssh', 'telnet', 'serial', 'mosh', 'local', 'wsl', 'tcp'].includes(form.type)
)
const visibleAdvancedTabs = computed<AdvancedTabItem[]>(() => {
  const tabs: AdvancedTabItem[] = []
  if (advGroupProtocol.value) tabs.push({ key: 'protocol', labelKey: 'conn.advGroupProtocol' })
  if (advGroupPostLogin.value) tabs.push({ key: 'postLogin', labelKey: 'conn.advGroupLogin' })
  if (advGroupTerminal.value) tabs.push({ key: 'terminal', labelKey: 'conn.advGroupTerminal' })
  if (advGroupNetwork.value) tabs.push({ key: 'network', labelKey: 'conn.advGroupNetwork' })
  if (advGroupAIPrompt.value) tabs.push({ key: 'aiPrompt', labelKey: 'conn.aiPrompt' })
  return tabs
})
watch(visibleAdvancedTabs, (tabs) => {
  if (tabs.length > 0 && !tabs.some(tab => tab.key === advancedTab.value)) advancedTab.value = tabs[0].key
}, { immediate: true })
const sshAlgoDialogVisible = ref(false)
const sshAlgoMode = computed<'compatible' | 'secure' | 'custom'>({
  get: () => form.sshAlgorithms?.mode ?? 'compatible',
  set: (mode) => {
    if (mode === 'compatible') {
      form.sshAlgorithms = undefined
      return
    }
    if (mode === 'secure') {
      form.sshAlgorithms = { mode: 'secure' }
      return
    }
    form.sshAlgorithms = { mode: 'custom', keyExchanges: [], ciphers: [], macs: [], hostKeys: [] }
    sshAlgoDialogVisible.value = true
  },
})

function onSSHAlgoSaved(config: SSHAlgoConfig) {
  form.sshAlgorithms = config
}

const RDP_ADAPTIVE_RESOLUTION = 'adaptive'
const RDP_CUSTOM_RESOLUTION = 'custom'

// Default preset list (mstsc-style), shared with the RDP status bar /
// fullscreen toolbar selectors; plus a "custom" entry that reveals free
// width/height inputs — the RDP protocol accepts any desktop size, so
// presets cannot cover every monitor (e.g. 1360×768).
const rdpResolutions = RDP_RESOLUTION_PRESETS

// computed (not a plain const) so the labels re-evaluate when the UI locale
// changes; a const would freeze the language from component-mount time.
const rdpResolutionOptions = computed(() => [
  { value: 'adaptive', label: t('rdp.adaptive') },
  { value: 'fullscreen', label: t('remoteDesktop.fullscreen') },
  ...rdpResolutions.map(r => ({ value: `${r.w}x${r.h}`, label: r.label })),
  { value: RDP_CUSTOM_RESOLUTION, label: t('rdp.customResolution') },
])

function rdpResolutionKey(w?: number, h?: number): string {
  if (!w || !h || w === -2 || h === -2) return RDP_ADAPTIVE_RESOLUTION
  if (w === -1 || h === -1) return 'fullscreen'
  const match = rdpResolutions.find(r => r.w === w && r.h === h)
  return match ? `${match.w}x${match.h}` : RDP_CUSTOM_RESOLUTION
}

const rdpResolution = ref<string>(RDP_ADAPTIVE_RESOLUTION)
const rdpCustomWidth = ref(1360)
const rdpCustomHeight = ref(768)

// Keep the form's fixed size fields in sync with the resolution picker.
watch(rdpResolution, (val) => {
  if (val === RDP_ADAPTIVE_RESOLUTION || val === 'fullscreen') {
    // Adaptive (-2) seeds the desktop from the window size (backend),
    // fullscreen (-1) follows the primary monitor — both are sentinels.
    const sentinel = val === RDP_ADAPTIVE_RESOLUTION ? -2 : -1
    form.rdpFixedWidth = sentinel
    form.rdpFixedHeight = sentinel
  } else if (val === RDP_CUSTOM_RESOLUTION) {
    form.rdpFixedWidth = rdpCustomWidth.value
    form.rdpFixedHeight = rdpCustomHeight.value
  } else {
    const [w, h] = val.split('x').map(Number)
    form.rdpFixedWidth = w
    form.rdpFixedHeight = h
  }
})

// A change to the custom width/height inputs applies immediately while
// "custom" is selected.
watch([rdpCustomWidth, rdpCustomHeight], ([w, h]) => {
  if (rdpResolution.value === RDP_CUSTOM_RESOLUTION && w && h) {
    form.rdpFixedWidth = w
    form.rdpFixedHeight = h
  }
})

const selectedGroupId = ref<string | undefined>(undefined)

// Runs immediately when the dialog mounts already open, so it must sit after
// form and selectedGroupId are initialized (otherwise touching them throws a
// temporal-dead-zone ReferenceError inside the watcher).
watch(visible, (val) => {
  if (val) {
    testStatus.value = 'idle'
    passwordInputKey.value++
    // Apply group on open: the defaultGroupId watch won't fire when the value
    // is unchanged, so restore it here to avoid losing the group on the second
    // consecutive create within the same group.
    if (!props.editConfig) {
      selectedGroupId.value = props.defaultGroupId
      form.groupId = props.defaultGroupId
    }
  }
}, { immediate: true })

// Tree data for el-tree-select
interface TreeOption {
  value: string
  label: string
  children?: TreeOption[]
}

const groupTreeData = computed<TreeOption[]>(() => {
  function buildTree(nodes: any[]): TreeOption[] {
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

// Main group picker adds a "New Group" entry at the top; the parent-group
// picker inside the new-group dialog reuses the plain tree.
const groupSelectTreeData = computed<TreeOption[]>(() => [
  { value: '__new__', label: t('conn.newGroup') },
  ...groupTreeData.value,
])

// New group dialog
const showNewGroupDialog = ref(false)

// New identity / proxy dialogs (reuse the settings ones, in "create" mode)
const identityDialogVisible = ref(false)
const proxyDialogVisible = ref(false)

function openNewIdentityDialog() {
  identityDialogVisible.value = true
}

// The synthetic "New ..." entry in the picker is an action: restore the
// previous selection and open the create dialog.
let previousIdentityId: string | undefined
watch(() => form.identityId, (val) => {
  if (val !== '__new__') previousIdentityId = val
}, { immediate: true })

function onIdentitySelect(value: string | undefined) {
  if (value !== '__new__') return
  form.identityId = previousIdentityId || ''
  openNewIdentityDialog()
}

// Enable toggle (issue #749): disabled proxies are dimmed and unselectable for
// NEW connections; existing connections referencing one dial directly (backend).
function proxyOptionLabel(p: Proxy): string {
  const base = `${p.name} (${p.kind} ${p.host}:${p.port})`
  return p.enabled === false ? `${base} — ${t('conn.proxyDisabled')}` : base
}

function openNewProxyDialog() {
  proxyDialogVisible.value = true
}

let previousProxyId: string | undefined
watch(() => form.proxyId, (val) => {
  if (val !== '__new__') previousProxyId = val
}, { immediate: true })

function onProxySelect(value: string | undefined) {
  if (value !== '__new__') return
  form.proxyId = previousProxyId
  openNewProxyDialog()
}

// After creating an item from the picker's "New ..." entry, select it
// immediately so the user keeps typing. The stores are already up to date
// (the dialogs add via the same stores), so no explicit reload is needed.
function onIdentitySaved(id: Identity) {
  form.identityId = id.id
}

function onProxySaved(p: Proxy) {
  form.proxyId = p.id
}

// ── K8s state ──
const k8sSourceMode = ref<'file' | 'inline'>('inline')
const k8sContexts = ref<K8sContextInfo[]>([])
const k8sContextsLoading = ref(false)
const k8sContextsError = ref('')
// Guard against watchers wiping restored state during edit-hydration.
const hydrating = ref(false)

// True once the user hand-edits the namespace field, so that switching the
// k8s context later doesn't silently overwrite a value they typed.
const k8sNamespaceTouched = ref(false)
// Namespace suggestions drawn from the contexts' declared defaults plus the
// current field value. allow-create lets the user type any namespace.
const k8sNamespaceOptions = computed(() => {
  const set = new Set<string>()
  if (form.k8sNamespace) set.add(form.k8sNamespace)
  for (const c of k8sContexts.value) if (c.namespace) set.add(c.namespace)
  return Array.from(set)
})

watch(() => props.editConfig, (config) => {
  if (config) {
    // Always reset first so fields absent from the config (e.g. an empty
    // password) don't leak values from a previously edited connection. Then
    // merge the config over the clean defaults.
    resetForm()
    hydrating.value = true
    Object.assign(form, { ...config, postLoginExpectSteps: cloneExpectSteps(config.postLoginExpectSteps || []) })
    if (!form.vncSecurity) form.vncSecurity = 'auto'
    if (!form.vncAuthType) form.vncAuthType = 'auto'
    if (!form.vncEncoding) form.vncEncoding = 'auto'
    if (form.vncQuality == null) form.vncQuality = 6
    if (form.vncCompression == null) form.vncCompression = 2
    // Legacy BBS profile fields from earlier builds are superseded by the
    // explicit terminal scene options.
    delete (form as unknown as Record<string, unknown>).bbs
    delete (form as unknown as Record<string, unknown>).bbsFont
    delete (form as unknown as Record<string, unknown>).bbsRatio
    if (!form.termType) form.termType = 'xterm-256color'
    // Configs saved before the auth-type radio covered the identity-capable
    // types (rdp/telnet/ftp/...) carry authType: "" — the backends treat empty
    // as password, so backfill it to keep the radio and password field shown.
    if (!form.authType) form.authType = 'password'
    // Backfill legacy ES auth: older versions stored the auth type in a dedicated
    // `esAuthType` ('basic'|'apikey') and the key in `esApiKey`. Both now live in
    // the shared `authType` ('password'|'apikey') and `password` fields.
    if (isElasticsearch.value) {
      const legacy = config as any
      const legacyType = legacy?.esAuthType
      if (legacyType) {
        form.authType = legacyType === 'apikey' ? 'apikey' : 'password'
        if (form.authType === 'apikey' && !form.password && legacy?.esApiKey) {
          form.password = legacy.esApiKey
        }
      } else if (form.authType !== 'apikey' && form.authType !== 'password') {
        form.authType = 'password'
      }
    }
    form.x11Forwarding = config.x11Forwarding ?? false
    // The NLA switch must follow the new-connection default (true) when the
    // stored config predates the field: otherwise editing an old connection
    // and switching its type to RDP silently turns NLA off, and NLA-only
    // servers then reject the SSL-only negotiation.
    // The mode field wins; connections saved before it existed map the
    // legacy NLA boolean (false = TLS only, per the old retry-free behavior).
    // The missing-field default stays true so old connections keep NLA.
    form.rdpSecurityMode = config.rdpSecurityMode ?? (config.rdpEnableNLA === false ? 'tls' : 'nla-prefer')
    form.rdpAdminSession = config.rdpAdminSession ?? false
    // Older connections predate the tier field; they get the default tier.
    form.rdpQuality = config.rdpQuality ?? 'balanced'
    // Capture stays on for connections saved before the option existed.
    form.rdpKeyboardCapture = config.rdpKeyboardCapture ?? true
    form.agentForwarding = config.agentForwarding ?? false
    form.sshDiscoveryEnabled = config.sshDiscoveryEnabled ?? true
    // Existing SSH connections without the field default to SFTP (old behavior).
    form.fileTransferProto = config.fileTransferProto ?? 'sftp'
    // Redis key separator defaults to ":" (empty from old connections = ":").
    form.redisKeySeparator = config.redisKeySeparator ?? ':'
    postLoginMode.value = (config.postLoginExpectSteps?.length || 0) > 0 ? 'expect' : 'script'
    selectedGroupId.value = config.groupId || undefined
    // Sync k8s source-mode radio from restored config
    if (config.type === 'k8s') {
      k8sSourceMode.value = config.k8sConfigInline ? 'inline' : 'file'
    }
    // Defaults for container connections saved before these fields existed
    if (config.type === 'container') {
      form.containerTransport = config.containerTransport ?? 'ssh'
      form.containerRuntime = config.containerRuntime ?? 'docker'
      form.containerRunMode = config.containerRunMode ?? 'user'
    }
    if (config.type === 'x11-desktop') {
      form.x11DesktopDesktopType = config.x11DesktopDesktopType ?? 'gnome'
      form.x11DesktopCustomCmd = config.x11DesktopCustomCmd ?? ''
    }
    // Sync resolution picker to the config's fixed size. Sizes outside the
    // preset list fall back to the custom inputs so they stay visible and
    // editable.
    rdpResolution.value =
      config.rdpFixedWidth === -2
        ? RDP_ADAPTIVE_RESOLUTION
        : config.rdpFixedWidth === -1
          ? 'fullscreen'
          : rdpResolutionKey(config.rdpFixedWidth, config.rdpFixedHeight)
    if (rdpResolution.value === RDP_CUSTOM_RESOLUTION) {
      rdpCustomWidth.value = config.rdpFixedWidth ?? 1360
      rdpCustomHeight.value = config.rdpFixedHeight ?? 768
    }
    nextTick(() => { hydrating.value = false })
  } else {
    // Defer the reset to the dialog's @closed event — clearing editConfig
    // happens right after save while the close transition is still running,
    // and an immediate reset would flash defaults (port 22, no group).
    pendingReset = true
  }
}, { immediate: true })

watch(() => props.defaultGroupId, (gid) => {
  if (!props.editConfig && gid) {
    selectedGroupId.value = gid
    form.groupId = gid
  }
}, { immediate: true })

// Auto-switch default port when changing type
watch(() => form.type, (newType) => {
  // A result icon for the previous type is stale; clear it.
  testStatus.value = 'idle'
  if (newType !== 'ssh' && postLoginMode.value === 'expect') {
    postLoginMode.value = 'script'
  }
  // A key-type identity reference can't drive non-SSH protocols; drop it when
  // switching to one (the select only lists password identities there).
  if (!isSSHAlgoType.value) {
    const selected = identityStore.identities.find(i => i.id === form.identityId)
    if (selected && selected.authType !== 'password') form.identityId = ''
  }
  if (isEdit.value) return
  const port = defaultPortFor(newType)
  if (port !== undefined) form.port = port
  // Switching to a web connection defaults skip-TLS-verify on (self-signed
  // appliance certificates); other types don't carry the flag.
  if (newType === 'web') {
    form.webInsecureTls = true
  }
  if (isElasticsearch.value) {
    // ES shares the common `authType` field; default to 'password' unless an API key was already chosen.
    form.authType = form.authType === 'apikey' ? 'apikey' : 'password'
  }
  // Auth modes the new type can't use fall back to password: key/keyText/
  // agent are SSH-family-only, apikey is ES-only, and identity needs an
  // identity-capable type (the remote-desktop/file/db families support it
  // too). A password-type identity survives a switch between two
  // identity-capable types (e.g. rdp → vnc). Kerberos also applies to WinRM,
  // selected through the same shared authType.
  if (!isSSHAlgoType.value && ['key', 'keyText', 'agent'].includes(form.authType)) {
    form.authType = 'password'
  }
  if (!isSSHAlgoType.value && newType !== 'winrm' && form.authType === 'kerberos') {
    form.authType = 'password'
  }
  if (form.authType === 'apikey' && !isElasticsearch.value) {
    form.authType = 'password'
  }
  if (form.authType === 'identity' && !supportsIdentityAuth.value) {
    form.authType = 'password'
  }
  // The shell ("terminal type") is specific to local/wsl; always reset to the
  // new type's default instead of inheriting the previous type's shell path.
  if (newType === 'local' && localShellOptions.value.length > 0) {
    form.shellPath = localShellOptions.value[0].value
  }
  if (newType === 'wsl' && wslShellOptions.value.length > 0) {
    form.shellPath = wslShellOptions.value[0].value
  }
  // The standalone WSL file browser carries the distro on the same
  // wsl://<distro> shell-path field; default it like the wsl terminal.
  if (newType === 'wsl-file' && wslShellOptions.value.length > 0) {
    form.shellPath = wslShellOptions.value[0].value
  }
})

watch(() => visible.value && form.type === 'serial', (active, _, onCleanup) => {
  if (!active) return
  form.serialBaudRate ||= 115200
  form.serialDataBits ||= 8
  form.serialStopBits ||= 1
  form.serialParity ||= 'none'
  form.serialFlowControl ||= 'none'
  form.serialReceiveMode ||= 'auto'
  form.serialSendMode ||= 'character'
  void scanSerialPorts()
  const timer = window.setInterval(() => void scanSerialPorts(true), 2000)
  onCleanup(() => window.clearInterval(timer))
}, { immediate: true })

// WinRM swaps between the standard HTTP (5985) and HTTPS (5986) ports when
// the HTTPS switch changes and the port still holds one of those defaults.
watch(() => form.winrmUseHttps, (https) => {
  if (form.type !== 'winrm') return
  if (https && form.port === 5985) form.port = 5986
  else if (!https && form.port === 5986) form.port = 5985
})

// Auto-switch default port when changing SQL database subtype
watch(() => form.dbType, (newType) => {
  if (isEdit.value) return
  const port = defaultPortFor('database', newType)
    ?? jdbcPlugins.value.find(p => p.dbType === newType)?.defaultPort
  if (port) form.port = port
  // SQLite is file-backed and carries no port or tunnel.
  if (newType === 'sqlite') {
    form.port = 0
    form.tunnelSSHConnId = undefined
  }
})

// Clear the identity reference when switching away from the identity auth
// type, and don't carry credentials (username, password/passphrase, key path,
// key content, kerberos realm) across an auth type switch — each type owns its
// own fields. Skip while hydrating the form from an existing config, or
// opening the edit dialog would wipe the stored credentials.
watch(() => form.authType, (val) => {
  if (hydrating.value) return
  if (val !== 'identity') form.identityId = ''
  if (val !== 'kerberos') form.kerberosRealm = ''
  form.user = ''
  form.password = ''
  form.keyPath = ''
  form.keyContent = ''
})

function resetForm() {
  // Always re-hide the keyText paste area when the dialog (re)opens, whether
  // editing an existing connection or creating a new one, so a prior reveal
  // can't leak the previous connection's PEM into a fresh edit.
  keyContentRevealed.value = false
  // Same for the inline kubeconfig area — a stored kubeconfig is sensitive
  // material just like a private key.
  k8sConfigRevealed.value = false
  form.id = ''
  form.name = ''
  form.remark = ''
  form.aiPrompt = ''
  form.color = ''
  form.customIcon = ''
  form.customIconColor = undefined
  iconPickerVisible.value = false
  tabColorPopoverVisible.value = false
  form.type = 'ssh'
  form.host = ''
  form.port = 22
  form.user = ''
  form.authType = 'password'
  form.password = ''
  form.keyPath = ''
  form.keyContent = ''
  form.totpEnabled = false
  form.totpSecret = ''
  form.totpMode = ''
  form.totpReuseMinutes = 0
  form.identityId = ''
  form.groupId = undefined
  form.rdpFixedWidth = -2
  form.rdpFixedHeight = -2
  form.rdpDomain = ''
  form.rdpEnableNLA = true
  form.rdpSecurityMode = 'nla-prefer'
  form.rdpAdminSession = false
  form.rdpQuality = 'balanced'
  form.rdpKeyboardCapture = true
  form.kerberosRealm = ''
  form.sshAlgorithms = undefined
  form.dbType = ''
  form.dbName = ''
  form.dbParams = ''
  form.esUseSsl = false
  form.esPathPrefix = ''
  form.esSkipVerify = false
  form.redisMode = 'standalone'
  form.redisMasterName = ''
  form.redisSentinels = ''
  form.redisKeySeparator = ':'
  form.sentinelUser = ''
  form.sentinelPassword = ''
  form.postLoginScript = ''
  form.postLoginExpectSteps = []
  postLoginMode.value = 'script'
  form.sftpMaxConcurrency = 5
  form.fileTransferProto = 'sftp'
  form.x11Forwarding = false
  form.agentForwarding = false
  form.sshDiscoveryEnabled = true
  form.sshKeepAliveEnabled = null
  form.sshKeepAliveInterval = 0
  form.ftpEncryption = 'none'
  form.ftpSkipVerify = false
  form.vncShared = true
  form.desktopPreferences = undefined
  form.desktopView = undefined
  form.vncRepeaterID = ''
  form.vncClipboardEncoding = 'auto'
  form.vncSecurity = 'auto'
  form.vncSkipVerify = false
  form.vncAuthType = 'auto'
  form.vncQuality = 6
  form.vncCompression = 2
  form.vncEncoding = 'auto'
  form.vncResizeSession = false
  form.gridCols = 0
  form.gridRows = 0
  form.symbolWidth = ''
  form.inputAssist = ''
  form.bbsMode = undefined
  form.bbsKeepAlive = undefined
  form.shortcutMode = ''
  form.clearToScrollback = undefined
  form.sendEncoding = undefined
  form.encoding = 'utf-8'
  form.termType = 'xterm-256color'
  form.fontFamily = ''
  form.backspaceKey = 'del'
  form.moshPort = ''
  form.moshLang = ''
  form.telnetNegotiationMode = 'active'
  form.telnetSendMode = 'character'
  form.winrmUseHttps = false
  form.winrmSkipVerify = false
  form.winrmAuthType = 'ntlm'
  form.localEcho = false
  form.newlineMode = 'cr'
  form.shellPath = ''
  form.shellArgs = ''
  form.cwd = ''
  form.localDir = ''
  form.serialPort = ''
  form.serialBaudRate = 115200
  form.serialDataBits = 8
  form.serialStopBits = 1
  form.serialParity = 'none'
  form.serialFlowControl = undefined
  form.serialReceiveMode = undefined
  form.serialSendMode = undefined
  form.serialDTR = form.serialRTS = undefined
  form.serialCharDelay = form.serialLineDelay = undefined
  form.tunnelSSHConnId = undefined
  form.proxyId = undefined
  form.logOnConnect = false
  form.k8sConfigPath = '~/.kube/config'
  form.k8sConfigInline = ''
  form.k8sContext = ''
  form.k8sNamespace = 'default'
  k8sNamespaceTouched.value = false
  form.containerTransport = 'ssh'
  form.containerSSHConnId = undefined
  form.containerRuntime = 'docker'
  form.containerRunMode = 'user'
  k8sSourceMode.value = 'inline'
  k8sContexts.value = []
  k8sContextsLoading.value = false
  k8sContextsError.value = ''
  rdpResolution.value = RDP_ADAPTIVE_RESOLUTION
  form.x11DesktopDesktopType = 'gnome'
  form.x11DesktopCustomCmd = ''
  selectedGroupId.value = undefined
}

// Sync tree-select value to form
watch(selectedGroupId, (val) => {
  if (val === '__new__') return
  form.groupId = val === '__none__' ? undefined : (val || undefined)
})

function onGroupSelect(value: string | undefined) {
  if (value === '__new__') {
    // The "New Group" entry is an action, not a selectable group: restore the
    // previous selection and open the create dialog.
    selectedGroupId.value = form.groupId
    showNewGroupDialog.value = true
  }
}

function onGroupSaved(group: ConnectionGroup) {
  form.groupId = group.id
  selectedGroupId.value = group.id
}

async function reloadK8sContexts() {
  k8sContextsLoading.value = true
  k8sContextsError.value = ''
  try {
    const src = k8sSourceMode.value === 'file' ? form.k8sConfigPath : form.k8sConfigInline
    if (!src) return
    const list = await listContexts(src, k8sSourceMode.value === 'file')
    k8sContexts.value = list
    if (!form.k8sContext) {
      const current = list.find(c => c.current)
      if (current) form.k8sContext = current.name
    }
  } catch (e: any) {
    k8sContextsError.value = String(e?.message || e)
  } finally {
    k8sContextsLoading.value = false
  }
}

async function selectKeyFile() {
  try {
    // Web mode: stage the picked key into the worker's keep/ area so the
    // path stored in the config survives beyond the current session.
    if (await isWebServerMode()) {
      const staged = await pickAndStageLocalFileInBrowser('*/*', { keep: true })
      if (staged) form.keyPath = staged.stagedPath
      return
    }
    const selected = await OpenFileDialog('~/.ssh')
    if (selected) form.keyPath = selected
  } catch (e) {
    console.error('select key file:', e)
  }
}

// Pick the local SQLite database file for a sqlite connection; the path is
// stored in the Host field.
async function selectSqliteFile() {
  try {
    if (await isWebServerMode()) {
      const staged = await pickAndStageLocalFileInBrowser('.sqlite,.sqlite3,.db,.db3', { keep: true })
      if (staged) form.host = staged.stagedPath
      return
    }
    const selected = await OpenFileDialogFiltered(t('db.sqlitePickTitle'), 'SQLite Database', '*.sqlite;*.sqlite3;*.db;*.db3')
    if (selected) form.host = selected
  } catch (e) {
    console.error('select sqlite file:', e)
  }
}

// Fill the key path with a local default private key (~/.ssh/id_ed25519,
// ~/.ssh/id_rsa, etc.). The backend resolves the home directory and returns
// only the standard keys that exist, in preference order. Repeated clicks
// cycle through them (wrapping around); if the field holds a non-default path
// the first click resets it to the preferred default.
async function useDefaultKeyPath() {
  try {
    const paths = await GetDefaultSSHKeyPaths()
    if (!paths?.length) return
    const current = form.keyPath.trim()
    const idx = paths.indexOf(current)
    form.keyPath = idx >= 0 ? paths[(idx + 1) % paths.length] : paths[0]
  } catch (e) {
    console.error('default key paths:', e)
  }
}

async function importKeyText() {
  try {
    // Web mode: read the key content in the browser instead of the Go-side
    // dialog (which errors in server mode).
    if (await isWebServerMode()) {
      const [file] = await pickBrowserFiles()
      if (file) {
        form.keyContent = await readBrowserFileAsText(file)
        keyContentRevealed.value = true
      }
      return
    }
    const content = await OpenPrivateKeyFile()
    if (content) {
      form.keyContent = content
      keyContentRevealed.value = true
    }
  } catch (e: any) {
    msg.error(backendErrorText(e))
  }
}

async function importKubeconfigText() {
  try {
    if (await isWebServerMode()) {
      const [file] = await pickBrowserFiles({ accept: '.yaml,.yml,.conf' })
      if (file) {
        form.k8sConfigInline = await readBrowserFileAsText(file)
        k8sConfigRevealed.value = true
      }
      return
    }
    const content = await OpenKubeconfigFile()
    if (content) {
      form.k8sConfigInline = content
      k8sConfigRevealed.value = true
    }
  } catch (e: any) {
    msg.error(backendErrorText(e))
  }
}

async function pickKubeconfigFile() {
  try {
    if (await isWebServerMode()) {
      const staged = await pickAndStageLocalFileInBrowser('.yaml,.yml,.conf', { keep: true })
      if (staged) form.k8sConfigPath = staged.stagedPath
      return
    }
    const selected = await OpenFileDialog('~/.kube')
    if (selected) form.k8sConfigPath = selected
  } catch (e) {
    console.error('pick kubeconfig:', e)
  }
}

watch(() => [k8sSourceMode.value, form.k8sConfigPath, form.k8sConfigInline], () => {
  if (hydrating.value) return
  form.k8sContext = ''
  k8sContexts.value = []
})

watch(() => form.type, (t) => {
  if (t === 'k8s' && (form.k8sConfigPath || form.k8sConfigInline)) {
    reloadK8sContexts()
  }
})

function onK8sNamespaceInput() {
  k8sNamespaceTouched.value = true
}

// Adopt the selected context's declared default namespace, unless the user has
// already hand-typed a value. Editing an existing connection runs under
// hydrating, where the stored namespace must win.
watch(() => form.k8sContext, (ctxName) => {
  if (hydrating.value) return
  if (k8sNamespaceTouched.value) return
  if (!ctxName) return
  const ctx = k8sContexts.value.find(c => c.name === ctxName)
  if (ctx && ctx.namespace) form.k8sNamespace = ctx.namespace
})

function generateUniqueName(name: string): string {
  if (!connectionStore.connections.some(c => c.name === name)) {
    return name
  }
  let idx = 1
  while (connectionStore.connections.some(c => c.name === `${name} (${idx})`)) {
    idx++
  }
  return `${name} (${idx})`
}

function normalizeForm(): ConnectionConfig {
  const normalized = { ...form }
  normalized.aiPrompt = advGroupAIPrompt.value ? normalized.aiPrompt?.trim() || undefined : undefined
  if (normalized.type === 'serial') {
    if (!normalized.serialPort?.trim()) throw new Error(t('serial.selectPort'))
  }
  if (!canSetSendEncoding.value || !normalized.sendEncoding) normalized.sendEncoding = undefined
  if (bbsEnabled.value) normalized.bbsMode = 'on'
  else {
    normalized.bbsKeepAlive = undefined
    if (normalized.type !== 'ssh' && normalized.type !== 'telnet') normalized.bbsMode = undefined
  }
  // Drop superseded BBS profile fields if they lingered from an import.
  delete (normalized as unknown as Record<string, unknown>).bbs
  delete (normalized as unknown as Record<string, unknown>).bbsFont
  delete (normalized as unknown as Record<string, unknown>).bbsRatio
  if (!normalized.gridCols || !normalized.gridRows || !supportsTerminalScene.value) {
    normalized.gridCols = undefined
    normalized.gridRows = undefined
  }
  if (!normalized.fontFamily || !supportsTerminalScene.value) normalized.fontFamily = undefined
  if (!normalized.symbolWidth || !supportsTerminalScene.value) normalized.symbolWidth = undefined
  if (!normalized.inputAssist || !supportsTerminalScene.value) normalized.inputAssist = undefined
  if (!normalized.shortcutMode || !supportsTerminalScene.value) normalized.shortcutMode = undefined
  if (!supportsTerminalScene.value) normalized.clearToScrollback = undefined
  normalized.customIcon = normalized.customIcon?.trim() || undefined
  if (!isIconColorKey(normalized.customIconColor)) normalized.customIconColor = undefined
  // Terminal type only applies to ssh/telnet/local; strip it elsewhere so
  // other connection JSON stays clean.
  if (normalized.type !== 'ssh' && normalized.type !== 'telnet' && normalized.type !== 'local') {
    normalized.termType = undefined
  }
  if (normalized.type !== 'ssh') normalized.sshDiscoveryEnabled = undefined
  // SSH keepalive only applies to the SSH-transport types (mosh is UDP, the
  // tunnel keeps its hops' configs); strip it elsewhere for clean JSON.
  if (!['ssh', 'sftp', 'scp', 'x11-desktop'].includes(normalized.type)) {
    normalized.sshKeepAliveEnabled = undefined
    normalized.sshKeepAliveInterval = undefined
  }
  // SSH algorithms: only SSH-like session types carry the preference.
  // Compatible mode stores nothing (backend default), secure mode stores
  // just the mode; custom mode requires all four lists filled.
  if (!isSSHAlgoType.value) {
    normalized.sshAlgorithms = undefined
  } else if (normalized.sshAlgorithms?.mode === 'compatible') {
    normalized.sshAlgorithms = undefined
  } else if (normalized.sshAlgorithms?.mode === 'secure') {
    normalized.sshAlgorithms = { mode: 'secure' }
  } else if (normalized.sshAlgorithms?.mode === 'custom') {
    const algo = normalized.sshAlgorithms
    if (!algo.keyExchanges?.length || !algo.ciphers?.length || !algo.macs?.length || !algo.hostKeys?.length) {
      throw new Error(t('conn.sshAlgoEmptyList'))
    }
  }
  if (!isSSHAlgoType.value || !canAppendOTP.value || normalized.totpMode !== 'append') {
    normalized.totpMode = undefined
    normalized.totpReuseMinutes = undefined
  }
  if (!isSSHAlgoType.value || normalized.authType === 'kerberos') {
    normalized.totpEnabled = false
    normalized.totpSecret = ''
    normalized.totpMode = undefined
    normalized.totpReuseMinutes = undefined
  } else if (normalized.totpEnabled) {
    normalized.totpSecret = normalizeTotpSecret(normalized.totpSecret)
    if (!normalized.totpSecret) {
      throw new Error(t('conn.totpSecretInvalid'))
    }
  } else if (normalized.totpMode === 'append') {
    // "Ask me" type: the code is typed at the prompt, no secret is used.
    normalized.totpSecret = ''
  }
  // Identity (密钥库) 的凭据完全由所引用的 identity 提供，连接时
  // MaterializeIdentity 会以 identity 的 password 覆盖本字段。
  // 从别的认证方式切到 identity 时，旧字段若残留 enc:v1: 密文，会被
  // 云同步原样带进仓库（同步规范化只处理 authType=="password" 的连接），
  // 导致他机显示字面量 enc:v1:xxx（issue #711）。保存时清掉以绝后患。
  // User 不清：identity 认证下它是表单里显式填写的覆盖用户名
  // （issue #959），连接时非空则覆盖密钥库的用户名，为空则回退。
  if (normalized.authType === 'identity') {
    normalized.password = ''
  }
  // Drop the retired timing option when an older connection is edited.
  delete (normalized as unknown as Record<string, unknown>).cwdHookMode
  // key 相关字段只在对应认证方式下有效；切走后清掉，避免把残留的路径/密钥
  // 文本原样带进仓库（同 #711 语义）。
  if (normalized.authType !== 'key') normalized.keyPath = ''
  if (normalized.authType !== 'keyText') normalized.keyContent = ''
  normalized.kerberosRealm = normalized.authType === 'kerberos'
    ? normalized.kerberosRealm?.trim()
    : ''
  if (normalized.type !== 'winrm') {
    normalized.winrmUseHttps = false
    normalized.winrmSkipVerify = false
    normalized.winrmAuthType = undefined
  } else if (!normalized.winrmAuthType) {
    normalized.winrmAuthType = 'ntlm'
  }
  // WinRM Kerberos authenticates from the local ticket cache; no user or
  // password is sent, so drop stale credential fields from the saved record.
  if (normalized.type === 'winrm' && normalized.authType === 'kerberos') {
    normalized.user = ''
    normalized.password = ''
  }
  normalized.postLoginExpectSteps = normalizeExpectSteps(form.postLoginExpectSteps || [])
  if (postLoginMode.value === 'script') {
    normalized.postLoginExpectSteps = []
  } else {
    normalized.postLoginScript = ''
  }
  // shellArgs only applies to local/wsl terminals; the start paths apply to
  // file-panel types (cwd = remote pane, localDir = local pane) and to
  // local/wsl terminals (cwd = working directory). Clear whichever group the
  // selected type does not use so stale values never persist (same semantics
  // as the key-field cleanup above).
  if (hasFileStartPaths.value) {
    normalized.shellArgs = ''
    if (normalized.cwd) normalized.cwd = normalized.cwd.trim()
    if (normalized.localDir) normalized.localDir = normalized.localDir.trim()
  } else if (normalized.type !== 'local' && normalized.type !== 'wsl') {
    normalized.shellArgs = ''
    normalized.cwd = ''
    normalized.localDir = ''
  } else {
    normalized.localDir = ''
  }
  // mosh options only apply to mosh connections; clear them when the
  // connection is switched to another type so stale values never persist
  // (same semantics as the shellArgs cleanup above).
  if (normalized.type !== 'mosh') {
    normalized.moshPort = ''
    normalized.moshLang = ''
  }
  // Web (embedded browser) fields only apply to the 'web' type; clear them
  // when the connection is switched to another type so stale values never
  // persist (same semantics as the mosh cleanup above). The URL itself lives
  // in the shared host field and is optional: a connection without one opens
  // a blank tab with a manual address bar. Egress reuses the shared SSH
  // tunnel field (tunnelSSHConnId).
  if (normalized.type !== 'web') {
    normalized.webInsecureTls = false
  }
  if (normalized.type !== 'vnc') {
    normalized.vncSecurity = undefined
    normalized.vncSkipVerify = false
    normalized.vncAuthType = undefined
    normalized.vncQuality = undefined
    normalized.vncCompression = undefined
    normalized.vncEncoding = undefined
    normalized.vncResizeSession = false
  }
  const redisSentinel = (normalized.type === 'redis' || normalized.type === 'valkey') && normalized.redisMode === 'sentinel'
  if (redisSentinel) {
    if (!normalized.redisSentinels?.trim()) throw new Error(t('conn.redisSentinelsRequired'))
    if (!normalized.redisMasterName?.trim()) throw new Error(t('conn.redisMasterNameRequired'))
  } else if (normalized.type !== 'local' && normalized.type !== 'wsl' && normalized.type !== 'local-file' && normalized.type !== 'wsl-file' && normalized.type !== 'serial' && normalized.type !== 'k8s' && normalized.type !== 'container' && normalized.type !== 'web' && !isSqliteDb.value && !normalized.host.trim()) {
    throw new Error(t('conn.hostRequired'))
  }
  if (isSqliteDb.value && !normalized.host.trim()) {
    throw new Error(t('db.sqlitePathRequired'))
  }
  if (normalized.type === 's3') {
    if (!normalized.user?.trim()) throw new Error('S3: Access Key is required')
    if (!normalized.password?.trim()) throw new Error('S3: Secret Key is required')
  }
  if (normalized.type === 'database' && requiresDbName(normalized.dbType) && !normalized.dbName?.trim()) {
    throw new Error(t('db.pgDbNameRequired'))
  }
  if (normalized.type === 'database' && normalized.dbType === 'oracle' && !normalized.dbName?.trim()) {
    throw new Error(t('db.serviceNameRequired'))
  }
  if (isElasticsearch.value && normalized.authType === 'apikey' && !normalized.password?.trim()) {
    throw new Error(t('conn.esApiKeyRequired'))
  }
  if (!normalized.name.trim()) {
    normalized.name = generateUniqueName(
      normalized.type === 'serial' ? (normalized.serialPort || 'Serial')
        : normalized.type === 'k8s' ? (normalized.k8sContext || 'Kubernetes')
        : normalized.type === 'container' ? (normalized.containerRuntime || 'container')
        : normalized.type === 'local-file' ? t('conn.localFiles')
        : normalized.type === 'wsl-file' ? (getShellLabel(normalized.shellPath ?? '') || 'WSL Files')
        : redisSentinel ? (normalized.redisMasterName?.trim() || 'redis')
        : normalized.type === 'web' ? webNameFromUrl(normalized.host || '') || t('conn.web')
        : normalized.host.trim()
    )
  }
  return normalized
}

// Fallback display name for a web connection: the URL's hostname (or the
// whole URL when parsing fails).
function webNameFromUrl(raw: string): string {
  try {
    const u = new URL(raw.includes('://') ? raw : `https://${raw}`)
    return u.hostname || raw
  } catch {
    return raw || 'Web'
  }
}

function cloneExpectSteps(steps: PostLoginExpectStep[]): PostLoginExpectStep[] {
  return steps.map(step => ({ ...step }))
}

function normalizeExpectSteps(steps: PostLoginExpectStep[]): PostLoginExpectStep[] {
  return steps
    .map(step => ({
      expect: step.expect.trim(),
      send: step.send,
      enter: step.enter !== false,
      timeoutSecond: step.timeoutSecond || 10
    }))
    .filter(step => step.expect || step.send)
}

function addExpectStep() {
  if (!form.postLoginExpectSteps) {
    form.postLoginExpectSteps = []
  }
  form.postLoginExpectSteps.push({
    expect: '',
    send: '',
    enter: true,
    timeoutSecond: 10
  })
}

function removeExpectStep(index: number) {
  form.postLoginExpectSteps?.splice(index, 1)
}

function validateContainer(): boolean {
  if (form.type !== 'container') return true
  if (form.containerTransport === 'ssh' && !form.containerSSHConnId) {
    msg.error(t('conn.containerSSHRefRequired'))
    return false
  }
  if (form.containerTransport === 'ssh' && !sshConnections.value.length) return false
  return true
}

function validateX11Desktop(): boolean {
  if (form.type !== 'x11-desktop') return true
  if (form.x11DesktopDesktopType === 'custom' && !form.x11DesktopCustomCmd?.trim()) {
    msg.error(t('conn.x11DesktopCustomCmdRequired'))
    return false
  }
  return true
}

async function onTest() {
  if (!validateContainer()) return
  if (!validateX11Desktop()) return
  let config: ConnectionConfig
  try {
    config = normalizeForm()
  } catch (e: any) {
    // 表单校验失败（如必填字段为空）；把错误提示出来而不是静默返回。
    msg.error(e?.message || String(e))
    return
  }
  testStatus.value = 'checking'
  try {
    const desc = await TestConnection(config)
    testStatus.value = 'success'
    msg.success(desc)
  } catch (e: any) {
    testStatus.value = 'error'
    msg.error(backendErrorText(e))
  }
}

function onSave() {
  if (!validateContainer()) return
  if (!validateX11Desktop()) return
  try {
    const config = normalizeForm()
    handled = true
    emit('save', config)
    visible.value = false
    if (!props.editConfig) {
      pendingReset = true
    }
  } catch (e: any) {
    // 表单校验失败（如必填字段为空）；提示错误并保持对话框打开。
    msg.error(e?.message || String(e))
  }
}

function onConnectOnly() {
  if (!validateContainer()) return
  if (!validateX11Desktop()) return
  try {
    const config = normalizeForm()
    handled = true
    emit('connectOnly', config)
    visible.value = false
    if (!props.editConfig) {
      pendingReset = true
    }
  } catch (e: any) {
    // 表单校验失败（如必填字段为空）；提示错误并保持对话框打开。
    msg.error(e?.message || String(e))
  }
}

function onConnect() {
  if (!validateContainer()) return
  if (!validateX11Desktop()) return
  try {
    const config = normalizeForm()
    handled = true
    emit('connect', config)
    visible.value = false
    if (!props.editConfig) {
      pendingReset = true
    }
  } catch (e: any) {
    // 表单校验失败（如必填字段为空）；提示错误并保持对话框打开。
    msg.error(e?.message || String(e))
  }
}
</script>

<style scoped>
/* Key-path field: the folder-picker and use-default buttons share one append
   slot. Element Plus styles a single append button with `margin: 0 -20px` to
   cancel the slot's padding; with two buttons that negative margin makes them
   overlap each other, so neutralise it and let the pair flow side by side. */
.key-path-actions {
  display: flex;
  align-items: center;
  height: 100%;
  margin: 0 -20px;
}
.key-path-actions :deep(.el-button) {
  margin: 0;
}
/* Thin vertical divider between the two append buttons, slightly inset so it
   reads as a separator rather than a border of either button. */
.key-path-divider {
  width: 1px;
  align-self: stretch;
  margin: 6px 0;
  background: var(--el-input-border-color);
}
/* Inline kubeconfig YAML editor (replaces the former plain textarea). */
.kubeconfig-editor {
  height: 8.75rem;
  width: 100%;
}
/* Color the connection-test status icon (rendered via el-button's `icon` prop,
   so spacing matches the native loading spinner) by result. */
.test-status-btn.test-success :deep(.el-icon) {
  color: var(--success);
}
.test-status-btn.test-error :deep(.el-icon) {
  color: var(--error);
}
/* KeyText paste area renders in a monospace font so PEM blocks stay aligned;
   the textarea only appears after the user reveals the private key. */
.key-text-area :deep(textarea) {
  font-family: var(--font-mono, ui-monospace, "JetBrains Mono", monospace);
}
.key-content-actions {
  margin-top: 0.375rem;
}
.key-content-actions .el-button + .el-button {
  margin-left: 0.5rem;
}

/* ── Layout ── */
/* Fills the dialog body (a padding-less flex container — see style.css):
   the left category rail stays fixed while only the right column scrolls. */
.conn-layout {
  display: flex;
  gap: 0;
  flex: 1;
  min-height: 0;
}

/* ── Left sidebar ── */
.conn-categories {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  width: 6.875rem;
  flex-shrink: 0;
  padding: 0.5rem 0.625rem;
  border-right: 1px solid var(--border-subtle);
  /* Scroll the category list inside the rail when the dialog is too short;
     the rail (and its divider) stays put. min-height: 0 lets the rail shrink
     below its content height as a flex item of .conn-layout. */
  min-height: 0;
  overflow-y: auto;
}

.cat-item {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.25rem;
  min-width: 3.75rem;
  padding: 0.75rem 0.25rem;
  border-radius: var(--radius-sm);
  user-select: none;
  color: var(--text-muted);
  border-left: 0.125rem solid transparent;
  transition: all 0.15s ease;
}

.cat-item:hover {
  background: var(--bg-hover);
  color: var(--text-secondary);
}

.cat-item.active {
  color: var(--accent);
  background: var(--accent-subtle);
  border-left-color: var(--accent);
}

.cat-item span {
  font-size: 0.6875rem;
  font-weight: 500;
  font-family: var(--font-ui);
  text-align: center;
  line-height: 1.2;
}

/* ── Right main content ── */
.conn-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  /* Vertical + right spacing moved here from the dialog body (which is
     padding-less so the rail divider spans header-to-footer) */
  /* Top padding kept small: the island cap above the body already provides
     the visual gap (see .el-dialog__header::before in style.css) */
  padding: 0.25rem 1.25rem 1rem 1rem;
  /* The scrolling happens here, not in the dialog body, so the left
     category rail never moves */
  overflow-y: auto;
}

/* ── Sub-type icon grid ── */
.subtype-grid {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 0.25rem;
  padding-bottom: 0.875rem;
  margin-bottom: 0.75rem;
  border-bottom: 1px solid var(--border-subtle);
}

.subtype-btn {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.1875rem;
  min-width: 3.5rem;
  height: 3.25rem;
  padding: 0.25rem 0.3125rem;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  font-family: var(--font-ui);
  font-size: 0.6875rem;
  font-weight: 500;
  transition: all 0.15s ease;
}

.subtype-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
  border-color: var(--border-default);
}

.subtype-btn.active {
  background: linear-gradient(135deg, var(--accent), var(--accent));
  color: var(--on-accent);
  border-color: var(--accent-glow);
  box-shadow: 0 0 0 1px var(--accent-glow), 0 0.125rem 0.5rem var(--accent-glow);
}

/* The SQL expand/collapse toggle is the last button of the pinned first
   row, centered together with it; the extra types form their own rows
   below. The block wrapper carries the divider so it always spans the full
   column width, whatever the expanded rows' indent is. */
.sql-types-block {
  padding-bottom: 0.875rem;
  margin-bottom: 0.75rem;
  border-bottom: 1px solid var(--border-subtle);
}

.sql-types-block .subtype-grid {
  padding-bottom: 0;
  margin-bottom: 0;
  border-bottom: none;
}

/* While expanded the pinned row is followed by the extra-types form row:
   put the divider back between the two, with the same spacing the plain
   grid's bottom divider has. */
.sql-types-block .subtype-grid:has(+ .el-form-item) {
  padding-bottom: 0.875rem;
  margin-bottom: 0.75rem;
  border-bottom: 1px solid var(--border-subtle);
}

/* Expanded extra types reuse el-form-item (same key/value styling as the
   fields below). The el-input is inline by default in form items, so force
   the stacked layout: filter on top, list under it. */
.subtype-more-item .el-form-item__content {
  display: block;
}

.subtype-more-filter {
  width: 100%;
  margin-bottom: 0.5rem;
}

.subtype-grid-more {
  justify-content: flex-start;
  max-height: 7.25rem;
  overflow-y: auto;
  padding-right: 0.25rem;
}

.subtype-more-empty {
  padding: 0.25rem 0 0.75rem;
  color: var(--text-muted);
  font-size: 0.75rem;
  text-align: left;
}

.subtype-btn span {
  text-align: center;
  line-height: 1.2;
  font-size: 0.6875rem;
  white-space: nowrap;
}

/* ── Form fields ── */
.conn-fields {
  padding-right: 0.25rem;
}

/* ── Name + group row ── */
.name-group-row {
  display: flex;
  align-items: flex-start;
  gap: 0.75rem;
  width: 100%;
}

.name-field {
  flex: 1;
  min-width: 0;
}

.name-input {
  flex: 1;
  min-width: 0;
}

.group-field {
  width: 10rem;
  flex-shrink: 0;
}

.group-select {
  width: 100%;
}

.icon-field {
  flex-shrink: 0;
}

/* Keep only the button's width in the row; the label is pulled out of flow,
   right-aligned with the button, so long labels overflow left over the
   preceding group field instead of squeezing the row. */
.tab-color-field {
  position: relative;
  flex-shrink: 0;
  padding-top: calc(0.75rem * 1.3 + 0.375rem);
}
.tab-color-field :deep(.el-form-item__label) {
  position: absolute;
  top: 0;
  right: 0;
  z-index: 2;
  margin-bottom: 0 !important;
  white-space: nowrap !important;
  pointer-events: none;
}

.tab-color-preview {
  display: block;
  inline-size: 1rem;
  block-size: 1rem;
  border-radius: calc(var(--radius-sm) - 2px);
}

.tab-color-btn:not(.has-color) .tab-color-preview {
  border: 1px dashed var(--border-subtle);
}

/* ── Custom icon button (end of the name row) ── */
.icon-edit-btn {
  display: grid;
  place-items: center;
  inline-size: var(--el-input-height);
  block-size: var(--el-input-height);
  padding: 0;
  flex-shrink: 0;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: var(--bg-surface);
  cursor: pointer;
  transition: background 0.12s ease, border-color 0.12s ease;
}
.icon-edit-btn:hover {
  background: var(--bg-hover);
  border-color: var(--border-hover);
}

/* ── Tab colour swatches ── */
.tab-color-row {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  flex-wrap: wrap;
}
.tab-color-swatch {
  width: 1.5rem;
  height: 1.5rem;
  padding: 0;
  border: 2px solid transparent;
  border-radius: var(--radius-sm);
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  transition: transform 0.12s ease, border-color 0.12s ease;
}
.tab-color-swatch:hover {
  transform: scale(1.1);
}
.tab-color-swatch.selected {
  border-color: var(--text-primary);
  box-shadow: 0 0 0 1px var(--bg-base);
}
/* Dashed empty swatch for the "no tint" option. */
.tab-color-swatch.tab-color-none {
  margin-right: 0.125rem;
  border: 1px dashed var(--border-hover);
  background: transparent;
  color: var(--text-secondary);
}
.tab-color-swatch.tab-color-none.selected {
  border-color: var(--accent);
  color: var(--accent);
}

/* ── Host + port row ── */
.host-port-row {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  width: 100%;
}

.host-field {
  flex: 1;
  min-width: 0;
}

.host-input {
  width: 100% !important;
}

/* Match the group select + tab-colour button spans in the name row above so
   the port field's left edge lines up with the group select. */
.port-field {
  width: calc(10rem + 0.75rem + var(--el-input-height));
  flex-shrink: 0;
}

.port-input {
  width: 100% !important;
}

/* Both-side controls: trim EP's default 42px wrapper padding to match the
   1.5rem decrease/increase buttons and leave the 5-digit port readable. */
.port-input :deep(.el-input__wrapper) {
  padding-left: 1.75rem !important;
  padding-right: 1.75rem !important;
}

/* ── Live TOTP code under the secret field (issue #1583) ── */
.totp-current {
  width: 100%;
  margin-top: 0.5rem;
  padding: 0.625rem 0.75rem;
  border: 1px solid var(--border-subtle);
  border-radius: 0.375rem;
  background: var(--bg-elevated);
}

.totp-current-label {
  color: var(--text-muted);
  font-size: 0.75rem;
  margin-bottom: 0.125rem;
}

/* Hint that follows a switch on the same line: occupy the remaining width
   and wrap internally instead of dropping to the next flex line. */
.hint-after-switch {
  flex: 1;
  min-width: 0;
  margin-left: 0.75rem;
}

/* ── RDP custom resolution inputs ── */
.rdp-custom-resolution {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  width: 100%;
}

.rdp-custom-resolution .el-input-number {
  flex: 1;
}

.rdp-custom-resolution-x {
  color: var(--text-muted);
}

/* ── Advanced toggle ── */
.advanced-toggle {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.625rem 0 0.5rem;
  margin-bottom: 0.25rem;
  user-select: none;
  cursor: pointer;
  color: var(--text-secondary);
  font-size: 0.8125rem;
  font-weight: 500;
  transition: color 0.15s;
}

.advanced-toggle:hover {
  color: var(--accent);
}

.advanced-arrow {
  transition: transform 0.2s;
  display: inline-flex;
  align-items: center;
}

.advanced-arrow.expanded {
  transform: rotate(90deg);
}

/* ── Advanced groups ── */
.adv-group-title {
  margin: 0 0 0.375rem;
  color: var(--text-muted);
  font-size: 0.75rem;
  font-weight: 600;
  user-select: none;
}

.adv-grid {
  display: grid;
  grid-template-columns: 1fr;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  padding: 0.625rem 0.875rem 0;
  margin-bottom: 0.75rem;
}

.adv-tabs {
  margin-bottom: 0.75rem;
}

.adv-tab-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 0.125rem;
  border-bottom: 1px solid var(--border-subtle);
  margin-bottom: 0.625rem;
}

.adv-tab {
  appearance: none;
  background: none;
  border: none;
  border-bottom: 2px solid transparent;
  padding: 0.375rem 0.75rem;
  margin-bottom: -1px;
  font: inherit;
  font-size: 0.8125rem;
  color: var(--text-secondary);
  cursor: pointer;
}

.adv-tab:hover {
  color: var(--text-primary);
}

.adv-tab.active {
  color: var(--accent);
  border-bottom-color: var(--accent);
  font-weight: 500;
}

/* ── Post-login config ── */
.post-login-config {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  width: 100%;
}

.expect-steps {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.expect-table {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  overflow: hidden;
}

.expect-row {
  display: grid;
  grid-template-columns: 1.625rem minmax(5rem, 1fr) minmax(5.625rem, 1fr) 4rem 2.5rem 1.875rem;
  align-items: stretch;
}

.expect-row:not(:last-child) {
  border-bottom: 1px solid var(--border-subtle);
}

.expect-row > * {
  display: flex;
  align-items: center;
  justify-content: center;
  min-width: 0;
}

.expect-row > *:not(:last-child) {
  border-right: 1px solid var(--border-subtle);
}

.expect-head {
  background: var(--bg-elevated);
  font-size: 0.75rem;
  line-height: 1.2;
  color: var(--text-secondary);
}

.expect-head > span {
  padding: 0.1875rem 0.25rem;
}

.expect-row :deep(.el-input__wrapper),
.expect-row :deep(.el-input-number .el-input__wrapper) {
  box-shadow: none;
  border-radius: 0;
}

.expect-input,
.send-input,
.timeout-input {
  width: 100%;
}

.timeout-input :deep(.el-input__inner) {
  text-align: center;
}

.step-index {
  color: var(--text-muted);
  font-size: 0.75rem;
}

.remove-step-btn {
  min-width: 0;
}

.add-step-btn {
  align-self: flex-start;
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
}

.expect-help {
  color: var(--text-muted);
  font-size: 0.75rem;
  line-height: 1.4;
}

/* Long-hint scene options take a full row instead of sharing three columns. */
.scene-option-wide {
  grid-template-columns: 1fr;
}

.scene-preset-select {
  width: 100%;
}

.auth-type-row {
  display: flex;
  align-items: flex-start;
  gap: 0.75rem;
}

.auth-type-row .auth-type-item {
  flex: 1;
  min-width: 0;
}

/* Same as the tab-color field: keep only the control's width in the row;
   the label is pulled out of flow, right-aligned with the switch, and long
   text overflows left over the preceding auth-type field. */
.auth-type-row .totp-toggle-item {
  position: relative;
  flex-shrink: 0;
  padding-top: calc(0.75rem * 1.3 + 0.375rem);
}
.auth-type-row .totp-toggle-item :deep(.el-form-item__label) {
  position: absolute;
  top: 0;
  right: 0;
  z-index: 2;
  margin-bottom: 0 !important;
  white-space: nowrap !important;
  pointer-events: none;
}

.otp-inherit-hint {
  margin: -0.25rem 0 0.5rem;
}
</style>
