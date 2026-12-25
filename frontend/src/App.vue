<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { api } from './api.js'
import { formatTimer } from './format.js'
import RecipeGrid from './components/RecipeGrid.vue'
import RecipeDetail from './components/RecipeDetail.vue'
import RecipeEditor from './components/RecipeEditor.vue'
import ImportModal from './components/ImportModal.vue'
import MealPlanner from './components/MealPlanner.vue'
import ShoppingList from './components/ShoppingList.vue'
import SettingsView from './components/SettingsView.vue'
import IngredientSearch from './components/IngredientSearch.vue'

const ZOOM_STEPS = [85, 90, 100, 110, 120, 135, 150, 175, 200]

const view = ref('recipes') // recipes | detail | editor | planner | shopping | settings
const recipes = ref([])
const meta = ref({ data_dir: '', exports_dir: '', recipe_count: 0, unchecked_items: 0, categories: [], tags: [], tools: { agy: {}, yt_dlp: {} }, lan: { running: false, port: 8765, urls: [] } })
const settings = ref({ ai_provider: 'agy', agy_path: '', agy_model: '', gemini_api_key: '', gemini_model: 'gemini-2.5-flash', gemini_direct_video: true, theme: 'auto', text_scale: 100, lan_enabled: false, lan_port: 8765 })
const shoppingLists = ref([])

const searchQuery = ref('')
const activeCategory = ref('')
const activeTag = ref('')
const activeSource = ref('')
const favoritesOnly = ref(false)
const sortBy = ref('newest')

const selectedRecipe = ref(null)
const editingDraft = ref(null)
const showImport = ref(false)
const importInitialTab = ref('youtube')

const toastMsg = ref('')
let toastTimer = null

const timers = ref([])
let timerInterval = null
let audioCtx = null

function notify(msg) {
  toastMsg.value = msg
  if (toastTimer) clearTimeout(toastTimer)
  toastTimer = setTimeout(() => { toastMsg.value = '' }, 3200)
}

function applyThemeAndScale() {
  const root = document.documentElement
  if (settings.value.theme === 'dark' || settings.value.theme === 'light') {
    root.setAttribute('data-theme', settings.value.theme)
  } else {
    root.removeAttribute('data-theme')
  }
  root.style.fontSize = `${settings.value.text_scale || 100}%`
}

async function stepZoom(delta) {
  const cur = settings.value.text_scale || 100
  let next = cur
  if (delta > 0) next = ZOOM_STEPS.find((z) => z > cur) ?? ZOOM_STEPS[ZOOM_STEPS.length - 1]
  else next = [...ZOOM_STEPS].reverse().find((z) => z < cur) ?? ZOOM_STEPS[0]
  settings.value.text_scale = next
  applyThemeAndScale()
  await api.saveSettings(settings.value).catch(() => {})
}

async function resetZoom() {
  settings.value.text_scale = 100
  applyThemeAndScale()
  await api.saveSettings(settings.value).catch(() => {})
}

async function cycleTheme() {
  const order = ['auto', 'dark', 'light']
  const idx = order.indexOf(settings.value.theme)
  settings.value.theme = order[(idx + 1) % order.length]
  applyThemeAndScale()
  await api.saveSettings(settings.value).catch(() => {})
}

function themeLabel() {
  if (settings.value.theme === 'dark') return 'Dark'
  if (settings.value.theme === 'light') return 'Light'
  return 'Auto'
}

async function loadMeta() {
  meta.value = await api.meta()
}

async function loadRecipes() {
  recipes.value = await api.listRecipes({
    q: searchQuery.value.trim(),
    category: activeCategory.value,
    tag: activeTag.value,
    source_type: activeSource.value,
    favorite: favoritesOnly.value,
    sort: sortBy.value,
  })
}

async function loadShoppingLists() {
  shoppingLists.value = await api.listShoppingLists()
}

async function refreshAll() {
  await Promise.all([loadMeta(), loadRecipes(), loadShoppingLists()])
}

function clearFilters() {
  searchQuery.value = ''
  activeCategory.value = ''
  activeTag.value = ''
  activeSource.value = ''
  favoritesOnly.value = false
}

function selectCategory(cat) {
  activeCategory.value = activeCategory.value === cat ? '' : cat
  view.value = 'recipes'
  loadRecipes()
}

