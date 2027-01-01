<script setup>
  import { useElementSize } from '@vueuse/core'
  import { computed, ref, useTemplateRef } from 'vue'
  import { DownloadService, checkAllProgress, checkingAll, checkingIds, queuedJobs, runningJobs, subscriptions } from '@/entities/downloads/model/useDownloads'

  const FILTERS = {
    all: 'All',
    missing: 'With videos to download',
    localOnly: 'With local-only videos',
    problems: 'Needs attention',
    auto: 'Auto download on'
  }

  // Count columns: the value comes from the last check; null means not known
  // (checks made before 2.4.0 have no local counts, a failed check no remote ones).
  const COLUMNS = [
    { key: 'local', label: 'Disk', title: 'Videos in the playlist folder on disk' },
    { key: 'total', label: 'YouTube', title: 'Videos in the playlist on YouTube' },
    { key: 'unavailable', label: 'Unavail.', title: 'Private or deleted videos in the playlist on YouTube' },
    { key: 'missing', label: 'To get', title: 'Available on YouTube and not downloaded yet' },
    { key: 'localOnly', label: 'Local only', title: 'On disk, but unavailable on YouTube or no longer in the playlist (all of them when the playlist is not accessible)' }
  ]

  const filter = ref('all')
  const text = ref('')
  const sortKey = ref('')
  const sortDesc = ref(true)
  const confirmRemove = ref('')
  const actionError = ref('')
  let confirmTimer = null

  // The toolbar is pinned under the page header and the table header right
  // below it: its height (it wraps, an error line comes and goes) is the
  // table header's offset.
  const toolbar = useTemplateRef('toolbar')
  const { height: toolbarHeight } = useElementSize(toolbar)

  const runningIds = computed(() => new Set(runningJobs.value.map(j => j.playlistId)))
  const queuedIds = computed(() => new Set(queuedJobs.value.map(j => j.playlistId)))

  const folderName = path => path.split(/[\\/]/).filter(Boolean).pop() || path

  const relativeTime = iso => {
    if (!iso) return ''
    const minutes = Math.round((Date.now() - new Date(iso).getTime()) / 60000)
    if (minutes < 1) return 'just now'
    if (minutes < 60) return `${minutes} min ago`
    const hours = Math.round(minutes / 60)
    if (hours < 48) return `${hours} h ago`
    return `${Math.round(hours / 24)} days ago`
  }

  /** @returns {number | null} */
  const count = (sub, key) => {
    const c = sub.lastCheck
    if (!c) return null
    if (key === 'local' || key === 'localOnly') return c[key] ?? null
    return c.error ? null : c[key]
  }

  const countClass = (key, value) => {
    if (value === null) return 'text-gray-600'
    if (value === 0) return 'text-gray-600'
    if (key === 'missing') return 'text-sky-300 font-semibold'
    if (key === 'unavailable' || key === 'localOnly') return 'text-amber-400'
    return 'text-gray-200'
  }

  // One status per row, the most important first.
  const status = sub => {
    const id = sub.playlistId
    const c = sub.lastCheck
    if (checkingIds.value.has(id)) return { kind: 'busy', icon: 'bi-arrow-repeat', text: 'Checking…' }
    if (runningIds.value.has(id)) return { kind: 'busy', icon: 'bi-cloud-arrow-down', text: 'Downloading' }
    if (queuedIds.value.has(id)) return { kind: 'busy', icon: 'bi-hourglass-split', text: 'Queued' }
    if (!c) return { kind: 'muted', icon: 'bi-dash-circle', text: 'Not checked yet' }
    if (c.error) {
      // YouTube says "does not exist" for a deleted playlist and for one private to another account.
      if (c.gone || /does not exist/i.test(c.error)) {
        return {
          kind: 'error',
          icon: 'bi-eye-slash',
          text: 'Not accessible',
          detail: 'Deleted, or private to an account other than the one in the cookies'
        }
      }
      return { kind: 'error', icon: 'bi-x-octagon', text: 'Check failed', detail: c.error }
    }
    if (c.folderMismatch) {
      return {
        kind: 'warn',
        icon: 'bi-folder-x',
        text: 'Folder conflict',
        detail: `yt-dlp would download into "${folderName(c.targetDir)}" instead of "${folderName(c.existingDir)}". ${c.renameError || ''}`
      }
    }
    if (c.missing > 0) return { kind: sub.auto ? 'info' : 'muted', icon: 'bi-cloud-download', text: 'Not complete' }
    return { kind: 'ok', icon: 'bi-check-circle', text: 'Up to date' }
  }

  const statusClass = {
    busy: 'text-blue-400',
    muted: 'text-gray-400',
    error: 'text-red-400',
    warn: 'text-amber-400',
    info: 'text-sky-300',
    ok: 'text-green-500'
  }

  const needsAttention = sub => {
    const c = sub.lastCheck
    return !!c && (!!c.error || c.folderMismatch)
  }

  const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })
  const titleOf = sub => sub.title || sub.playlistId
  const byTitle = (a, b) => collator.compare(titleOf(a), titleOf(b))
  const byFolder = (a, b) => collator.compare(a.parentDir, b.parentDir)
  // The order with no sort chosen, and the tie-breaker of the other sorts.
  const byName = (a, b) => byFolder(a, b) || byTitle(a, b)

  // Text sorts: the comparator and its tie-breaker.
  const TEXT_SORTS = {
    title: [byTitle, byFolder],
    folder: [byFolder, byTitle]
  }

  // The text filter (`q` in lower case): the title and the folder match by substring. A playlist ID (or the URL that
  // is the ID of a channel tab) matches only whole, as when pasted, and so does a URL of the playlist: its page, or a
  // video watched inside it (list=): a few letters would match random IDs ("go" is in many of them).
  const withoutSlash = s => s.replace(/\/+$/, '')
  const listParam = q => {
    try {
      return new URL(q).searchParams.get('list')
    } catch {
      return null
    }
  }
  const matchesText = (sub, q) => {
    if ([sub.title, sub.parentDir].some(v => (v || '').toLowerCase().includes(q))) return true
    const id = sub.playlistId.toLowerCase()
    const query = withoutSlash(q)
    return query === withoutSlash(id) || query === withoutSlash((sub.url || '').toLowerCase()) || listParam(q) === id
  }

  const sortValue = (sub, key) => (key === 'checked' ? (sub.lastCheck ? Date.parse(sub.lastCheck.at) : null) : count(sub, key))

  const rows = computed(() => {
    const q = text.value.trim().toLowerCase()
    const list = subscriptions.value.filter(sub => {
      const c = sub.lastCheck
      if (filter.value === 'missing' && !(c && c.missing > 0)) return false
      if (filter.value === 'localOnly' && !(count(sub, 'localOnly') > 0)) return false
      if (filter.value === 'problems' && !needsAttention(sub)) return false
      if (filter.value === 'auto' && !sub.auto) return false
      return !q || matchesText(sub, q)
    })
    const key = sortKey.value
    return list.slice().sort((a, b) => {
      if (!key) return byName(a, b)
      const text = TEXT_SORTS[key]
      if (text) return (sortDesc.value ? -text[0](a, b) : text[0](a, b)) || text[1](a, b)
      const va = sortValue(a, key)
      const vb = sortValue(b, key)
      // Unknown values go last in both directions.
      if (va === null || vb === null) return va === vb ? byName(a, b) : va === null ? 1 : -1
      return (sortDesc.value ? vb - va : va - vb) || byName(a, b)
    })
  })

  // Click: sort by the column (numbers and dates largest first, text A to Z);
  // again: the other way; a third time: back to the default order.
  const sortBy = key => {
    const firstDesc = !TEXT_SORTS[key]
    if (sortKey.value !== key) {
      sortKey.value = key
      sortDesc.value = firstDesc
    } else if (sortDesc.value === firstDesc) {
      sortDesc.value = !firstDesc
    } else {
      sortKey.value = ''
    }
  }

  const sortIcon = key => (sortKey.value !== key ? '' : sortDesc.value ? 'bi-caret-down-fill' : 'bi-caret-up-fill')

  /** @returns {'ascending' | 'descending' | undefined} */
  const ariaSort = (...keys) => (keys.includes(sortKey.value) ? (sortDesc.value ? 'descending' : 'ascending') : undefined)

  const counts = computed(() => ({
    all: subscriptions.value.length,
    missing: subscriptions.value.filter(s => s.lastCheck?.missing > 0).length,
    localOnly: subscriptions.value.filter(s => count(s, 'localOnly') > 0).length,
    problems: subscriptions.value.filter(needsAttention).length,
    auto: subscriptions.value.filter(s => s.auto).length
  }))

  const run = async (what, fn) => {
    actionError.value = ''
    try {
      await fn()
    } catch (err) {
      actionError.value = `${what}: ${(err && err.message) || err}`
    }
  }

  const check = sub => run('Check', () => DownloadService.CheckPlaylist(sub.playlistId))
  const download = sub => run('Download', () => DownloadService.Download(sub.playlistId))
  const setAuto = (sub, auto) => run('Auto download', () => DownloadService.SetAuto(sub.playlistId, auto))
  const checkAll = () => run('Check all', () => DownloadService.CheckAll())

  const remove = sub => {
    if (confirmRemove.value !== sub.playlistId) {
      confirmRemove.value = sub.playlistId
      clearTimeout(confirmTimer)
      confirmTimer = setTimeout(() => (confirmRemove.value = ''), 4000)
      return
    }
    confirmRemove.value = ''
    run('Remove', () => DownloadService.RemoveSubscription(sub.playlistId))
  }

  const canDownload = sub =>
    sub.lastCheck?.missing > 0 && !sub.lastCheck.folderMismatch && !runningIds.value.has(sub.playlistId) && !queuedIds.value.has(sub.playlistId)
