<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { api } from '../api.js'

const props = defineProps({
  providerLabel: { type: String, default: 'Antigravity CLI (agy)' },
})

const emit = defineEmits(['open-recipe', 'imported', 'notify'])

const entryText = ref('')
const ingredients = ref([])
const style = ref('')
const exclude = ref('')
const strictPantry = ref(false)
const includeYouTube = ref(true)

const localMatches = ref([])
const webResults = ref([])
const webProvider = ref('')
const webSearched = ref(false)
const searchingWeb = ref(false)
const webError = ref('')
const importingUrl = ref('')
const searchElapsed = ref(0)
const importElapsed = ref(0)

let searchTimer = null
let importTimer = null
let searchAbort = null

const searchPhase = computed(() => {
  if (searchElapsed.value < 6) {
    return `Searching the web with ${props.providerLabel}...`
  }
  if (searchElapsed.value < 15) {
    return 'Checking recipe sources and matching your ingredients...'
  }
  return 'Formatting recipe options, almost ready...'
})

function clearSearchTimer() {
  if (searchTimer) {
    clearInterval(searchTimer)
    searchTimer = null
  }
}

function clearImportTimer() {
  if (importTimer) {
    clearInterval(importTimer)
    importTimer = null
  }
}

function cancelWebSearch() {
  if (searchAbort) {
    searchAbort.abort()
  }
}

onBeforeUnmount(() => {
  clearSearchTimer()
  clearImportTimer()
  if (searchAbort) {
    searchAbort.abort()
  }
})

function addFromInput() {
  const parts = entryText.value
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
  if (!parts.length) return
  for (const p of parts) {
    if (!ingredients.value.some((existing) => existing.toLowerCase() === p.toLowerCase())) {
      ingredients.value.push(p)
    }
  }
  entryText.value = ''
  refreshLocal()
}

function removeIngredient(idx) {
  ingredients.value.splice(idx, 1)
  refreshLocal()
}

function clearIngredients() {
  ingredients.value = []
  entryText.value = ''
  localMatches.value = []
  webResults.value = []
  webSearched.value = false
  webError.value = ''
}

function buildPayload() {
  return {
    ingredients: [...ingredients.value],
    style: style.value,
    exclude: exclude.value.trim(),
    strict_pantry: strictPantry.value,
    include_youtube: includeYouTube.value,
    limit: 6,
  }
}

async function refreshLocal() {
  if (!ingredients.value.length) {
    localMatches.value = []
    return
  }
  try {
    localMatches.value = await api.searchLocalByIngredients(buildPayload())
  } catch (e) {
    emit('notify', e.message)
  }
}

async function searchInternet() {
  if (entryText.value.trim()) addFromInput()
  if (!ingredients.value.length) {
    emit('notify', 'Add at least one ingredient first.')
    return
  }
  webError.value = ''
  searchingWeb.value = true
  webSearched.value = true
  searchElapsed.value = 0
  clearSearchTimer()
  searchTimer = setInterval(() => {
    searchElapsed.value += 1
  }, 1000)
  searchAbort = new AbortController()
  try {
    await refreshLocal()
    const res = await api.searchWebByIngredients(buildPayload(), searchAbort.signal)
    webResults.value = res.results || []
    webProvider.value = res.provider || props.providerLabel
  } catch (e) {
    if (e && e.name === 'AbortError') {
      webSearched.value = false
      emit('notify', 'Web search cancelled.')
    } else {
      webError.value = e.message
      webResults.value = []
    }
  } finally {
    clearSearchTimer()
    searchAbort = null
    searchingWeb.value = false
  }
}

async function importResult(item) {
  importingUrl.value = item.url
  importElapsed.value = 0
  clearImportTimer()
  importTimer = setInterval(() => {
    importElapsed.value += 1
  }, 1000)
  try {
    const res = await api.importURL(item.url)
    emit('imported', res)
  } catch (e) {
    emit('notify', `Import failed: ${e.message}`)
  } finally {
    clearImportTimer()
    importingUrl.value = ''
  }
}
</script>