function selectTag(tag) {
  activeTag.value = activeTag.value === tag ? '' : tag
  view.value = 'recipes'
  loadRecipes()
}

async function openRecipe(id) {
  selectedRecipe.value = await api.getRecipe(id)
  view.value = 'detail'
}

async function openRandom() {
  try {
    selectedRecipe.value = await api.randomRecipe()
    view.value = 'detail'
  } catch (e) {
    notify(e.message)
  }
}

function startNewRecipe() {
  editingDraft.value = {
    name: '',
    description: '',
    servings: 4,
    servings_unit: 'servings',
    prep_time: '',
    cook_time: '',
    total_time: '',
    source_url: '',
    source_type: 'manual',
    youtube_channel: '',
    rating: 0,
    favorite: false,
    notes: '',
    categories: [],
    tags: [],
    ingredients: [{ raw_text: '', item: '', section: '', unit: '', note: '' }],
    steps: [{ instruction: '', section: '', title: '', timer_minutes: 0 }],
  }
  view.value = 'editor'
}

function editRecipe(r) {
  editingDraft.value = JSON.parse(JSON.stringify(r))
  view.value = 'editor'
}

function onImported(result) {
  showImport.value = false
  editingDraft.value = JSON.parse(JSON.stringify(result.recipe))
  view.value = 'editor'
  notify(`Extracted via ${result.provider}. Review and save.`)
}

async function onSaveRecipe(draft) {
  try {
    let saved
    if (draft.id) saved = await api.updateRecipe(draft.id, draft)
    else saved = await api.createRecipe(draft)
    selectedRecipe.value = saved
    view.value = 'detail'
    await refreshAll()
    notify(draft.id ? 'Recipe updated.' : 'Recipe saved.')
  } catch (e) {
    notify(e.message)
  }
}

async function onDeleteRecipe(id) {
  await api.deleteRecipe(id)
  selectedRecipe.value = null
  view.value = 'recipes'
  await refreshAll()
  notify('Recipe deleted.')
}

async function onToggleFavorite(r) {
  const updated = await api.updateRecipe(r.id, { ...r, favorite: !r.favorite })
  if (selectedRecipe.value && selectedRecipe.value.id === r.id) selectedRecipe.value = updated
  await loadRecipes()
}

async function onRecipeUpdated(updated) {
  selectedRecipe.value = updated
  await refreshAll()
}

async function onSendToShopping(recipeId, servings, listId) {
  let targetId = listId
  if (!targetId) {
    if (!shoppingLists.value.length) await loadShoppingLists()
    targetId = shoppingLists.value[0]?.id
  }
  if (!targetId) return
  const res = await api.addRecipeToShoppingList(targetId, recipeId, servings)
  await Promise.all([loadMeta(), loadShoppingLists()])
  notify(`Added ${res.added} ingredients to shopping list.`)
}

async function onSaveSettings(nextSettings) {
  settings.value = await api.saveSettings(nextSettings)
  applyThemeAndScale()
  await loadMeta()
  notify('Settings saved.')
}

function playChime() {
  try {
    const AC = window.AudioContext || window.webkitAudioContext
    if (!AC) return
    if (!audioCtx) audioCtx = new AC()
    if (audioCtx.state === 'suspended') audioCtx.resume().catch(() => {})
    const now = audioCtx.currentTime
    ;[523.25, 659.25, 783.99].forEach((freq, i) => {
      const osc = audioCtx.createOscillator()
      const gain = audioCtx.createGain()
      osc.type = 'sine'
      osc.frequency.setValueAtTime(freq, now + i * 0.16)
      gain.gain.setValueAtTime(0.001, now + i * 0.16)
      gain.gain.exponentialRampToValueAtTime(0.14, now + i * 0.16 + 0.03)
      gain.gain.exponentialRampToValueAtTime(0.0001, now + i * 0.16 + 0.7)
      osc.connect(gain)
      gain.connect(audioCtx.destination)
      osc.start(now + i * 0.16)
      osc.stop(now + i * 0.16 + 0.75)
    })
  } catch {}
}

function startTimer(label, minutes) {
  if (!minutes || minutes <= 0) return
  timers.value.push({
    id: Date.now() + Math.random(),
    label,
    remaining: Math.round(minutes * 60),
    done: false,
  })
  notify(`Timer started: ${label} (${minutes} min)`)
}

