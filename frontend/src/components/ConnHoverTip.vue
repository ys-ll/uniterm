<template>
  <!-- Teleported to <body>: the hover tooltip can't be scoped to a view.
       pointer-events:none keeps it from stealing the hover it reports. -->
  <Teleport to="body">
    <div v-if="tipVisible && tipConn" :ref="setConnHoverTipEl" class="conn-hover-tip" :style="tipStyle">
      <div class="tip-name">{{ tipConn.name }}</div>
      <div v-if="tipType" class="tip-line"><span class="tip-label">{{ t('conn.type') }}</span><span class="tip-value">{{ tipType }}</span></div>
      <div v-if="tipHost" class="tip-line"><span class="tip-label">{{ t('conn.host') }}</span><span class="tip-value">{{ tipHost }}</span></div>
      <div v-if="tipPort" class="tip-line"><span class="tip-label">{{ t('conn.port') }}</span><span class="tip-value">{{ tipPort }}</span></div>
      <div v-if="tipUser" class="tip-line"><span class="tip-label">{{ t('conn.user') }}</span><span class="tip-value">{{ tipUser }}</span></div>
      <div v-if="tipConn.remark" class="tip-line"><span class="tip-label">{{ t('conn.remark') }}</span><span class="tip-value">{{ tipConn.remark }}</span></div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { useConnHoverTip, setConnHoverTipEl } from '../composables/useConnHoverTip'
import { useI18n } from '../i18n'

const { t } = useI18n()
const { tipConn, tipVisible, tipStyle, tipType, tipHost, tipPort, tipUser } = useConnHoverTip()
</script>

<!-- Teleported markup + a global class, so the styles stay unscoped. -->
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
  backdrop-filter: blur(0.5rem);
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