<template>
  <section style="display:flex; flex-direction:column; gap:1.15rem;">
    <div>
      <h2 class="section-heading" style="margin:0 0 0.25rem;">Find by Ingredients</h2>
      <p class="muted" style="margin:0; font-size:0.9rem;">
        Enter what you have on hand to match recipes already in Culina and search the internet via <strong>{{ providerLabel }}</strong>.
      </p>
    </div>

    <div class="card search-panel">
      <form class="ing-input-row" @submit.prevent="addFromInput">
        <input
          v-model="entryText"
          placeholder="Add ingredients (comma-separated, e.g. chicken thighs, garlic, lemon, rice)"
          aria-label="On-hand ingredients"
        />
        <button type="submit" class="btn secondary small">+ Add</button>
        <button
          type="button"
          class="btn small"
          :disabled="searchingWeb || (!ingredients.length && !entryText.trim())"
          @click="searchInternet"
        >
          <span v-if="searchingWeb" class="spinner sm" aria-hidden="true"></span>
          <span>{{ searchingWeb ? `Searching (${searchElapsed}s)...` : 'Search Internet' }}</span>
        </button>
        <button v-if="ingredients.length || webResults.length" type="button" class="btn secondary small" @click="clearIngredients">
          Clear
        </button>
      </form>

      <div v-if="ingredients.length > 0" class="chip-row">
        <span v-for="(ing, idx) in ingredients" :key="ing + idx" class="ing-chip">
          {{ ing }}
          <button type="button" :aria-label="`Remove ${ing}`" @click="removeIngredient(idx)">&times;</button>
        </span>
      </div>

      <div class="filter-row">
        <label class="inline-field">
          <span class="muted">Style</span>
          <select v-model="style">
            <option value="">Any style</option>
            <option value="Dinner">Dinner</option>
            <option value="Quick (under 30 min)">Quick (under 30 min)</option>
            <option value="Soup &amp; Stew">Soup &amp; Stew</option>
            <option value="Meatless / Lenten">Meatless / Lenten</option>
            <option value="Breakfast">Breakfast</option>
            <option value="Baking &amp; Dessert">Baking &amp; Dessert</option>
            <option value="Salad">Salad</option>
          </select>
        </label>

        <label class="inline-field" style="flex:1 1 200px;">
          <span class="muted">Exclude</span>
          <input v-model="exclude" placeholder="Avoid / allergies, e.g. mushrooms, dairy" @change="refreshLocal" />
        </label>

        <label class="check-field">
          <input v-model="strictPantry" type="checkbox" />
          <span>Minimal extra ingredients</span>
        </label>

        <label class="check-field">
          <input v-model="includeYouTube" type="checkbox" />
          <span>Include YouTube videos</span>
        </label>
      </div>
    </div>

    <!-- Instant local matches -->
    <div v-if="localMatches.length > 0">
      <h3 class="sub-heading">Already in Your Recipe Book ({{ localMatches.length }})</h3>
      <div class="results-grid">
        <article
          v-for="m in localMatches"
          :key="'local-' + m.recipe.id"
          class="card match-card"
          @click="emit('open-recipe', m.recipe.id)"
        >
          <div style="display:flex; justify-content:space-between; align-items:flex-start; gap:0.5rem;">
            <h4 class="result-title">{{ m.recipe.name }}</h4>
            <span class="badge ok">Uses {{ m.match_count }}/{{ ingredients.length }}</span>
          </div>
          <div class="badge-row">
            <span v-for="ing in m.matched" :key="'lm-' + ing" class="badge ok">{{ ing }}</span>
          </div>
          <div v-if="m.missing.length > 0" class="muted" style="font-size:0.82rem;">
            Also needed: {{ m.missing.slice(0, 5).join(', ') }}<span v-if="m.missing.length > 5"> +{{ m.missing.length - 5 }} more</span>
          </div>
        </article>
      </div>
    </div>

    <!-- Live internet results -->
    <div v-if="searchingWeb" class="card loading-panel" role="status" aria-live="polite">
      <div class="loading-header">
        <div class="loading-title">
          <span class="spinner" aria-hidden="true"></span>
          <span>{{ searchPhase }}</span>
        </div>
        <div style="display:flex; align-items:center; gap:0.5rem;">
          <span class="badge warn" style="font-variant-numeric:tabular-nums;">{{ searchElapsed }}s elapsed</span>
          <button type="button" class="btn secondary small" @click="cancelWebSearch">Cancel</button>
        </div>
      </div>
      <div class="progress-bar" aria-hidden="true">
        <div class="progress-bar-indeterminate"></div>
      </div>
      <p class="muted" style="margin:0; font-size:0.84rem;">Web recipe searches usually take 10 to 30 seconds depending on the model.</p>
    </div>

    <div v-else-if="webError" class="card" style="border-color:rgba(212,93,93,0.5);">
      <div style="color:var(--red); font-size:0.9rem; white-space:pre-line;">{{ webError }}</div>
    </div>

    <div v-else-if="webSearched">
      <div style="display:flex; flex-wrap:wrap; justify-content:space-between; align-items:baseline; gap:0.5rem; margin-bottom:0.6rem;">
        <h3 class="sub-heading" style="margin:0;">Internet Results ({{ webResults.length }})</h3>
        <span v-if="webProvider" class="muted" style="font-size:0.8rem;">via {{ webProvider }}</span>
      </div>

      <div v-if="webResults.length === 0" class="empty-state">
        No matching web recipes were returned. Try fewer ingredients or uncheck "Minimal extra ingredients".
      </div>

      <div v-else class="results-grid">
        <article v-for="item in webResults" :key="item.url" class="card result-card">
          <div style="display:flex; flex-wrap:wrap; gap:0.35rem; align-items:center;">
            <span class="badge" :class="item.is_youtube ? 'yt-badge' : ''">{{ item.is_youtube ? 'YouTube' : item.source_name }}</span>
            <span v-if="item.estimated_time" class="badge">{{ item.estimated_time }}</span>
          </div>

          <h4 class="result-title">{{ item.title }}</h4>
          <p class="muted" style="margin:0; font-size:0.88rem; line-height:1.45;">{{ item.summary }}</p>

          <div v-if="item.matched_ingredients && item.matched_ingredients.length" class="badge-row">
            <span v-for="m in item.matched_ingredients" :key="'wm-' + m" class="badge ok">{{ m }}</span>
          </div>
          <div v-if="item.extra_ingredients && item.extra_ingredients.length" class="muted" style="font-size:0.8rem;">
            Also needed: {{ item.extra_ingredients.join(', ') }}
          </div>

          <div style="display:flex; flex-wrap:wrap; gap:0.45rem; margin-top:auto; padding-top:0.55rem; border-top:1px solid var(--border);">
            <button
              type="button"
              class="btn small"
              :disabled="importingUrl !== ''"
              @click="importResult(item)"
            >
              <span v-if="importingUrl === item.url" class="spinner sm" aria-hidden="true"></span>
              <span>{{ importingUrl === item.url ? `Importing (${importElapsed}s)...` : 'Import into Culina' }}</span>
            </button>
            <a :href="item.url" target="_blank" rel="noopener" class="btn secondary small">
              Open Source &nearr;
            </a>
          </div>
        </article>
      </div>
    </div>
  </section>
