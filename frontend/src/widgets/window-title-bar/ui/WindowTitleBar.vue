<script setup>
  import { useTemplateRef } from 'vue'
  import { Window } from '@wailsio/runtime'
  import { useWindowCaption } from '../lib/useWindowCaption'

  const minimize = () => Window.Minimise()
  const toggleMaximize = () => Window.ToggleMaximise()
  const closeApp = () => Window.Close()

  const { isMaximised } = useWindowCaption(useTemplateRef('caption'))
</script>

<template>
  <div class="window-title-bar">
    <div
      ref="caption"
      class="drag-region">
      <div class="app-icon">
        <img
          src="/app_icon.png"
          alt="Icon"
          draggable="false" />
      </div>
      <div class="window-title">Local Video Viewer</div>
    </div>

    <div class="window-controls">
      <FavoritesIndicator />
      <DownloadsIndicator />
      <button
        class="control-btn minimize-btn"
        @click="minimize"
        title="Minimize">
        <i class="bi bi-dash-lg" />
      </button>
      <button
        class="control-btn maximize-btn"
        @click="toggleMaximize"
        :title="isMaximised ? 'Restore' : 'Maximize'">
        <i
          v-if="isMaximised"
          class="bi bi-copy restore-icon" />
        <i
          v-else
          class="bi bi-square" />
      </button>
      <button
        class="control-btn close-btn"
        @click="closeApp"
        title="Close">
        <i class="bi bi-x-lg" />
      </button>
    </div>
  </div>
</template>

<style scoped>
  .window-title-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    height: 32px;
    background-color: rgba(0, 0, 0, 0.4);
    backdrop-filter: blur(10px);
    /* The window is frameless: .drag-region is its caption, driven by
       useWindowCaption (drag, double-click to maximise/restore). */
    user-select: none;
    position: fixed;
    top: 0;
    left: 0;
    right: 0;
    z-index: 9999;
    border-bottom: 1px solid rgba(255, 255, 255, 0.1);
  }

  .drag-region {
    display: flex;
    align-items: center;
    flex-grow: 1;
    height: 100%;
    padding-left: 10px;
  }

  .app-icon img {
    width: 16px;
    height: 16px;
    margin-right: 10px;
  }

  .window-title {
    font-size: 12px;
    color: #ccc;
    font-family: 'Segoe UI', sans-serif;
  }

  .window-controls {
    display: flex;
    height: 100%;
  }

  .control-btn {
    width: 46px;
    height: 100%;
    border: none;
    background: transparent;
    color: #ccc;
    display: flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    transition: background-color 0.2s;
    outline: none;
  }

  .control-btn i {
    font-size: 14px;
  }

  /* bi-copy turned half a turn is the Windows restore glyph: the front
     square bottom-left, the back one top-right. */
  .control-btn i.restore-icon {
    font-size: 13px;
    transform: rotate(180deg);
  }

  .control-btn:hover {
    background-color: rgba(255, 255, 255, 0.1);
  }

  .close-btn:hover {
    background-color: #e81123;
    color: white;
  }
</style>
