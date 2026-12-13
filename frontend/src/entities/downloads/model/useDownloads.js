import { computed, shallowRef } from 'vue'
import { Events } from '@wailsio/runtime'
import { DownloadService } from '@bindings/github.com/lmoroz/local-video-viewer/internal/desktop'
import { DownloadsState } from '@bindings/events'

/** @typedef {import('@bindings/github.com/lmoroz/local-video-viewer/internal/downloads').State} DownloadState */
/** @typedef {import('@bindings/github.com/lmoroz/local-video-viewer/internal/downloads').Subscription} Subscription */

/**
 * The backend pushes the download state as `downloads:state` after changes (at most every 250 ms).
 * Subscriptions are not part of it: they are reloaded when `subscriptionsRev` changes.
 * @type {import('vue').ShallowRef<DownloadState | null>}
 */
export const downloadState = shallowRef(null)

/** @type {import('vue').ShallowRef<Subscription[]>} */
export const subscriptions = shallowRef([])

export const queuedVideos = computed(() => downloadState.value?.queue.queuedVideos ?? 0)
export const runningJobs = computed(() => downloadState.value?.queue.running ?? [])
export const queuedJobs = computed(() => downloadState.value?.queue.queued ?? [])
export const finishedJobs = computed(() => downloadState.value?.queue.finished ?? [])
export const checkingIds = computed(() => new Set(downloadState.value?.checking ?? []))
export const downloadSettings = computed(() => downloadState.value?.settings ?? null)
export const checkingAll = computed(() => downloadState.value?.checkingAll ?? false)
export const checkAllProgress = computed(() => ({
  done: downloadState.value?.checkAllDone ?? 0,
  total: downloadState.value?.checkAllTotal ?? 0
}))
export const ytDlpError = computed(() => downloadState.value?.ytDlpError ?? '')

let started = false
let loadedRev = -1
let reloading = null

const reloadSubscriptions = async rev => {
  loadedRev = rev
  // Several revisions may arrive while one request runs: the last one wins.
  const request = DownloadService.Subscriptions()
  reloading = request
  const list = await request
  if (reloading === request) subscriptions.value = list ?? []
}

/** @param {DownloadState} state */
const applyState = state => {
  if (!state) return
  downloadState.value = state
  if (state.subscriptionsRev !== loadedRev) {
    reloadSubscriptions(state.subscriptionsRev).catch(err => console.error('[downloads] subscriptions', err))
  }
}

/** Starts listening to the backend once; safe to call from every component that needs the state. */
export const startDownloads = () => {
  if (started) return
  started = true
  Events.On(DownloadsState, event => applyState(event.data))
  DownloadService.State()
    .then(applyState)
    .catch(err => console.error('[downloads] state', err))
}

/** Asks for the state now (after an action whose event may come later). */
export const refreshDownloads = () =>
  DownloadService.State()
    .then(applyState)
    .catch(err => console.error('[downloads] state', err))

export { DownloadService }