</template>

<style scoped>
.search-panel {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}
.ing-input-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.45rem;
}
.ing-input-row input {
  flex: 1 1 260px;
}
.chip-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem;
}
.ing-chip {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  background: var(--accent-soft);
  border: 1px solid rgba(212, 137, 66, 0.45);
  color: var(--accent);
  border-radius: 999px;
  padding: 0.2rem 0.6rem;
  font-size: 0.84rem;
  font-weight: 600;
}
.ing-chip button {
  background: none;
  border: none;
  color: var(--accent);
  cursor: pointer;
  padding: 0;
  font-size: 0.95rem;
  line-height: 1;
}
.filter-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.65rem 1rem;
  align-items: center;
  padding-top: 0.55rem;
  border-top: 1px dashed var(--border);
  font-size: 0.85rem;
}
.inline-field {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
}
.inline-field input {
  flex: 1;
  min-width: 150px;
}
.check-field {
  display: inline-flex;
  align-items: center;
  gap: 0.38rem;
  cursor: pointer;
}
.sub-heading {
  font-family: var(--serif);
  font-size: 1.18rem;
  margin: 0 0 0.6rem;
}
.results-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(290px, 100%), 1fr));
  gap: 0.9rem;
}
.match-card,
.result-card {
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
}
.match-card {
  cursor: pointer;
  transition: border-color 0.15s ease;
}
.match-card:hover {
  border-color: var(--accent);
}
.result-title {
  margin: 0;
  font-family: var(--serif);
  font-size: 1.06rem;
  line-height: 1.28;
}
.badge-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.28rem;
}
.yt-badge {
  background: rgba(185, 36, 36, 0.2);
  color: #f08f8f;
  border-color: rgba(185, 36, 36, 0.45);
}
</style>