function dismissTimer(id) {
  timers.value = timers.value.filter((t) => t.id !== id)
}

const activeFilterCount = computed(() =>
  [searchQuery.value.trim(), activeCategory.value, activeTag.value, activeSource.value, favoritesOnly.value ? '1' : ''].filter(Boolean).length
)

onMounted(async () => {
  try {
    settings.value = await api.getSettings()
  } catch {}
  applyThemeAndScale()
  await refreshAll().catch((e) => notify(e.message))

  timerInterval = setInterval(() => {
    for (const t of timers.value) {
      if (t.done) continue
      if (t.remaining > 1) {
        t.remaining -= 1
      } else {
        t.remaining = 0
        t.done = true
        playChime()
        notify(`Timer done: ${t.label}`)
      }
    }
  }, 1000)
})

onBeforeUnmount(() => {
  if (timerInterval) clearInterval(timerInterval)
  if (toastTimer) clearTimeout(toastTimer)
})
</script>

<template>
  <div class="app-shell">
    <header class="topbar no-print">
      <div class="brand" @click="view = 'recipes'; clearFilters(); loadRecipes()">
        <svg width="28" height="28" viewBox="0 0 128 128" aria-hidden="true">
          <rect x="6" y="6" width="116" height="116" rx="26" fill="#231c17" stroke="#d08a42" stroke-width="6" />
          <path d="M30 66h68c0 22-14 36-34 36S30 88 30 66z" fill="#d08a42" />
          <path d="M24 62h80" stroke="#f0c896" stroke-width="8" stroke-linecap="round" />
          <path d="M46 46c0-9 8-11 8-20M64 46c0-9 8-11 8-20M82 46c0-9 8-11 8-20" fill="none" stroke="#f0c896" stroke-width="6" stroke-linecap="round" />
        </svg>
        <h1>Culina</h1>
      </div>

      <div class="topbar-search">
        <input
          v-model="searchQuery"
          type="search"
          placeholder="Search recipes, ingredients, tags..."
          aria-label="Search recipes"
          @input="view = 'recipes'; loadRecipes()"
        />
      </div>

      <div class="topbar-actions">
        <button
          v-if="meta.lan?.running"
          type="button"
          class="badge ok"
          style="cursor:pointer;"
          title="LAN sharing is active. Click to manage."
          @click="view = 'settings'; loadMeta()"
        >LAN: On</button>
        <button class="btn secondary small" @click="importInitialTab = 'youtube'; showImport = true">Import URL / YouTube</button>
        <button class="btn small" @click="startNewRecipe">+ New Recipe</button>
        <div class="zoom-group" role="group" aria-label="Text size">
          <button type="button" :disabled="settings.text_scale <= ZOOM_STEPS[0]" title="Smaller text" @click="stepZoom(-1)">A&minus;</button>
          <button type="button" class="zoom-pct" title="Reset text size" @click="resetZoom">{{ settings.text_scale }}%</button>
          <button type="button" :disabled="settings.text_scale >= ZOOM_STEPS[ZOOM_STEPS.length - 1]" title="Larger text" @click="stepZoom(1)">A+</button>
        </div>
        <button class="btn secondary small" title="Toggle color theme" @click="cycleTheme">{{ themeLabel() }}</button>
      </div>
    </header>

    <div class="workspace">
      <aside class="sidebar no-print">
        <nav class="nav-list" aria-label="Main navigation">
          <button class="nav-item" :class="{ active: view === 'recipes' || view === 'detail' || view === 'editor' }" @click="view = 'recipes'; loadRecipes()">
            <span>Recipes</span>
            <span class="nav-count">{{ meta.recipe_count }}</span>
          </button>
          <button class="nav-item" :class="{ active: view === 'ingredients' }" @click="view = 'ingredients'">
            <span>Find by Ingredients</span>
          </button>
          <button class="nav-item" :class="{ active: view === 'planner' }" @click="view = 'planner'">
            <span>Meal Planner</span>
          </button>
          <button class="nav-item" :class="{ active: view === 'shopping' }" @click="view = 'shopping'; loadShoppingLists()">
            <span>Shopping List</span>
            <span v-if="meta.unchecked_items > 0" class="nav-count">{{ meta.unchecked_items }}</span>
          </button>
          <button class="nav-item" :class="{ active: view === 'settings' }" @click="view = 'settings'; loadMeta()">
            <span>Settings</span>
          </button>
        </nav>

        <div v-if="meta.categories.length > 0">
          <div class="sidebar-section-label">Categories</div>
          <div class="chip-list">
            <button
              v-for="c in meta.categories"
              :key="'cat-' + c.name"
              class="chip"
              :class="{ active: activeCategory === c.name }"
              @click="selectCategory(c.name)"
            >{{ c.name }} ({{ c.count }})</button>
          </div>
        </div>

        <div v-if="meta.tags.length > 0">
          <div class="sidebar-section-label">Tags</div>
          <div class="chip-list">
            <button
              v-for="tg in meta.tags.slice(0, 18)"
              :key="'tag-' + tg.name"
              class="chip"
              :class="{ active: activeTag === tg.name }"
              @click="selectTag(tg.name)"
            >{{ tg.name }}</button>
          </div>
        </div>
      </aside>

      <main class="content">
        <RecipeGrid
          v-if="view === 'recipes'"
          :recipes="recipes"
          :active-filter-count="activeFilterCount"
          v-model:sort-by="sortBy"
          v-model:favorites-only="favoritesOnly"
          v-model:active-source="activeSource"
          @open="openRecipe"
          @toggle-favorite="onToggleFavorite"
          @random="openRandom"
          @clear-filters="clearFilters(); loadRecipes()"
          @reload="loadRecipes"
          @import="importInitialTab = 'youtube'; showImport = true"
          @create="startNewRecipe"
        />

        <RecipeDetail
          v-else-if="view === 'detail' && selectedRecipe"
          :recipe="selectedRecipe"
          :shopping-lists="shoppingLists"
          @back="view = 'recipes'; loadRecipes()"
          @edit="editRecipe"
          @delete="onDeleteRecipe"
          @updated="onRecipeUpdated"
          @add-to-shopping="onSendToShopping"
          @start-timer="startTimer"
          @notify="notify"
        />

        <RecipeEditor
          v-else-if="view === 'editor' && editingDraft"
          :initial="editingDraft"
          @save="onSaveRecipe"
          @cancel="editingDraft.id ? openRecipe(editingDraft.id) : (view = 'recipes')"
        />

        <MealPlanner
          v-else-if="view === 'planner'"
          :recipes="recipes"
          :shopping-lists="shoppingLists"
          @open-recipe="openRecipe"
          @sent-to-shopping="refreshAll(); notify('Week ingredients sent to shopping list.')"
          @notify="notify"
        />

        <IngredientSearch
          v-else-if="view === 'ingredients'"
          :provider-label="settings.ai_provider === 'gemini_api' ? `Gemini API (${settings.gemini_model})` : 'Antigravity CLI (agy)'"
          @open-recipe="openRecipe"
          @imported="onImported"
          @notify="notify"
        />

        <ShoppingList
          v-else-if="view === 'shopping'"
          :lists="shoppingLists"
          @changed="loadMeta(); loadShoppingLists()"
          @notify="notify"
        />

        <SettingsView
          v-else-if="view === 'settings'"
          :settings="settings"
          :meta="meta"
          @save="onSaveSettings"
          @lan-changed="loadMeta(); api.getSettings().then(s => settings = s).catch(() => {})"
          @restored="refreshAll(); notify('Backup restored.')"
          @notify="notify"
        />
      </main>
    </div>

    <ImportModal
      v-if="showImport"
      :initial-tab="importInitialTab"
      :provider-label="settings.ai_provider === 'gemini_api' ? `Gemini API (${settings.gemini_model})` : 'Antigravity CLI (agy)'"
      @close="showImport = false"
      @imported="onImported"
    />

    <div v-if="timers.length > 0" class="timer-dock" aria-live="polite">
      <div v-for="t in timers" :key="t.id" class="timer-pill" :class="{ done: t.done }">
        <div>
          <div style="font-weight: 600;">{{ t.label }}</div>
          <div class="muted" style="font-variant-numeric: tabular-nums;">{{ t.done ? 'Done' : formatTimer(t.remaining) }}</div>
        </div>
        <button class="btn secondary small" @click="dismissTimer(t.id)">{{ t.done ? 'OK' : 'Stop' }}</button>
      </div>
    </div>

    <div v-if="toastMsg" class="toast" role="status">{{ toastMsg }}</div>
  </div>
</template>
