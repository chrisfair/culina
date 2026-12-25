<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { api } from '../api.js'
import { formatIngredient, formatQty } from '../format.js'

const props = defineProps({
  recipe: { type: Object, required: true },
  shoppingLists: { type: Array, default: () => [] },
})

const emit = defineEmits(['back', 'edit', 'delete', 'updated', 'add-to-shopping', 'start-timer', 'notify'])

const targetServings = ref(props.recipe.servings || 4)
const checkedIngs = ref({})
const checkedSteps = ref({})
const selectedListId = ref(props.shoppingLists[0]?.id || 0)
const cookMode = ref(false)
const cookStepIdx = ref(0)
const fileInput = ref(null)

watch(() => props.recipe, (r) => {
  targetServings.value = r.servings || 4
  checkedIngs.value = {}
  checkedSteps.value = {}
  cookStepIdx.value = 0
})

watch(() => props.shoppingLists, (lists) => {
  if (!selectedListId.value && lists.length) selectedListId.value = lists[0].id
}, { immediate: true })

const scaleFactor = computed(() => {
  const base = props.recipe.servings || 4
  return base > 0 ? targetServings.value / base : 1
})

function setMultiplier(mult) {
  const base = props.recipe.servings || 4
  targetServings.value = Math.max(0.5, Number((base * mult).toFixed(2)))
}

async function setRating(stars) {
  const next = props.recipe.rating === stars ? 0 : stars
  const updated = await api.updateRecipe(props.recipe.id, { ...props.recipe, rating: next })
  emit('updated', updated)
}

async function toggleFav() {
  const updated = await api.updateRecipe(props.recipe.id, { ...props.recipe, favorite: !props.recipe.favorite })
  emit('updated', updated)
}

async function markCooked() {
  const updated = await api.markCooked(props.recipe.id)
  emit('updated', updated)
  emit('notify', `Marked cooked (${updated.cook_count} total).`)
}

async function onUploadPhoto(ev) {
  const file = ev.target.files?.[0]
  if (!file) return
  try {
    const res = await api.uploadImage(props.recipe.id, file)
    emit('updated', { ...props.recipe, image_path: res.image_path })
    emit('notify', 'Photo updated.')
  } catch (e) {
    emit('notify', e.message)
  } finally {
    ev.target.value = ''
  }
}

function printRecipe() {
  window.print()
}

function confirmDelete() {
  if (window.confirm(`Delete "${props.recipe.name}"?`)) {
    emit('delete', props.recipe.id)
  }
}

