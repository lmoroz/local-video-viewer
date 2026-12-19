<script setup>
  import { ref, computed, onUnmounted, watch, nextTick } from 'vue'
  import { useEventListener, useFullscreen } from '@vueuse/core'
  import videojs from 'video.js'
  import 'video.js/dist/video-js.css'
  import api from '@/shared/api'
  import { formatTime } from '@/shared/lib/utils.js'
  import { settings, videoProgress } from '@/entities/settings/model/useSettings'
  import { isWatchedAt, videoKey } from '@/entities/video/model/progress'

  const props = defineProps({
    videoData: {
      type: Object,
      required: true
    },
    chapters: {
      type: Array,
      default: () => []
    },
    currentChapterName: {
      type: String,
      default: ''
    },
    // Theatre mode: the page lays the player out full width; the player drops its frame.
    theatre: {
      type: Boolean,
      default: false
    },
    // The corner mini-player (the page places it): play/pause and close only, a click on the picture asks
    // to expand, no shortcuts.
    mini: {
      type: Boolean,
      default: false
    }
  })

  const emit = defineEmits([
    'timeupdate',
    'durationchange',
    'ended',
    'play',
    'pause',
    'fullscreenchange',
    'toggleChapters',
    'toggleTheatre',
    'expand',
    'close'
  ])

  const CONTROLS_HIDE_DELAY = 3000
  // A click on the picture waits this long for a second click, so that a
  // double-click toggles fullscreen without a stray play/pause.
  const CLICK_DELAY = 200
  const VOLUME_STEP = 0.05
  const SEEK_SHORT = 5
  const SEEK_LONG = 10

  const playerRoot = ref(null)
  const videoPlayer = ref(null)
  const player = ref(null)
  const isPlaying = ref(false)
  const currentTime = ref(0)
  const duration = ref(0)
  const volume = ref(1)
  const isMuted = ref(false)
  const showControls = ref(false)
  const isPointerIdle = ref(false)
  const isOverControls = ref(false)
  const playbackRate = ref(1)
  const showSpeedMenu = ref(false)
  const customSpeed = ref(1)
  const hoverTime = ref(null)
  const hoverPosition = ref(0)
  let controlsTimeout = null
  let clickTimeout = null
  let lastClickToggle = 0

  // The wrapper holds the video and the custom controls, so both go fullscreen;
  // Wails turns HTML fullscreen into window fullscreen.
  const { isFullscreen, toggle: toggleFullscreenState, exit: exitFullscreen } = useFullscreen(playerRoot)

  const frameClass = computed(() => {
    if (isFullscreen.value) return 'is-fullscreen'
    if (props.mini) return 'rounded-xl'
    return props.theatre ? '' : 'border border-gray-800 rounded-xl'
  })
  const controlsVisible = computed(() => showControls.value || !isPlaying.value || showSpeedMenu.value)
  const shownVolume = computed(() => (isMuted.value ? 0 : volume.value))
  const progressPercent = computed(() => (duration.value > 0 ? Math.min(100, (currentTime.value / duration.value) * 100) : 0))

  const restoreVideoProgress = () => {
    const id = videoKey(props.videoData)
    const savedTime = videoProgress.value[id]
    if (savedTime) {
      console.log('%c[VideoPlayer] restoreVideoProgress', 'color: yellow', id, savedTime)
      const time = parseFloat(savedTime)
      const newDuration = player.value.duration()
      // A watched video (the same rule as the "watched" mark on cards) starts from the beginning
      if (newDuration > 0 && !isWatchedAt(time, newDuration)) player.value.currentTime(time - 10)
    }
  }

  const playerOnDurationchange = () => {
    duration.value = player.value.duration()
    console.log('%c[VideoPlayer] playerOnDurationchange', 'color: yellow', props.videoData.id, duration.value)
    emit('durationchange', duration.value)
    restoreVideoProgress()
  }
  const playerOnVolumeChange = () => {
    const vol = player.value.volume()
    volume.value = vol
    isMuted.value = player.value.muted()
    settings.value.volume = vol
    settings.value.muted = isMuted.value
  }
  const playerOnRatechange = () => (playbackRate.value = player.value.playbackRate())
  const playerOnTimeupdate = () => {
    const time = player.value.currentTime()
    currentTime.value = time
    // Save progress
    if (time > 0) {
      const id = videoKey(props.videoData)
      videoProgress.value[id] = time
    }
    emit('timeupdate', time)
  }

  const initPlayer = () => {
    if (!videoPlayer.value) return

    const src = api.getFileUrl(props.videoData.path)
    // Dispose existing player if any (though usually we reuse or component is remounted)
    if (player.value) {
      player.value.poster(api.getFileUrl(props.videoData.thumbnail))
      player.value.src([
        {
          src: src,
          type: 'video/mp4'
        }
      ])

      console.log('[initPlayer] set new poster and src', player.value)
      player.value.load()
      player.value.play()
    } else {
      player.value = videojs(videoPlayer.value, {
        fluid: false,
        controls: false, // Hide default controls
        autoplay: true,
        sources: [
          {
            src: src,
            type: 'video/mp4'
          }
        ]
      })

      // Restore volume
      if (settings.value.volume !== undefined) {
        const vol = parseFloat(settings.value.volume)
        player.value.volume(vol)
        volume.value = vol
      } else {
        volume.value = player.value.volume()
        settings.value.volume = volume.value
      }
      player.value.muted(Boolean(settings.value.muted))
      isMuted.value = player.value.muted()

      // Event Listeners
      player.value.on('play', () => {
        isPlaying.value = true
        scheduleControlsHide()
        emit('play')
      })

      player.value.on('pause', () => {
        isPlaying.value = false
        emit('pause')
      })

      player.value.on('ended', () => emit('ended'))

      player.value.on('durationchange', playerOnDurationchange)
      player.value.on('volumechange', playerOnVolumeChange)
      player.value.on('ratechange', playerOnRatechange)
      player.value.on('timeupdate', playerOnTimeupdate)
    }
  }

  const togglePlay = () => {
    if (player.value) {
      if (player.value.paused()) player.value.play()
      else player.value.pause()
    }
  }

  const toggleFullscreen = () => toggleFullscreenState().catch(err => console.warn('[VideoPlayer] fullscreen failed', err))

  // A single click on the picture plays/pauses after CLICK_DELAY; a double-click
  // cancels it and toggles fullscreen. A double-click slower than CLICK_DELAY
  // (Windows accepts up to 500 ms by default) undoes the first click's toggle.
  const onPictureClick = e => {
    if (props.mini) return emit('expand')
    if (e.detail > 1) return
    clearTimeout(clickTimeout)
    clickTimeout = setTimeout(() => {
      clickTimeout = null
      lastClickToggle = performance.now()
      togglePlay()
    }, CLICK_DELAY)
  }

  const onPictureDblclick = () => {
    if (props.mini) return
    if (clickTimeout) {
      clearTimeout(clickTimeout)
      clickTimeout = null
    } else if (performance.now() - lastClickToggle < 1000) togglePlay()
    toggleFullscreen()
  }

  // Volume and mute are separate, as in the media element: unmuting returns to
  // the volume set before. Both persist in settings.
  const setVolume = (value, unmute = true) => {
    if (!player.value) return
    const vol = Math.min(1, Math.max(0, Math.round(value * 100) / 100))
    player.value.volume(vol)
    if (unmute && vol > 0) player.value.muted(false)
  }

  const changeVolume = delta => setVolume(volume.value + delta, delta > 0)

  const toggleMute = () => {
    if (!player.value) return
    if (shownVolume.value > 0) player.value.muted(true)
    else {
      player.value.muted(false)
      if (player.value.volume() === 0) player.value.volume(1)
    }
  }

  const onVolumeChange = e => setVolume(parseFloat(e.target.value))

  // One wheel event per notch; a non-passive listener, so the page does not scroll.
  const onVolumeWheel = e => {
    if (!e.deltaY) return
    e.preventDefault()
    changeVolume(e.deltaY < 0 ? VOLUME_STEP : -VOLUME_STEP)
  }

  const seekBy = delta => {
    if (!player.value || !duration.value) return
    player.value.currentTime(Math.min(Math.max(player.value.currentTime() + delta, 0), duration.value))
  }

  const setPlaybackRate = rate => {
    if (player.value) {
      player.value.playbackRate(rate)
      showSpeedMenu.value = false
    }
  }

  const applyCustomSpeed = () => {
    const rate = parseFloat(customSpeed.value)
    if (!isNaN(rate) && rate > 0) setPlaybackRate(rate)
  }

  const onCustomSeek = e => {
    if (!player.value || !duration.value) return
    const rect = e.currentTarget.getBoundingClientRect()
    const pos = (e.clientX - rect.left) / rect.width
    const time = pos * duration.value
    player.value.currentTime(time)
  }

  const onProgressHover = e => {
    if (!duration.value) return
    const rect = e.currentTarget.getBoundingClientRect()
    const pos = (e.clientX - rect.left) / rect.width
    hoverPosition.value = pos * 100
    hoverTime.value = pos * duration.value
  }

  // The controls (and the cursor with them) hide after CONTROLS_HIDE_DELAY of
  // playback without mouse movement, unless the pointer rests on the controls
  // or the speed menu is open.
  const scheduleControlsHide = () => {
    clearTimeout(controlsTimeout)
    controlsTimeout = setTimeout(() => {
      if (!isPlaying.value || isOverControls.value || showSpeedMenu.value) return
      showControls.value = false
      isPointerIdle.value = true
    }, CONTROLS_HIDE_DELAY)
  }

  const handleMouseMove = () => {
    showControls.value = true
    isPointerIdle.value = false
    scheduleControlsHide()
  }

  const handleMouseLeave = () => {
    clearTimeout(controlsTimeout)
    showControls.value = false
  }

  // A shortcut shows the controls but leaves an idle cursor hidden.
  const revealControls = () => {
    showControls.value = true
    scheduleControlsHide()
  }

  // YouTube shortcuts, by physical key (e.code), so they work in any keyboard layout.
  const hotkeys = {
    Space: togglePlay,
    KeyK: togglePlay,
    ArrowLeft: () => seekBy(-SEEK_SHORT),
    ArrowRight: () => seekBy(SEEK_SHORT),
    KeyJ: () => seekBy(-SEEK_LONG),
    KeyL: () => seekBy(SEEK_LONG),
    ArrowUp: () => changeVolume(VOLUME_STEP),
    ArrowDown: () => changeVolume(-VOLUME_STEP),
    KeyM: toggleMute,
    KeyF: toggleFullscreen,
    F11: toggleFullscreen,
    KeyT: () => emit('toggleTheatre')
  }
  const repeatableHotkeys = new Set(['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'KeyJ', 'KeyL'])
  // Input injected without a scan code (SendKeys, some remapping tools) has an
  // empty e.code; fall back to e.key.
  const codeFromKey = key => {
    if (key === ' ') return 'Space'
    if (/^[a-z]$/i.test(key)) return `Key${key.toUpperCase()}`
    return key
  }
  // Focus on a range, checkbox or button does not block shortcuts: after a
  // click on the volume slider or the Auto-play box, arrows still seek.
  const nonTypingInputs = new Set(['button', 'checkbox', 'color', 'file', 'image', 'radio', 'range', 'reset', 'submit'])

  const isTypingTarget = el => {
    if (!(el instanceof HTMLElement)) return false
    if (el.isContentEditable) return true
    if (el instanceof HTMLInputElement) return !nonTypingInputs.has(el.type)
    return el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement
  }

  // Ctrl/Alt/Meta combinations are left to the app and the system.
  // preventDefault stops Space and the arrows from scrolling the page and
  // Space from also clicking a focused button.
  const onKeydown = e => {
    if (props.mini || e.defaultPrevented || e.ctrlKey || e.altKey || e.metaKey || !player.value) return
    const code = e.code || codeFromKey(e.key)
    const action = hotkeys[code]
    if (!action || isTypingTarget(e.target)) return
    e.preventDefault()
    if (e.repeat && !repeatableHotkeys.has(code)) return
    action()
    revealControls()
  }

  useEventListener(window, 'keydown', onKeydown)

  const getChapterAtTime = time => {
    if (!props.chapters.length) return null
    return [...props.chapters].reverse().find(c => c.start_time <= time)
  }

  const seekTo = time => {
    if (player.value) {
      player.value.currentTime(time)
      player.value.play()
    }
  }

  // Expose seekTo for parent if needed (e.g. from chapters sidebar)
  defineExpose({ seekTo })

  watch(isFullscreen, value => emit('fullscreenchange', value))

  // The mini-player sits on top of another page: it leaves fullscreen and drops the full controls' state.
  watch(
    () => props.mini,
    mini => {
      if (!mini) return
      showSpeedMenu.value = false
      hoverTime.value = null
      isPointerIdle.value = false
      clearTimeout(clickTimeout)
      clickTimeout = null
      if (isFullscreen.value) exitFullscreen().catch(err => console.warn('[VideoPlayer] exit fullscreen failed', err))
    }
  )

  watch(
    () => props.videoData,
    newData => {
      if (newData) {
        nextTick(() => {
          initPlayer()
        })
      }
    },
    { immediate: true }
  )

  onUnmounted(() => {
    if (player.value) {
      player.value.dispose()
    }
    clearTimeout(controlsTimeout)
    clearTimeout(clickTimeout)
  })
</script>

<template>
  <div
    ref="playerRoot"
    class="chapters relative aspect-video w-full overflow-hidden bg-black"
    :class="[frameClass, { 'pointer-idle': isPointerIdle && !mini }]"
    @mousemove="handleMouseMove"
    @mouseleave="handleMouseLeave">
    <div class="absolute inset-0 rounded-lg">
      <video
        ref="videoPlayer"
        class="video-js h-full rounded-lg"
        :poster="api.getFileUrl(videoData.thumbnail)"
        preload="auto"
        autoplay
        @click="onPictureClick"
        @dblclick="onPictureDblclick" />

      <!-- Mini-player controls: a click anywhere else on the picture returns to the video page -->
      <div
        v-if="mini"
        class="group/mini absolute inset-0 cursor-pointer"
        title="Back to the video page"
        @click="emit('expand')">
        <div
          class="absolute inset-0 bg-black/45 transition-opacity duration-200"
          :class="isPlaying ? 'opacity-0 group-hover/mini:opacity-100' : 'opacity-100'">
          <button
            type="button"
            class="mini-btn absolute top-1.5 left-1.5"
            title="Back to the video page"
            @click.stop="emit('expand')">
            <i class="bi bi-arrows-angle-expand text-sm" />
          </button>
          <button
            type="button"
            class="mini-btn absolute top-1.5 right-1.5"
            title="Close"
            @click.stop="emit('close')">
            <i class="bi bi-x-lg text-sm" />
          </button>
          <button
            type="button"
            class="mini-btn mini-btn-large absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2"
            :title="isPlaying ? 'Pause' : 'Play'"
            @click.stop="togglePlay">
            <i
              class="bi text-3xl"
              :class="isPlaying ? 'bi-pause-fill' : 'bi-play-fill'" />
          </button>
        </div>
        <div class="pointer-events-none absolute inset-x-0 bottom-0 h-1 bg-white/20">
          <div
            class="h-full bg-red-700"
            :style="{ width: `${progressPercent}%` }" />
        </div>
      </div>

      <!-- Custom Controls Overlay -->
      <div
        v-if="!mini"
        class="absolute bottom-0 left-0 right-0 bg-gradient-to-t from-black/90 to-transparent px-4 py-4 transition-opacity duration-300 flex flex-col gap-2"
        :class="{ 'opacity-0': !controlsVisible, 'opacity-100': controlsVisible }"
        @mouseenter="isOverControls = true"
        @mouseleave="isOverControls = false">
        <!-- Custom Progress Bar -->
        <div
          class="relative h-1 hover:h-2 transition-all bg-gray-600 rounded cursor-pointer group/progress mb-2"
          @click="onCustomSeek"
          @mousemove="onProgressHover"
          @mouseleave="hoverTime = null">
          <!-- Progress -->
          <div
            class="absolute top-0 left-0 bottom-0 bg-red-800 rounded transition-all"
            :style="{ width: (currentTime / duration) * 100 + '%' }">
            <div
              class="absolute right-0 top-1/2 -translate-y-1/2 w-3 h-3 bg-white rounded-full scale-0 group-hover/progress:scale-150 transition-transform shadow" />
          </div>

          <!-- Chapter Markers -->
          <template v-for="(chapter, index) in chapters">
            <div
              :key="index"
              class="absolute top-0 bottom-0 w-0.5 bg-white z-10 pointer-events-none"
              :style="{ left: (chapter.start_time / duration) * 100 + '%' }"
              v-if="chapter.start_time > 0" />
          </template>

          <!-- Hover Tooltip -->
          <div
            v-if="hoverTime !== null"
            class="absolute bottom-full mb-2 -translate-x-1/2 bg-black/90 text-white text-s px-2 py-1 rounded pointer-events-none z-20"
            :style="{ left: hoverPosition + '%' }">
            <div class="font-mono">{{ formatTime(hoverTime) }}</div>
            <div
              v-if="getChapterAtTime(hoverTime)"
              class="text-gray-400 max-w-[150px]">
              {{ getChapterAtTime(hoverTime).title }}
            </div>
          </div>
        </div>

        <div class="flex items-center justify-between">
          <!-- Left Controls -->
          <div class="flex items-center gap-4">
            <!-- Play/Pause -->
            <button
              @click="togglePlay"
              class="hover:text-blue-400 transition-colors"
              :title="isPlaying ? 'Pause (k)' : 'Play (k)'">
              <i
                v-if="!isPlaying"
                class="bi bi-play-fill text-3xl" />
              <i
                v-else
                class="bi bi-pause-fill text-3xl" />
            </button>

            <!-- Volume -->
            <div
              class="flex items-center gap-2 group/vol"
              @wheel="onVolumeWheel">
              <button
                @click="toggleMute"
                class="hover:text-blue-400 transition-colors"
                :title="shownVolume === 0 ? 'Unmute (m)' : 'Mute (m)'">
                <i
                  v-if="shownVolume === 0"
                  class="bi bi-volume-mute text-xl" />
                <i
                  v-else
                  class="bi bi-volume-up text-xl" />
              </button>
              <input
                type="range"
                min="0"
                max="1"
                step="0.05"
                :value="shownVolume"
                @input="onVolumeChange"
                class="w-0 overflow-hidden group-hover/vol:w-24 transition-all duration-300 h-1 bg-gray-600 rounded-lg appearance-none cursor-pointer accent-blue-500" />
            </div>

            <!-- Time -->
            <div class="text-sm font-mono text-gray-300">{{ formatTime(currentTime) }} / {{ formatTime(duration) }}</div>

            <!-- Chapter Name -->
            <div
              v-if="currentChapterName"
              class="text-sm text-gray-100 border-l border-gray-800 hover:bg-gray-800/90 rounded-lg px-4 py-1 cursor-pointer"
              @click="emit('toggleChapters')">
              {{ currentChapterName }}
            </div>
          </div>

          <!-- Right Controls -->
          <div class="flex items-center gap-4">
            <!-- Speed Control -->
            <div class="relative">
              <button
                @click="showSpeedMenu = !showSpeedMenu"
                class="hover:text-blue-400 transition-colors font-medium w-12 text-center text-sm">
                {{ playbackRate }}x
              </button>

              <!-- Speed Popup -->
              <div
                v-if="showSpeedMenu"
                class="absolute bottom-full right-0 mb-4 bg-gray-800 rounded-lg shadow-xl p-2 w-48 z-30 border border-gray-700">
                <div class="flex flex-col gap-1 max-h-60 overflow-y-auto custom-scrollbar">
                  <button
                    v-for="rate in [0.25, 0.5, 0.75, 1, 1.25, 1.5, 1.75, 2, 2.25, 2.5, 2.75, 3, 3.25, 3.5, 3.75, 4]"
                    :key="rate"
                    @click="setPlaybackRate(rate)"
                    class="px-3 py-1 text-left hover:bg-gray-700 rounded text-sm transition-colors"
                    :class="{ 'text-blue-400 font-bold': playbackRate === rate, 'text-gray-300': playbackRate !== rate }">
                    {{ rate }}x
                  </button>
                </div>
                <div class="border-t border-gray-700 mt-2 pt-2 px-1">
                  <div class="text-xs text-gray-400 mb-1">Custom Speed</div>
                  <div class="flex gap-2">
                    <input
                      type="number"
                      v-model="customSpeed"
                      step="0.1"
                      min="0.1"
                      class="w-full bg-gray-900 border border-gray-700 rounded px-2 py-1 text-sm text-white focus:border-blue-500 outline-none"
                      @keyup.enter="applyCustomSpeed" />
                    <button
                      @click="applyCustomSpeed"
                      class="bg-blue-600 hover:bg-blue-500 text-white px-2 rounded text-sm transition-colors">
                      Go
                    </button>
                  </div>
                </div>
              </div>
            </div>
            <!-- Theatre mode; fullscreen is on F, F11 and a double-click, so in fullscreen this button leaves it -->
            <button
              v-if="isFullscreen"
              @click="toggleFullscreen"
              class="hover:text-blue-400 transition-colors"
              title="Exit full screen (f)">
              <i class="bi bi-fullscreen-exit text-xl" />
            </button>
            <button
              v-else
              @click="emit('toggleTheatre')"
              class="hover:text-blue-400 transition-colors"
              :title="theatre ? 'Default view (t)' : 'Theatre mode (t)'">
              <i
                v-if="!theatre"
                class="bi bi-arrows-expand-vertical text-xl" />
              <i
                v-else
                class="bi bi-arrows-collapse-vertical text-xl" />
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
  .video-js {
    width: 100%;
    height: 100%;
  }

  .video-js :deep(.vjs-tech) {
    object-fit: contain;
  }

  .video-js :deep(.vjs-big-play-button) {
    display: none;
  }

  .is-fullscreen .video-js {
    border-radius: 0;
  }

  .pointer-idle,
  .pointer-idle * {
    cursor: none;
  }

  .mini-btn {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 2rem;
    height: 2rem;
    border-radius: 9999px;
    background: rgb(0 0 0 / 0.55);
    color: white;
    cursor: pointer;
    transition: background-color 0.2s;
  }

  .mini-btn:hover {
    background: rgb(0 0 0 / 0.85);
  }

  .mini-btn-large {
    width: 3.25rem;
    height: 3.25rem;
  }
</style>
