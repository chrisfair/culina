<script setup>
import { onBeforeUnmount, ref } from 'vue'
import { api } from '../api.js'

const props = defineProps({
  initialTab: { type: String, default: 'youtube' },
  providerLabel: { type: String, default: 'Antigravity CLI (agy)' },
})

const emit = defineEmits(['close', 'imported'])

const tab = ref(props.initialTab || 'youtube')
const urlInput = ref('')
const textInput = ref('')
const busy = ref(false)
const statusText = ref('')
const errorText = ref('')
const elapsed = ref(0)

let timer = null
let abortCtrl = null

function clearTimer() {
  if (timer) {
    clearInterval(timer)
    timer = null
  }
}

function cancelOrClose() {
  if (busy.value && abortCtrl) {
    abortCtrl.abort()
    return
  }
  emit('close')
}

onBeforeUnmount(() => {
  clearTimer()
  if (abortCtrl) {
    abortCtrl.abort()
  }
})

async function runImport() {
  errorText.value = ''
  busy.value = true
  elapsed.value = 0
  clearTimer()
  timer = setInterval(() => {
    elapsed.value += 1
  }, 1000)
  abortCtrl = new AbortController()
  try {
    let res
    if (tab.value === 'text') {
      statusText.value = `Extracting recipe with ${props.providerLabel}...`
      res = await api.importText(textInput.value, abortCtrl.signal)
    } else {
      statusText.value = tab.value === 'youtube'
        ? `Pulling metadata and captions with yt-dlp, then extracting via ${props.providerLabel}...`
        : 'Fetching recipe page...'
      res = await api.importURL(urlInput.value.trim(), abortCtrl.signal)
    }
    emit('imported', res)
  } catch (e) {
    if (e && e.name === 'AbortError') {
      errorText.value = ''
    } else {
      errorText.value = e.message
    }
  } finally {
    clearTimer()
    abortCtrl = null
    busy.value = false
    statusText.value = ''
  }
}
</script>

<template>
  <div class="modal-backdrop" @click.self="!busy && emit('close')">
    <div class="modal-panel" role="dialog" aria-modal="true" aria-label="Import recipe">
      <div class="toolbar" style="margin-bottom:0.75rem;">
        <h2 style="margin:0; font-family:var(--serif); font-size:1.35rem;">Import Recipe</h2>
        <button class="btn secondary small" :disabled="busy" @click="emit('close')">Close</button>
      </div>

      <div style="display:flex; flex-wrap:wrap; gap:0.35rem; margin-bottom:0.9rem;">
        <button class="chip" :class="{ active: tab === 'youtube' }" :disabled="busy" @click="tab = 'youtube'; errorText = ''">YouTube Video</button>
        <button class="chip" :class="{ active: tab === 'web' }" :disabled="busy" @click="tab = 'web'; errorText = ''">Website URL</button>
        <button class="chip" :class="{ active: tab === 'text' }" :disabled="busy" @click="tab = 'text'; errorText = ''">Paste Text</button>
      </div>

      <form @submit.prevent="runImport" style="display:flex; flex-direction:column; gap:0.75rem;">
        <template v-if="tab === 'youtube'">
          <label class="muted" style="font-size:0.86rem;">
            Paste a YouTube cooking video URL. Culina reads metadata, thumbnail, and captions via <code>yt-dlp</code>, then builds the recipe using <strong>{{ providerLabel }}</strong>.
          </label>
          <input v-model="urlInput" type="url" required :disabled="busy" placeholder="https://www.youtube.com/watch?v=..." />
        </template>

        <template v-else-if="tab === 'web'">
          <label class="muted" style="font-size:0.86rem;">
            Paste any recipe webpage URL. Structured schema.org recipes import instantly; pages without metadata fall back to <strong>{{ providerLabel }}</strong>.
          </label>
          <input v-model="urlInput" type="url" required :disabled="busy" placeholder="https://example.com/recipes/..." />
        </template>

        <template v-else>
          <label class="muted" style="font-size:0.86rem;">
            Paste messy recipe text, emails, or transcript notes and <strong>{{ providerLabel }}</strong> will structure it.
          </label>
          <textarea v-model="textInput" rows="8" required :disabled="busy" placeholder="Paste recipe text here..."></textarea>
        </template>

        <div v-if="busy" class="card loading-panel" style="padding:0.85rem 1rem;" role="status" aria-live="polite">
          <div class="loading-header">
            <div class="loading-title">
              <span class="spinner sm" aria-hidden="true"></span>
              <span>{{ statusText }}</span>
            </div>
            <span class="badge warn" style="font-variant-numeric:tabular-nums;">{{ elapsed }}s</span>
          </div>
          <div class="progress-bar" aria-hidden="true">
            <div class="progress-bar-indeterminate"></div>
          </div>
        </div>
        <div v-if="errorText" style="color:var(--red); font-size:0.88rem; white-space:pre-line;">{{ errorText }}</div>

        <div style="display:flex; justify-content:flex-end; gap:0.5rem;">
          <button type="button" class="btn secondary" @click="cancelOrClose">Cancel</button>
          <button type="submit" class="btn" :disabled="busy">
            <span v-if="busy" class="spinner sm" aria-hidden="true"></span>
            <span>{{ busy ? `Extracting (${elapsed}s)...` : 'Extract Recipe' }}</span>
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