function onKeydown(e) {
  if (!cookMode.value) return
  if (e.key === 'Escape') cookMode.value = false
  else if (e.key === 'ArrowRight' && cookStepIdx.value < props.recipe.steps.length - 1) cookStepIdx.value++
  else if (e.key === 'ArrowLeft' && cookStepIdx.value > 0) cookStepIdx.value--
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <article class="detail-wrap">
    <div class="toolbar no-print">
      <button class="btn secondary small" @click="emit('back')">&larr; Back</button>
      <div style="display:flex; flex-wrap:wrap; gap:0.4rem;">
        <button class="btn small" @click="cookMode = true; cookStepIdx = 0">Cook Mode</button>
        <button class="btn secondary small" @click="markCooked">I Made This</button>
        <button class="btn secondary small" @click="emit('edit', recipe)">Edit</button>
        <a class="btn secondary small" :href="`/api/recipes/${recipe.id}/export?format=md`" download>Export .md</a>
        <a class="btn secondary small" :href="`/api/recipes/${recipe.id}/export?format=cook`" download>Export .cook</a>
        <button class="btn secondary small" @click="printRecipe">Print</button>
        <button class="btn danger small" @click="confirmDelete">Delete</button>
      </div>
    </div>

    <div class="card detail-hero">
      <div class="hero-media">
        <img v-if="recipe.image_path" :src="`/images/${recipe.image_path}`" :alt="recipe.name" />
        <div v-else class="hero-placeholder">{{ (recipe.name || '?').slice(0, 1).toUpperCase() }}</div>
        <button type="button" class="btn secondary small no-print photo-btn" @click="fileInput?.click()">
          {{ recipe.image_path ? 'Change photo' : 'Add photo' }}
        </button>
        <input ref="fileInput" type="file" accept="image/*" style="display:none" @change="onUploadPhoto" />
      </div>

      <div class="hero-info">
        <div style="display:flex; flex-wrap:wrap; gap:0.4rem; align-items:center; margin-bottom:0.35rem;">
          <span v-if="recipe.source_type === 'youtube'" class="badge warn">YouTube</span>
          <span v-else-if="recipe.source_type === 'web'" class="badge">Web</span>
          <span v-for="c in recipe.categories" :key="c" class="badge">{{ c }}</span>
        </div>

        <h1 style="margin:0 0 0.45rem; font-family:var(--serif); font-size:1.85rem; line-height:1.18;">{{ recipe.name }}</h1>
        <p v-if="recipe.description" class="muted" style="margin:0 0 0.75rem;">{{ recipe.description }}</p>

        <div class="stats-row">
          <div v-if="recipe.prep_time"><span class="stat-k">Prep</span> {{ recipe.prep_time }}</div>
          <div v-if="recipe.cook_time"><span class="stat-k">Cook</span> {{ recipe.cook_time }}</div>
          <div v-if="recipe.total_time"><span class="stat-k">Total</span> {{ recipe.total_time }}</div>
          <div><span class="stat-k">Yield</span> {{ formatQty(targetServings) }} {{ recipe.servings_unit || 'servings' }}</div>
          <div v-if="recipe.cook_count > 0"><span class="stat-k">Made</span> {{ recipe.cook_count }}&times;</div>
        </div>

        <div class="no-print" style="display:flex; flex-wrap:wrap; align-items:center; gap:0.75rem; margin-top:0.85rem;">
          <div style="display:inline-flex; gap:0.15rem;" aria-label="Rating">
            <button
              v-for="s in 5"
              :key="s"
              type="button"
              class="star-btn"
              :class="{ filled: s <= recipe.rating }"
              :aria-label="`Rate ${s} stars`"
              @click="setRating(s)"
            >★</button>
          </div>
          <button type="button" class="btn secondary small" @click="toggleFav">
            {{ recipe.favorite ? '★ Favorited' : '☆ Favorite' }}
          </button>
          <a v-if="recipe.source_url" :href="recipe.source_url" target="_blank" rel="noopener" style="font-size:0.86rem;">
            {{ recipe.youtube_channel ? `${recipe.youtube_channel} (Source)` : 'Original Source' }} &nearr;
          </a>
        </div>

        <div v-if="recipe.tags && recipe.tags.length" style="display:flex; flex-wrap:wrap; gap:0.3rem; margin-top:0.8rem;">
          <span v-for="t in recipe.tags" :key="t" class="badge">#{{ t }}</span>
        </div>
      </div>
    </div>

    <div class="detail-cols">
      <section class="card">
        <div style="display:flex; flex-wrap:wrap; justify-content:space-between; align-items:center; gap:0.5rem; margin-bottom:0.75rem;">
          <h2 style="margin:0; font-family:var(--serif); font-size:1.3rem;">Ingredients</h2>
          <div class="no-print" style="display:flex; flex-wrap:wrap; gap:0.28rem; align-items:center;">
            <button class="chip" :class="{ active: Math.abs(scaleFactor - 0.5) < 0.01 }" @click="setMultiplier(0.5)">1/2&times;</button>
            <button class="chip" :class="{ active: Math.abs(scaleFactor - 1) < 0.01 }" @click="setMultiplier(1)">1&times;</button>
            <button class="chip" :class="{ active: Math.abs(scaleFactor - 2) < 0.01 }" @click="setMultiplier(2)">2&times;</button>
            <button class="chip" :class="{ active: Math.abs(scaleFactor - 3) < 0.01 }" @click="setMultiplier(3)">3&times;</button>
          </div>
        </div>

        <div class="no-print" style="display:flex; align-items:center; gap:0.45rem; margin-bottom:0.85rem;">
          <button class="btn secondary small" @click="targetServings = Math.max(0.5, Number((targetServings - 1).toFixed(2)))">&minus;</button>
          <span style="min-width:6rem; text-align:center; font-size:0.88rem;">
            {{ formatQty(targetServings) }} {{ recipe.servings_unit || 'servings' }}
          </span>
          <button class="btn secondary small" @click="targetServings = Number((targetServings + 1).toFixed(2))">+</button>
        </div>

        <ul class="ing-list">
          <li v-for="(ing, idx) in recipe.ingredients" :key="ing.id || idx" :class="{ checked: checkedIngs[idx] }">
            <div v-if="ing.section && (idx === 0 || recipe.ingredients[idx - 1].section !== ing.section)" class="subhead">{{ ing.section }}</div>
            <label>
              <input v-model="checkedIngs[idx]" type="checkbox" class="no-print" />
              <span>{{ formatIngredient(ing, scaleFactor) }}</span>
            </label>
          </li>
        </ul>

        <div class="no-print" style="display:flex; flex-wrap:wrap; gap:0.45rem; margin-top:1rem; padding-top:0.85rem; border-top:1px solid var(--border);">
          <select v-if="shoppingLists.length > 1" v-model.number="selectedListId" aria-label="Target shopping list">
            <option v-for="l in shoppingLists" :key="l.id" :value="l.id">{{ l.name }}</option>
          </select>
          <button class="btn small" @click="emit('add-to-shopping', recipe.id, targetServings, selectedListId)">
            Add to Shopping List
          </button>
        </div>
      </section>

      <section class="card">
        <h2 style="margin:0 0 0.85rem; font-family:var(--serif); font-size:1.3rem;">Instructions</h2>
        <ol class="step-list">
          <li v-for="(st, idx) in recipe.steps" :key="st.id || idx" :class="{ checked: checkedSteps[idx] }">
            <div v-if="st.section && (idx === 0 || recipe.steps[idx - 1].section !== st.section)" class="subhead">{{ st.section }}</div>
            <div class="step-body" @click="checkedSteps[idx] = !checkedSteps[idx]">
              <strong v-if="st.title">{{ st.title }}: </strong>{{ st.instruction }}
            </div>
            <button
              v-if="st.timer_minutes > 0"
              type="button"
              class="btn secondary small no-print"
              style="margin-top:0.4rem;"
              @click.stop="emit('start-timer', st.title || `Step ${idx + 1}`, st.timer_minutes)"
            >Start {{ st.timer_minutes }} min timer</button>
          </li>
        </ol>

        <div v-if="recipe.notes" style="margin-top:1.25rem; padding-top:0.85rem; border-top:1px solid var(--border);">
          <h3 style="margin:0 0 0.35rem; font-family:var(--serif); font-size:1.08rem; color:var(--accent);">Notes</h3>
          <p style="margin:0; white-space:pre-line;">{{ recipe.notes }}</p>
        </div>
      </section>
    </div>

    <!-- Step-by-step Cook Mode overlay -->
    <div v-if="cookMode" class="cook-overlay no-print" role="dialog" aria-modal="true" aria-label="Cook mode">
      <div class="cook-head">
        <div>
          <div class="muted" style="font-size:0.85rem;">{{ recipe.name }}</div>
          <strong>Step {{ cookStepIdx + 1 }} of {{ recipe.steps.length }}</strong>
        </div>
        <button class="btn secondary small" @click="cookMode = false">Exit Cook Mode</button>
      </div>
      <div class="cook-main">
        <template v-if="recipe.steps[cookStepIdx]">
          <div v-if="recipe.steps[cookStepIdx].title" class="cook-title">{{ recipe.steps[cookStepIdx].title }}</div>
          <p class="cook-instruction">{{ recipe.steps[cookStepIdx].instruction }}</p>
          <button
            v-if="recipe.steps[cookStepIdx].timer_minutes > 0"
            class="btn"
            style="margin-top:1.25rem;"
            @click="emit('start-timer', recipe.steps[cookStepIdx].title || `Step ${cookStepIdx + 1}`, recipe.steps[cookStepIdx].timer_minutes)"
          >Start {{ recipe.steps[cookStepIdx].timer_minutes }} min timer</button>
        </template>
      </div>
      <div class="cook-foot">
        <button class="btn secondary" :disabled="cookStepIdx === 0" @click="cookStepIdx--">&larr; Previous</button>
        <button class="btn" :disabled="cookStepIdx >= recipe.steps.length - 1" @click="cookStepIdx++">Next Step &rarr;</button>
      </div>
    </div>
  </article>
</template>

<style scoped>
.detail-hero {
  display: grid;
  grid-template-columns: minmax(0, 320px) minmax(0, 1fr);
  gap: 1.25rem;
  margin-bottom: 1rem;
}
.hero-media {
  position: relative;
  border-radius: 10px;
  overflow: hidden;
  background: var(--surface-2);
  aspect-ratio: 4 / 3;
}
.hero-media img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}
.hero-placeholder {
  width: 100%;
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-family: var(--serif);
  font-size: 3rem;
  color: var(--muted);
}
.photo-btn {
  position: absolute;
  bottom: 0.5rem;
  right: 0.5rem;
}
.stats-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.65rem 1.25rem;
  font-size: 0.9rem;
}
.stat-k {
  color: var(--muted);
  text-transform: uppercase;
  font-size: 0.72rem;
  letter-spacing: 0.06em;
  margin-right: 0.2rem;
}
.star-btn {
  background: transparent;
  border: none;
  font-size: 1.25rem;
  cursor: pointer;
  color: var(--border);
  padding: 0 0.08rem;
}
.star-btn.filled {
  color: var(--accent);
}
.detail-cols {
  display: grid;
  grid-template-columns: minmax(0, 360px) minmax(0, 1fr);
  gap: 1rem;
  align-items: start;
}
.ing-list {
  list-style: none;
  padding: 0;
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
}
.ing-list label {
  display: flex;
  align-items: flex-start;
  gap: 0.5rem;
  cursor: pointer;
}
.ing-list li.checked label span {
  text-decoration: line-through;
  color: var(--muted);
}
.step-list {
  margin: 0;
  padding-left: 1.4rem;
  display: flex;
  flex-direction: column;
  gap: 0.95rem;
}
.step-body {
  cursor: pointer;
  line-height: 1.62;
}
.step-list li.checked .step-body {
  text-decoration: line-through;
  color: var(--muted);
}
.subhead {
  font-weight: 700;
  color: var(--accent);
  font-size: 0.82rem;
  text-transform: uppercase;
  letter-spacing: 0.06em;
  margin: 0.45rem 0 0.2rem;
}
.cook-overlay {
  position: fixed;
  inset: 0;
  z-index: 80;
  background: var(--bg);
  display: flex;
  flex-direction: column;
  padding: 1.25rem clamp(1rem, 5vw, 4rem);
}
.cook-head,
.cook-foot {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 0.75rem;
}
.cook-main {
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: center;
  max-width: 780px;
  margin: 0 auto;
  width: 100%;
}
.cook-title {
  color: var(--accent);
  font-family: var(--serif);
  font-size: 1.25rem;
  margin-bottom: 0.5rem;
}
.cook-instruction {
  font-family: var(--serif);
  font-size: clamp(1.35rem, 3vw, 2.15rem);
  line-height: 1.42;
  margin: 0;
}
@media (max-width: 860px) {
  .detail-hero,
  .detail-cols {
    grid-template-columns: 1fr;
  }
}
</style>
