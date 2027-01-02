<template>
  <WindowControls
    :variant="platform === 'darwin' ? 'mac' : 'win'"
    :is-maximised="isMaximised"
    @minimise="Window.Minimise()"
    @maximise="toggleMaximise(platform)"
    @close="QuitApp()"
  />
</template>

<script setup lang="ts">
import { Window } from '@wailsio/runtime'
import { QuitApp } from '../../bindings/github.com/ys-ll/uniterm/app'
import { useWindowMaximised } from '../composables/useWindowMaximised'
import type { UiPlatform } from '../utils/platform'
import WindowControls from './WindowControls.vue'

defineProps<{ platform: UiPlatform }>()
const { isMaximised, toggleMaximise } = useWindowMaximised()
</script>