</script>

<template>
  <!-- overflow: clip rounds the pinned backgrounds at the corners and, unlike auto, creates no scroll container:
       the sticky toolbar and table header follow the page. -->
  <section
    class="@container rounded-xl bg-gray-900/60 border border-gray-800 overflow-clip pb-5"
    :style="{ '--toolbar-height': `${toolbarHeight}px` }">
    <div
      ref="toolbar"
      class="toolbar sticky z-20">
      <div class="pinned px-5 pt-5 pb-4">
        <div class="flex flex-wrap items-center gap-3">
          <h2 class="text-lg font-semibold text-white flex items-center gap-2 mr-auto">
            <i class="bi bi-collection-play text-blue-500" />
            Subscriptions
          </h2>
          <input
            v-model="text"
            type="search"
            placeholder="Filter…"
            title="Part of a title or folder, or a whole playlist ID or URL"
            class="w-48 px-3 py-1.5 text-sm text-white bg-gray-800 border border-gray-700 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500 placeholder-gray-500" />
          <select
            v-model="filter"
            class="bg-gray-800 text-white text-sm px-3 py-1.5 border border-gray-700 rounded-lg focus:ring-2 focus:ring-blue-500 outline-none">
            <option
              v-for="(label, key) in FILTERS"
              :key="key"
              :value="key">
              {{ label }} ({{ counts[key] }})
            </option>
          </select>
          <button
            type="button"
            :disabled="checkingAll"
            class="px-3 py-1.5 text-sm rounded-lg bg-blue-600 text-white hover:bg-blue-500 disabled:opacity-60 disabled:cursor-not-allowed cursor-pointer"
            title="Check every playlist on YouTube, one after another"
            @click="checkAll">
            <i
              class="bi bi-arrow-repeat inline-block mr-1"
              :class="{ 'animate-spin': checkingAll }" />
            <template v-if="checkingAll && checkAllProgress.total">Checking {{ checkAllProgress.done }} / {{ checkAllProgress.total }}</template>
            <template v-else>Check all</template>
          </button>
        </div>

        <!-- In the pinned part: a failed action on a row far down the list is still in view. -->
        <p
          v-if="actionError"
          class="mt-3 text-sm text-red-400 break-words">
          {{ actionError }}
        </p>
      </div>
    </div>

    <p
      v-if="subscriptions.length === 0"
      class="px-5 text-gray-500 text-sm">
      No subscriptions yet: add a playlist or import the current library.
    </p>
    <p
      v-else-if="rows.length === 0"
      class="px-5 text-gray-500 text-sm">
      No playlists match.
    </p>

    <div
      v-else
      class="table-scroll">
      <table class="w-full text-sm table-fixed">
        <colgroup>
          <col />
          <col class="w-[4.5rem]" />
          <col
            v-for="col in COLUMNS"
            :key="col.key"
            class="w-[3.75rem]" />
          <col class="w-40" />
          <col class="w-11" />
          <col class="w-[6.75rem]" />
        </colgroup>
        <thead class="table-head text-left text-[11px] leading-tight uppercase text-gray-500 align-bottom">
          <tr>
            <th
              scope="col"
              class="py-2 pl-5 pr-3"
              :aria-sort="ariaSort('title', 'folder')">
              <button
                type="button"
                class="sort-button cursor-pointer select-none rounded-sm hover:text-gray-300 focus-visible:outline-2 focus-visible:outline-blue-500"
                title="Sort by title; click again to reverse, a third time for the default order (folder, then title)"
                @click="sortBy('title')">
                Title
                <i
                  class="bi"
                  :class="sortIcon('title')"
                  aria-hidden="true" />
              </button>
              <span
                class="mx-1 text-gray-600"
                aria-hidden="true">
                /
              </span>
              <button
                type="button"
                class="sort-button cursor-pointer select-none rounded-sm hover:text-gray-300 focus-visible:outline-2 focus-visible:outline-blue-500"
                title="Sort by folder; click again to reverse, a third time for the default order (folder, then title)"
                @click="sortBy('folder')">
                Folder
                <i
                  class="bi"
                  :class="sortIcon('folder')"
                  aria-hidden="true" />
              </button>
            </th>
            <th
              scope="col"
              class="py-2 pr-2"
              :aria-sort="ariaSort('checked')">
              <button
                type="button"
                class="sort-button cursor-pointer select-none rounded-sm hover:text-gray-300 focus-visible:outline-2 focus-visible:outline-blue-500"
                title="When the playlist was last checked; click to sort"
                @click="sortBy('checked')">
                Checked
                <i
                  class="bi"
                  :class="sortIcon('checked')"
                  aria-hidden="true" />
              </button>
            </th>
            <th
              v-for="col in COLUMNS"
              :key="col.key"
              scope="col"
              class="py-2 pr-2 text-right"
              :aria-sort="ariaSort(col.key)">
              <button
                type="button"
                class="sort-button cursor-pointer select-none rounded-sm hover:text-gray-300 focus-visible:outline-2 focus-visible:outline-blue-500"
                :title="`${col.title}; click to sort`"
                @click="sortBy(col.key)">
                <i
                  class="bi"
                  :class="sortIcon(col.key)"
                  aria-hidden="true" />
                {{ col.label }}
              </button>
            </th>
            <th
              scope="col"
              class="py-2 pl-2 pr-2">
              Status
            </th>
            <th
              scope="col"
              class="py-2 pr-1 text-center"
              title="Download new videos automatically after a check">
              Auto
            </th>
            <th
              scope="col"
              class="py-2 pr-5">
              <span class="sr-only">Actions</span>
            </th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-800">
          <tr
            v-for="sub in rows"
            :key="sub.playlistId"
            class="align-top hover:bg-white/[0.02]">
            <td class="py-2 pl-5 pr-3 min-w-0">
              <a
                :href="sub.url"
                target="_blank"
                rel="noopener"
                class="block truncate text-gray-100 hover:text-blue-400"
                :title="sub.url">
                {{ sub.title || sub.playlistId }}
              </a>
              <!-- rtl truncates from the start: the end of a path is the part that tells folders apart -->
              <div
                class="path truncate text-xs text-gray-500 font-mono"
                :title="sub.parentDir">
                <bdi>{{ sub.parentDir }}</bdi>
              </div>
            </td>
            <td
              class="py-2 pr-2 text-gray-400 text-xs leading-5"
              :title="sub.lastCheck ? new Date(sub.lastCheck.at).toLocaleString() : ''">
              {{ relativeTime(sub.lastCheck?.at) || '—' }}
            </td>
            <td
              v-for="col in COLUMNS"
              :key="col.key"
              class="py-2 pr-2 text-right tabular-nums"
              :class="countClass(col.key, count(sub, col.key))"
              :title="col.title">
              {{ count(sub, col.key) ?? '—' }}
              <div
                v-if="col.key === 'unavailable' && sub.lastCheck?.upcoming && !sub.lastCheck.error"
                class="text-xs text-gray-500"
                title="Premieres and streams that have not started">
                +{{ sub.lastCheck.upcoming }} soon
              </div>
              <div
                v-if="col.key === 'local' && sub.deleted"
                class="text-xs text-gray-500"
                :title="`${sub.deleted} deleted in the app: yt-dlp skips them; the playlist page lists them`">
                <i class="bi bi-cloud-slash" />
                {{ sub.deleted }}
              </div>
            </td>
            <td class="py-2 pl-2 pr-2 min-w-0">
              <div
                :class="statusClass[status(sub).kind]"
                :title="status(sub).detail || ''"
                class="flex items-center gap-1.5">
                <i
                  class="bi"
                  :class="[status(sub).icon, { 'animate-spin': status(sub).text === 'Checking…' }]" />
                <span class="truncate">{{ status(sub).text }}</span>
              </div>
              <div
                v-if="status(sub).detail"
                class="text-xs text-gray-500 truncate"
                :title="status(sub).detail">
                {{ status(sub).detail }}
              </div>
              <div
                v-if="sub.lastCheck?.renamedFrom"
                class="text-xs text-gray-500 truncate"
                :title="`${sub.lastCheck.renamedFrom} → ${sub.lastCheck.existingDir}`">
                Folder renamed from "{{ folderName(sub.lastCheck.renamedFrom) }}"
              </div>
            </td>
            <td class="py-2 pr-1 text-center">
              <input
                type="checkbox"
                class="size-4 accent-blue-600 cursor-pointer"
                :checked="sub.auto"
                :title="sub.auto ? 'New videos download after every check' : 'Off: checks only report; download with the Download button'"
                @change="setAuto(sub, $event.target.checked)" />
            </td>
            <td class="py-2 pr-5 text-right whitespace-nowrap">
              <button
                type="button"
                class="px-1.5 py-1 text-gray-300 hover:text-white cursor-pointer disabled:opacity-30 disabled:cursor-not-allowed"
                title="Check now"
                :disabled="checkingIds.has(sub.playlistId)"
                @click="check(sub)">
                <i class="bi bi-arrow-repeat" />
              </button>
              <button
                type="button"
                class="px-1.5 py-1 text-gray-300 hover:text-white cursor-pointer disabled:opacity-30 disabled:cursor-not-allowed"
                title="Download the missing videos now"
                :disabled="!canDownload(sub)"
                @click="download(sub)">
                <i class="bi bi-download" />
              </button>
              <button
                type="button"
                class="px-1.5 py-1 cursor-pointer"
                :class="confirmRemove === sub.playlistId ? 'text-red-400' : 'text-gray-400 hover:text-red-400'"
                :title="confirmRemove === sub.playlistId ? 'Click again to unsubscribe (files stay)' : 'Unsubscribe (files stay)'"
                @click="remove(sub)">
                <i :class="confirmRemove === sub.playlistId ? 'bi bi-trash-fill' : 'bi bi-trash'" />
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<style scoped>
  .path {
    direction: rtl;
    text-align: left;
  }

  /* The toolbar pins under the page header (--page-header-height comes from the page), the table header under
     the toolbar. Each overlaps the one above by 1px: fractional heights at 125 % scaling leave no hairline gap. */
  .toolbar {
    top: calc(var(--page-header-height, 0px) - 1px);
    container: subs-toolbar / scroll-state;
  }

  .table-head {
    container: subs-head / scroll-state;
  }

  /* The columns need 48.5rem. In a narrower card (a window smaller than the default one) the table scrolls
     sideways in its own container instead of squeezing the titles away; that container would hold the sticky
     table header in place of the page, so the header is pinned only when the table fits. */
  .table-scroll {
    overflow-x: auto;
  }

  .table-scroll > table {
    min-width: 48.5rem;
  }

  @container (width >= 48.5rem) {
    .table-scroll {
      overflow-x: visible;
    }

    .table-head {
      position: sticky;
      z-index: 10;
      top: calc(var(--page-header-height, 0px) - 2px + var(--toolbar-height, 0px));
    }
  }

  .sort-button {
    text-transform: inherit;
    text-align: inherit;
  }

  /* A background only while pinned: at rest the card looks as before, pinned it hides the rows passing under.
     Nearly opaque: the blur is a bonus, CDP screenshots of the WebView2 window show the backdrop unblurred. */
  .pinned,
  .table-head th {
    --pinned-background: rgb(17 24 39 / 0.95);
    transition: background-color 0.15s;
  }

  @container subs-toolbar scroll-state(stuck: top) {
    .pinned {
      background-color: var(--pinned-background);
      backdrop-filter: blur(12px);
    }
  }

  @container subs-head scroll-state(stuck: top) {
    th {
      background-color: var(--pinned-background);
      backdrop-filter: blur(12px);
      box-shadow: inset 0 -1px 0 rgb(55 65 81);
    }
  }

  /* Without scroll-state queries the pinned parts keep the background all the time. */
  @supports not (container-type: scroll-state) {
    .pinned,
    .table-head th {
      background-color: var(--pinned-background);
      backdrop-filter: blur(12px);
    }
  }
</style>
