<script setup>
  import { computed, ref } from 'vue'
  import {
    DownloadService,
    checkAllProgress,
    checkingAll,
    checkingIds,
    queuedJobs,
    runningJobs,
    subscriptions
  } from '@/entities/downloads/model/useDownloads'

  const FILTERS = {
    all: 'All',
    missing: 'With missing videos',
    problems: 'Needs attention',
    auto: 'Auto download on'
  }

  const filter = ref('all')
  const text = ref('')
  const confirmRemove = ref('')
  const actionError = ref('')
  let confirmTimer = null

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

  // One status per row, the most important first.
  const status = sub => {
    const id = sub.playlistId
    const c = sub.lastCheck
    if (checkingIds.value.has(id)) return { kind: 'busy', icon: 'bi-arrow-repeat', text: 'Checking…' }
    if (runningIds.value.has(id)) return { kind: 'busy', icon: 'bi-cloud-arrow-down', text: 'Downloading' }
    if (queuedIds.value.has(id)) return { kind: 'busy', icon: 'bi-hourglass-split', text: 'Queued' }
    if (!c) return { kind: 'muted', icon: 'bi-dash-circle', text: 'Not checked yet' }
    if (c.error) {
      const gone = /does not exist/i.test(c.error)
      return { kind: 'error', icon: 'bi-x-octagon', text: gone ? 'Gone from YouTube' : 'Check failed', detail: c.error }
    }
    if (c.folderMismatch) {
      return {
        kind: 'warn',
        icon: 'bi-folder-x',
        text: 'Folder conflict',
        detail: `yt-dlp would download into "${folderName(c.targetDir)}" instead of "${folderName(c.existingDir)}". ${c.renameError || ''}`
      }
    }
    if (c.missing > 0) {
      return { kind: sub.auto ? 'info' : 'muted', icon: 'bi-cloud-download', text: `${c.missing} missing` }
    }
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

  const rows = computed(() => {
    const q = text.value.trim().toLowerCase()
    return subscriptions.value
      .filter(sub => {
        const c = sub.lastCheck
        if (filter.value === 'missing' && !(c && c.missing > 0)) return false
        if (filter.value === 'problems' && !needsAttention(sub)) return false
        if (filter.value === 'auto' && !sub.auto) return false
        if (!q) return true
        return [sub.title, sub.playlistId, sub.parentDir].some(v => (v || '').toLowerCase().includes(q))
      })
      .slice()
      .sort((a, b) => a.parentDir.localeCompare(b.parentDir) || (a.title || a.playlistId).localeCompare(b.title || b.playlistId))
  })

  const counts = computed(() => ({
    all: subscriptions.value.length,
    missing: subscriptions.value.filter(s => s.lastCheck?.missing > 0).length,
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
  <section class="rounded-xl bg-gray-900/60 border border-gray-800 p-5">
    <div class="flex flex-wrap items-center gap-3 mb-4">
      <h2 class="text-lg font-semibold text-white flex items-center gap-2 mr-auto">
        <i class="bi bi-collection-play text-blue-500" />
        Subscriptions
      </h2>
      <input
        v-model="text"
        type="search"
        placeholder="Filter…"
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
        <template v-if="checkingAll && checkAllProgress.total">
          Checking {{ checkAllProgress.done }} / {{ checkAllProgress.total }}
        </template>
        <template v-else>Check all</template>
      </button>
    </div>

    <p
      v-if="actionError"
      class="mb-3 text-sm text-red-400 break-words">
      {{ actionError }}
    </p>

    <p
      v-if="subscriptions.length === 0"
      class="text-gray-500 text-sm">
      No subscriptions yet: add a playlist or import the current library.
    </p>
    <p
      v-else-if="rows.length === 0"
      class="text-gray-500 text-sm">
      No playlists match.
    </p>

    <table
      v-else
      class="w-full text-sm table-fixed">
      <thead class="text-left text-xs uppercase text-gray-500">
        <tr>
          <th class="py-2 pr-3 w-[34%]">Playlist</th>
          <th class="py-2 pr-3 w-[12%]">Last check</th>
          <th class="py-2 pr-3 w-[30%]">Status</th>
          <th
            class="py-2 pr-3 w-[8%] text-center"
            title="Download new videos automatically after a check">
            Auto
          </th>
          <th class="py-2 w-[16%]" />
        </tr>
      </thead>
      <tbody class="divide-y divide-gray-800">
        <tr
          v-for="sub in rows"
          :key="sub.playlistId"
          class="align-top">
          <td class="py-2 pr-3 min-w-0">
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
            class="py-2 pr-3 text-gray-400"
            :title="sub.lastCheck ? new Date(sub.lastCheck.at).toLocaleString() : ''">
            {{ relativeTime(sub.lastCheck?.at) || '—' }}
          </td>
          <td class="py-2 pr-3">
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
            <div
              v-if="sub.lastCheck && (sub.lastCheck.unavailable || sub.lastCheck.upcoming)"
              class="text-xs text-gray-500">
              <span v-if="sub.lastCheck.unavailable">{{ sub.lastCheck.unavailable }} private/deleted</span>
              <span v-if="sub.lastCheck.unavailable && sub.lastCheck.upcoming"> · </span>
              <span v-if="sub.lastCheck.upcoming">{{ sub.lastCheck.upcoming }} upcoming</span>
            </div>
          </td>
          <td class="py-2 pr-3 text-center">
            <input
              type="checkbox"
              class="size-4 accent-blue-600 cursor-pointer"
              :checked="sub.auto"
              :title="sub.auto ? 'New videos download after every check' : 'Off: checks only report; download with the Download button'"
              @change="setAuto(sub, $event.target.checked)" />
          </td>
          <td class="py-2 text-right whitespace-nowrap">
            <button
              type="button"
              class="px-2 py-1 text-gray-300 hover:text-white cursor-pointer disabled:opacity-30 disabled:cursor-not-allowed"
              title="Check now"
              :disabled="checkingIds.has(sub.playlistId)"
              @click="check(sub)">
              <i class="bi bi-arrow-repeat" />
            </button>
            <button
              type="button"
              class="px-2 py-1 text-gray-300 hover:text-white cursor-pointer disabled:opacity-30 disabled:cursor-not-allowed"
              title="Download the missing videos now"
              :disabled="!canDownload(sub)"
              @click="download(sub)">
              <i class="bi bi-download" />
            </button>
            <button
              type="button"
              class="px-2 py-1 cursor-pointer"
              :class="confirmRemove === sub.playlistId ? 'text-red-400' : 'text-gray-400 hover:text-red-400'"
              :title="confirmRemove === sub.playlistId ? 'Click again to unsubscribe (files stay)' : 'Unsubscribe (files stay)'"
              @click="remove(sub)">
              <i :class="confirmRemove === sub.playlistId ? 'bi bi-trash-fill' : 'bi bi-trash'" />
            </button>
          </td>
        </tr>
      </tbody>
    </table>
  </section>
</template>

<style scoped>
  .path {
    direction: rtl;
    text-align: left;
  }
</style>
