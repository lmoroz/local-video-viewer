import { videoProgress } from '@/entities/settings/model/useSettings'

// The key of a video in routes and in the saved progress: the yt-dlp ID, else the file name. The ID is the one of the
// *.info.json, else the [ID] in the file name, in every list since 2.7.0 (before, the playlist page had no ID for a
// video without *.info.json and keyed it by file name).
export const videoKey = video => video?.id || video?.filename || ''

// Whether a route's video ID names the video: its key, or its file name (an older link, or progress saved before 2.7.0).
export const isVideoFor = (video, id) => Boolean(video && id && (video.id === id || video.filename === id))

// The raw saved position: under the video's key, else under its file name (saved by the playlist page before 2.7.0).
export const savedProgress = video => {
  const key = videoKey(video)
  return videoProgress.value[key] ?? (video?.filename && video.filename !== key ? videoProgress.value[video.filename] : undefined)
}

// A video counts as watched in its last 10 seconds or from 95 % on.
// The player starts a watched video from the beginning, so the mark and the restart agree.
const WATCHED_TAIL_SECONDS = 10
const WATCHED_SHARE = 0.95

export const isWatchedAt = (time, duration) =>
  duration > 0 && time > 0 && (time >= duration - WATCHED_TAIL_SECONDS || time >= duration * WATCHED_SHARE)

// Saved position in seconds (0 when there is none). Values are numbers since 1.x; parseFloat keeps any string ones readable.
export const getSavedTime = video => {
  const time = parseFloat(savedProgress(video))
  return time > 0 ? time : 0
}

// What a card shows: the bar width in percent and the watched mark.
export const getProgressState = video => {
  const time = getSavedTime(video)
  const duration = Number(video?.duration) || 0
  if (!time || !duration) return { percent: 0, watched: false }
  const watched = isWatchedAt(time, duration)
  return { percent: watched ? 100 : Math.min((time / duration) * 100, 100), watched }
}

// Playback reached the end: keeping the full duration as the position keeps the video watched.
export const markWatched = (key, duration) => {
  if (key && duration > 0) videoProgress.value[key] = duration
}
