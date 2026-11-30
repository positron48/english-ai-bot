import { onMounted, onUnmounted } from 'vue'
import thinking from '../assets/linglow/results/thinking.mp3'
import bossa from '../assets/linglow/results/bossa-antigua.mp3'
import groove from '../assets/linglow/results/funkorama.mp3'
import brass from '../assets/linglow/results/celebration.mp3'
import type { StarCount } from '../utils/resultStars'
import { getAudioBus } from './useAudio'

// The mixes include the seal impacts at 410, 720 and 1030 ms.
const tracks = [thinking, bossa, groove, brass] as const
let resumeRequest: Promise<void> | undefined
const buffers = new Map<string, Promise<AudioBuffer>>()

function loadTrack(url: string, context: AudioContext) {
  const cached = buffers.get(url)
  if (cached) return cached
  const request = fetch(url).then(async response => {
    if (!response.ok) throw new Error('Result audio unavailable')
    return context.decodeAudioData(await response.arrayBuffer())
  }).catch(error => {
    buffers.delete(url)
    throw error
  })
  buffers.set(url, request)
  return request
}

// The final answer may involve a network request. Unlock audio during the
// exercise, while the browser still recognises a tap or a keypress.
export function useResultAudioGesture(enabled: () => boolean) {
  function arm() {
    if (!enabled()) return
    const bus = getAudioBus()
    if (!bus) return
    const { context } = bus
    if (context.state !== 'running' && !resumeRequest) {
      resumeRequest = context.resume().catch(() => {}).finally(() => { resumeRequest = undefined })
    }
    if (buffers.size < tracks.length) {
      void Promise.allSettled(tracks.map(url => loadTrack(url, context)))
    }
  }
  onMounted(() => {
    window.addEventListener('click', arm, true)
    window.addEventListener('keydown', arm, true)
  })
  onUnmounted(() => {
    window.removeEventListener('click', arm, true)
    window.removeEventListener('keydown', arm, true)
  })
}

export async function playResultAudio(stars: StarCount, signal: AbortSignal) {
  if (document.hidden) return
  const bus = getAudioBus()
  if (!bus) return
  const { context, output } = bus
  const start = performance.now()
  if (resumeRequest) await resumeRequest
  if (signal.aborted || context.state !== 'running') return
  try {
    const buffer = await loadTrack(tracks[stars], context)
    const offset = (performance.now() - start) / 1000
    if (signal.aborted || document.hidden || context.state !== 'running' || offset >= buffer.duration) return
    const source = context.createBufferSource()
    source.buffer = buffer
    source.connect(output)
    const stop = () => source.stop()
    source.onended = () => {
      source.disconnect()
      signal.removeEventListener('abort', stop)
    }
    signal.addEventListener('abort', stop, { once: true })
    source.start(0, offset)
  } catch { /* A missing offline track should not interrupt the result screen. */ }
}
