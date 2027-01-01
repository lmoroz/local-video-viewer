import { isVideoFor, videoKey } from '@/entities/video/model/progress'

/**
 * The video that plays after the one of the route, in the order of the list; undefined after the last one.
 * A playlist can hold one video twice: two files with one key, so one route and one saved position. It plays once,
 * at its first entry: going on to a copy next to it would not change the route, and a copy further down would send
 * playback back to the first entry, round and round.
 * @param {object[]} videos the playlist in the order shown
 * @param {string} id the route's video ID
 */
export const nextVideo = (videos, id) => {
  const current = videos.findIndex(v => isVideoFor(v, id))
  const behind = new Set(videos.slice(0, current + 1).map(videoKey))
  return videos.slice(current + 1).find(v => !behind.has(videoKey(v)))
}
