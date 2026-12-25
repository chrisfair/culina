<script setup>
import { ref, watch } from 'vue'
import { api } from '../api.js'

const props = defineProps({
  settings: { type: Object, required: true },
  meta: { type: Object, required: true },
})

const emit = defineEmits(['save', 'restored', 'lan-changed', 'notify'])

const form = ref({ ...props.settings })
const fileInput = ref(null)
const lanBusy = ref(false)
const lanPort = ref(props.settings.lan_port || 8765)

watch(() => props.settings, (s) => {
  form.value = { ...s }
  if (s.lan_port) lanPort.value = s.lan_port
}, { deep: true })

async function toggleLAN(enable) {
  lanBusy.value = true
  try {
    const st = await api.setLANSharing(enable, Number(lanPort.value) || 8765)
    emit('lan-changed')
    emit('notify', st.running ? `LAN sharing active on port ${st.port}.` : 'LAN sharing stopped.')
  } catch (e) {
    emit('notify', e.message)
  } finally {
    lanBusy.value = false
  }
}

async function copyLANUrl(url) {
  try {
    await navigator.clipboard?.writeText(url)
    emit('notify', 'Copied LAN URL.')
  } catch {
    emit('notify', url)
  }
}

function submit() {
  emit('save', { ...form.value })
}

async function onRestoreFile(ev) {
  const file = ev.target.files?.[0]
  if (!file) return
  try {
    const text = await file.text()
    const bundle = JSON.parse(text)
    const res = await api.restoreBackup(bundle)
    emit('restored')
    emit('notify', `Imported ${res.imported} recipes from backup.`)
  } catch (e) {
    emit('notify', `Restore failed: ${e.message}`)
  } finally {
    ev.target.value = ''
  }
}

async function exportAll(format) {
  try {
    const res = await api.exportAll(format)
    emit('notify', `Exported ${res.exported} files to ${res.dir}`)
  } catch (e) {
    emit('notify', e.message)
  }
}
</script>

