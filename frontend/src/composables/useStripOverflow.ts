import { nextTick, onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'

/** Label display level for a strip, after the fit checks. */
export type StripLabelMode = 'all' | 'active' | 'none'

export interface StripOverflowOptions {
  /** Currently active view of this dock (drives the 'active' label level). */
  getActive: () => string | null | undefined
  /** Label level the user asked for — the CEILING for the fit degradation:
   *  'none' never shows labels; 'active' may degrade to 'none'; 'all' may
   *  degrade to 'active' then 'none'. */
  preferredLabelMode: () => StripLabelMode
  /** Translated label text of a tab (probe measurement). */
  labelFor: (key: string) => string
  /** Hidden probe container rendering one [data-probe-tab] span per tab. */
  probeEl: Ref<HTMLElement | null>
  /** Icon-only tab width fallback (1.625rem = 26px). */
  iconFallback?: number
  /** Chrome around the label text: padding + icon + gap (px). */
  labelExtra?: number
}

/**
 * Tab-strip overflow policy, shared by the three docks via the Sidebar shell:
 *
 * ① Labels degrade level by level while the strip overflows:
 *    show ALL tab names → show only the ACTIVE tab's name → show no names.
 *    The user's tab-names preference is the ceiling (never upgrades beyond
 *    it); names always stay in the tooltips.
 * ② Icon-only tabs that still don't fit fold into the "..." menu
 *    (the strip's "..." menu). Tabs keep their min size
 *    (flex-shrink: 0) — they never squeeze.
 * ③ The ACTIVE tab is always kept on the strip, taking the last visible
 *    slot (so a tab picked from the "..." menu shows up right away). Which
 *    tab it displaces is re-derived on every fit change (resize, tab set,
 *    label level) — the adjustment is display-only and never stale; the
 *    persisted panelOrder is untouched, so drag-reorder keeps working.
 *
 * Display order follows the persisted tab order (the active tab is NOT
 * moved). Tab widths are measured from the live DOM when rendered and
 * cached; label text widths come from a hidden probe so the label-fit
 * checks (rule ①) work before any label is rendered.
 */
export function useStripOverflow(
  headerEl: Ref<HTMLElement | null>,
  actionsEl: Ref<HTMLElement | null>,
  tabKeys: Ref<string[]>,
  opts: StripOverflowOptions,
) {
  // Start with every tab rendered; the first recompute after mount applies
  // the rules above.
  const visibleKeys = ref<string[]>([...tabKeys.value])
  const overflowKeys = ref<string[]>([])
  // Rule ① result: the label level this strip is currently rendering at.
  const labelMode = ref<StripLabelMode>('all')

  const iconCache = new Map<string, number>()
  let ro: ResizeObserver | null = null

  const iconFallback = () => opts.iconFallback ?? 26

  // Icon-only widths from the live DOM (labeled renders can't measure the
  // bare button, so those are simply not recorded).
  function measureVisibleTabs() {
    const header = headerEl.value
    if (!header) return
    header.querySelectorAll<HTMLElement>('[data-strip-tab]').forEach((el) => {
      const key = el.dataset.stripTab
      if (key && el.offsetWidth > 0 && !el.querySelector('.dock-tab-label')) {
        iconCache.set(key, el.offsetWidth)
      }
    })
  }

  // Label text width from the hidden probe (same font/styles as .dock-tab-label).
  function probeTextWidth(key: string): number {
    const probe = opts.probeEl.value
    const el = probe?.querySelector<HTMLElement>(`[data-probe-tab="${key}"]`)
    return el?.offsetWidth ?? 0
  }

  function tabWidth(key: string, labeled: boolean): number {
    const base = iconCache.get(key) ?? iconFallback()
    if (!labeled) return base
    return base + (opts.labelExtra ?? 34) + probeTextWidth(key)
  }

  function recompute() {
    const header = headerEl.value
    if (!header) return
    measureVisibleTabs()
    const gap = parseFloat(getComputedStyle(header).columnGap) || 0
    // 2px slack so fractional widths never spill past the panel edge
    const avail = header.clientWidth - (actionsEl.value?.offsetWidth ?? 0) - 2

    const order = tabKeys.value
    const active = opts.getActive()
    const keysFor = (mode: StripLabelMode): Set<string> => {
      if (mode === 'all') return new Set(order)
      if (mode === 'active' && active) return new Set([active])
      return new Set<string>()
    }
    const totalWidth = (mode: StripLabelMode) => {
      const labeled = keysFor(mode)
      return order.reduce(
        (sum, k, i) => sum + tabWidth(k, labeled.has(k)) + (i > 0 ? gap : 0), 0)
    }

    // Rule ①: degrade level by level while it doesn't fit.
    let mode = opts.preferredLabelMode()
    if (mode === 'all' && totalWidth('all') > avail) mode = 'active'
    if (mode === 'active' && totalWidth('active') > avail) mode = 'none'
    if (mode !== labelMode.value) {
      labelMode.value = mode
      // Widths change with the level — re-split after the DOM settles.
      nextTick(recompute)
    }

    // Rule ②: fit the longest prefix of the persisted order; the tail folds
    // into the "..." menu.
    const labeled = keysFor(mode)
    const visible: string[] = []
    let used = 0
    for (const key of order) {
      const w = tabWidth(key, labeled.has(key))
      const cost = visible.length > 0 ? gap + w : w
      if (visible.length > 0 && used + cost > avail) continue
      visible.push(key)
      used += cost
    }
    // Rule ③: the ACTIVE tab is always on the strip, taking the last
    // visible slot — and WHICH tab it replaces is re-derived on every fit
    // change (resize, tab set, label level), so the swap never goes stale.
    // Purely a display adjustment; the persisted panelOrder is untouched.
    if (active && order.includes(active) && !visible.includes(active)) {
      if (visible.length > 0) {
        const dropped = visible.pop()!
        used -= tabWidth(dropped, labeled.has(dropped)) + gap
      }
      visible.push(active)
    }
    // Assign only on real change: recompute runs several times per click
    // (watch passes + ResizeObserver on the width change the label flip
    // causes) and each new-array assignment re-patches the tab v-for.
    if (!sameList(visible, visibleKeys.value)) visibleKeys.value = visible
    const overflow = order.filter(k => !visible.includes(k))
    if (!sameList(overflow, overflowKeys.value)) overflowKeys.value = overflow
  }

  function sameList(a: string[], b: string[]): boolean {
    return a.length === b.length && a.every((v, i) => v === b[i])
  }

  onMounted(() => {
    recompute()
    // Second pass after the first paint: fonts and label pills settle widths.
    nextTick(recompute)
    document.fonts?.ready.then(recompute).catch(() => {})
    ro = new ResizeObserver(() => recompute())
    if (headerEl.value) ro.observe(headerEl.value)
  })

  // Tab set changed (view moved / hidden) or a fit input changed (label
  // preference, active tab): re-split after render, twice, so newly rendered
  // tabs replace their fallback widths with real ones.
  watch([tabKeys, () => opts.getActive(), () => opts.preferredLabelMode()], async () => {
    await nextTick()
    recompute()
    await nextTick()
    recompute()
  })

  onBeforeUnmount(() => ro?.disconnect())

  return { visibleKeys, overflowKeys, labelMode, recompute }
}
