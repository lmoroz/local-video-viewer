const formatDuration = seconds => {
  if (!seconds) return '0:00'
  const h = Math.floor(seconds / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  const s = Math.floor(seconds % 60)

  if (h > 0) {
    return `${h}ч ${m.toString().padStart(2, '0')}м ${s.toString().padStart(2, '0')}с`
  }
  if (m > 0) {
    return `${m.toString().padStart(2, '0')}м ${s.toString().padStart(2, '0')}с`
  }
  return `${s.toString().padStart(2, '0')}с`
}

const trimText = (text, len = 55) => {
  return text.length > len ? text.slice(0, len - 1) + ' …' : text
}

const HTML_ESCAPES = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }
const escapeHtml = text => text.replace(/[&<>"']/g, ch => HTML_ESCAPES[ch])

// Descriptions come from uploaders and are rendered with v-html: every piece of
// text is escaped, and only http(s) URLs become links (escaped in href and text).
const formatDescription = text => {
  if (!text) return ''
  return text
    .split(/(https?:\/\/\S+)/gi)
    .map((part, i) =>
      i % 2 === 1
        ? `<a href="${escapeHtml(part)}" target="_blank" rel="noopener" class="text-blue-700">${escapeHtml(trimText(part))}</a>`
        : escapeHtml(part)
    )
    .join('')
    .replace(/\r?\n/g, '<br>')
}
// A position or a length in YouTube style: 0:50, 1:40, 12:34, 1:02:03.
const formatTime = seconds => {
  const total = Math.floor(Number(seconds))
  if (!Number.isFinite(total) || total < 0) return '0:00'
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const ss = String(total % 60).padStart(2, '0')
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`
}

const formatBytes = bytes => {
  if (!bytes) return ''
  const units = ['B', 'KB', 'MB', 'GB']
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit++
  }
  return `${value.toFixed(unit === 0 ? 0 : 1)} ${units[unit]}`
}

const formatDate = dateStr => {
  if (!dateStr || dateStr.length !== 8) return dateStr
  const y = dateStr.substring(0, 4)
  const m = dateStr.substring(4, 6)
  const d = dateStr.substring(6, 8)
  return `${d}.${m}.${y}`
}

const sortVideos = (videos, sortBy) => {
  const sorted = [...videos]
  switch (sortBy) {
    case 'title_asc':
      return sorted.sort((a, b) => a.title.localeCompare(b.title))
    case 'title_desc':
      return sorted.sort((a, b) => b.title.localeCompare(a.title))
    case 'date_asc':
      return sorted.sort((a, b) => (a.upload_date || '').localeCompare(b.upload_date || ''))
    case 'date_desc':
      return sorted.sort((a, b) => (b.upload_date || '').localeCompare(a.upload_date || ''))
    case 'default':
    default:
      return sorted.sort((a, b) => (a.originalIndex || 0) - (b.originalIndex || 0))
  }
}

export { formatDuration, formatDescription, formatTime, formatBytes, formatDate, sortVideos }