<template>
  <section style="display:flex; flex-direction:column; gap:1rem; max-width:780px;">
    <h2 class="section-heading" style="margin:0;">Settings &amp; Backups</h2>

    <div class="card">
      <h3 style="margin:0 0 0.65rem; font-family:var(--serif);">Local Environment</h3>
      <div class="kv-row">
        <span class="muted">Data directory</span>
        <code>{{ meta.data_dir }}</code>
      </div>
      <div class="kv-row">
        <span class="muted">Antigravity CLI (<code>agy</code>)</span>
        <span class="badge" :class="meta.tools?.agy?.found ? 'ok' : 'warn'">
          {{ meta.tools?.agy?.found ? `Found (${meta.tools.agy.version || meta.tools.agy.path})` : 'Not found' }}
        </span>
      </div>
      <div v-if="meta.tools?.agy?.hint" class="muted" style="font-size:0.82rem;">{{ meta.tools.agy.hint }}</div>
      <div class="kv-row">
        <span class="muted"><code>yt-dlp</code></span>
        <span class="badge" :class="meta.tools?.yt_dlp?.found ? 'ok' : 'warn'">
          {{ meta.tools?.yt_dlp?.found ? `Found (${meta.tools.yt_dlp.version || meta.tools.yt_dlp.path})` : 'Not found' }}
        </span>
      </div>
      <div v-if="meta.tools?.yt_dlp?.hint" class="muted" style="font-size:0.82rem;">{{ meta.tools.yt_dlp.hint }}</div>
    </div>

    <form class="card" style="display:flex; flex-direction:column; gap:0.8rem;" @submit.prevent="submit">
      <h3 style="margin:0; font-family:var(--serif);">AI Recipe Extraction</h3>

      <label class="field">
        <span>Provider</span>
        <select v-model="form.ai_provider">
          <option value="agy">Antigravity CLI (uses existing agy Google login)</option>
          <option value="gemini_api">Gemini API Key (direct YouTube video support)</option>
        </select>
      </label>

      <template v-if="form.ai_provider === 'agy'">
        <label class="field">
          <span>Optional <code>agy</code> model override</span>
          <input v-model="form.agy_model" placeholder="Leave blank for default agy model" />
        </label>
        <label class="field">
          <span>Optional <code>agy</code> binary path</span>
          <input v-model="form.agy_path" placeholder="Auto-detected from PATH or ~/.local/bin/agy" />
        </label>
      </template>

      <template v-else>
        <label class="field">
          <span>Gemini API Key</span>
          <input v-model="form.gemini_api_key" type="password" placeholder="AIza..." />
        </label>
        <label class="field">
          <span>Gemini Model</span>
          <input v-model="form.gemini_model" placeholder="gemini-2.5-flash" />
        </label>
        <label style="display:flex; align-items:center; gap:0.5rem; font-size:0.88rem;">
          <input v-model="form.gemini_direct_video" type="checkbox" />
          <span>Send YouTube URL directly as video input (falls back to captions if needed)</span>
        </label>
      </template>

      <div>
        <button type="submit" class="btn small">Save Settings</button>
      </div>
    </form>

    <div class="card">
      <div class="toolbar" style="margin-bottom:0.5rem;">
        <h3 style="margin:0; font-family:var(--serif);">Local Network Sharing (LAN)</h3>
        <span class="badge" :class="meta.lan?.running ? 'ok' : ''">
          {{ meta.lan?.running ? `Active (port ${meta.lan.port})` : 'Off' }}
        </span>
      </div>
      <p class="muted" style="margin:0 0 0.75rem; font-size:0.88rem;">
        Open this address in a browser on another computer or phone on your home Wi-Fi while Culina is open. Off by default. If you run ufw, allow your LAN subnet on this port.
      </p>
      <div style="display:flex; flex-wrap:wrap; align-items:flex-end; gap:0.5rem; margin-bottom:0.65rem;">
        <label class="field" style="width:130px;">
          <span>Port</span>
          <input v-model.number="lanPort" type="number" min="1024" max="65535" :disabled="lanBusy" />
        </label>
        <button
          v-if="!meta.lan?.running"
          type="button"
          class="btn small"
          :disabled="lanBusy"
          @click="toggleLAN(true)"
        >Start LAN Sharing</button>
        <button
          v-else
          type="button"
          class="btn secondary small"
          :disabled="lanBusy"
          @click="toggleLAN(false)"
        >Stop LAN Sharing</button>
      </div>
      <div v-if="meta.lan?.running && meta.lan.urls?.length" style="display:flex; flex-direction:column; gap:0.4rem;">
        <div v-for="u in meta.lan.urls" :key="u" class="kv-row" style="border-bottom:none; padding:0.2rem 0;">
          <code>{{ u }}</code>
          <button type="button" class="btn secondary small" @click="copyLANUrl(u)">Copy URL</button>
        </div>
      </div>
    </div>

    <div class="card">
      <h3 style="margin:0 0 0.65rem; font-family:var(--serif);">Backup &amp; Export</h3>
      <p class="muted" style="margin:0 0 0.75rem; font-size:0.88rem;">
        Your existing <code>.cooklang</code> folder in <code>~/Documents/Recipes</code> is untouched. Batch exports write into <code>{{ meta.exports_dir }}</code>.
      </p>
      <div style="display:flex; flex-wrap:wrap; gap:0.5rem;">
        <a class="btn secondary small" href="/api/backup" download="culina-backup.json">Download JSON Backup</a>
        <button type="button" class="btn secondary small" @click="fileInput?.click()">Restore JSON Backup</button>
        <input ref="fileInput" type="file" accept="application/json" style="display:none" @change="onRestoreFile" />
        <button type="button" class="btn secondary small" @click="exportAll('md')">Export All (.md)</button>
        <button type="button" class="btn secondary small" @click="exportAll('cook')">Export All (.cook)</button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.kv-row {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
  gap: 0.45rem;
  padding: 0.35rem 0;
  border-bottom: 1px dashed var(--border);
  font-size: 0.9rem;
}
.kv-row:last-of-type {
  border-bottom: none;
}
.field {
  display: flex;
  flex-direction: column;
  gap: 0.28rem;
  font-size: 0.84rem;
  color: var(--muted);
}
</style>
