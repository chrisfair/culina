<script setup>
import { ref } from 'vue'

const props = defineProps({
  initial: { type: Object, required: true },
})

const emit = defineEmits(['save', 'cancel'])

const form = ref(JSON.parse(JSON.stringify(props.initial)))
if (!form.value.ingredients || !form.value.ingredients.length) {
  form.value.ingredients = [{ raw_text: '', item: '', section: '', unit: '', note: '' }]
}
if (!form.value.steps || !form.value.steps.length) {
  form.value.steps = [{ instruction: '', section: '', title: '', timer_minutes: 0 }]
}

const categoriesText = ref((form.value.categories || []).join(', '))
const tagsText = ref((form.value.tags || []).join(', '))
const bulkText = ref('')
const showBulk = ref(false)

function addIngredient() {
  form.value.ingredients.push({ raw_text: '', item: '', section: '', unit: '', note: '' })
}

function removeIngredient(idx) {
  form.value.ingredients.splice(idx, 1)
}

function applyBulkIngredients() {
  const lines = bulkText.value
    .split('\n')
    .map((l) => l.replace(/^[-*•]\s*/, '').trim())
    .filter(Boolean)
  if (!lines.length) return
  const existing = form.value.ingredients.filter((i) => (i.raw_text || i.item || '').trim() !== '')
  for (const raw of lines) {
    existing.push({ raw_text: raw, item: '', section: '', unit: '', note: '' })
  }
  form.value.ingredients = existing
  bulkText.value = ''
  showBulk.value = false
}

function addStep() {
  form.value.steps.push({ instruction: '', section: '', title: '', timer_minutes: 0 })
}

function removeStep(idx) {
  form.value.steps.splice(idx, 1)
}

function submit() {
  if (!form.value.name.trim()) return
  form.value.categories = categoriesText.value.split(',').map((s) => s.trim()).filter(Boolean)
  form.value.tags = tagsText.value.split(',').map((s) => s.trim()).filter(Boolean)
  form.value.servings = Number(form.value.servings) || 4
  form.value.ingredients = form.value.ingredients
    .filter((i) => (i.raw_text || i.item || '').trim() !== '')
    .map((i) => ({ ...i, raw_text: i.raw_text || i.item }))
  form.value.steps = form.value.steps
    .filter((s) => (s.instruction || '').trim() !== '')
    .map((s) => ({ ...s, timer_minutes: Number(s.timer_minutes) || 0 }))
  emit('save', form.value)
}
</script>

<template>
  <form class="card" @submit.prevent="submit">
    <div class="toolbar">
      <h2 class="section-heading" style="margin:0;">{{ form.id ? 'Edit Recipe' : 'New Recipe' }}</h2>
      <div style="display:flex; gap:0.45rem;">
        <button type="button" class="btn secondary small" @click="emit('cancel')">Cancel</button>
        <button type="submit" class="btn small">Save Recipe</button>
      </div>
    </div>

    <div class="editor-grid">
      <label class="field span-2">
        <span>Title</span>
        <input v-model="form.name" required placeholder="e.g. Cast Iron Skillet Chicken" />
      </label>
      <label class="field span-2">
        <span>Description</span>
        <textarea v-model="form.description" rows="2" placeholder="Short summary"></textarea>
      </label>
      <label class="field">
        <span>Servings</span>
        <input v-model.number="form.servings" type="number" step="0.5" min="0.5" />
      </label>
      <label class="field">
        <span>Yield unit</span>
        <input v-model="form.servings_unit" placeholder="servings, loaves, cookies" />
      </label>
      <label class="field">
        <span>Prep time</span>
        <input v-model="form.prep_time" placeholder="15 min" />
      </label>
      <label class="field">
        <span>Cook time</span>
        <input v-model="form.cook_time" placeholder="30 min" />
      </label>
      <label class="field">
        <span>Total time</span>
        <input v-model="form.total_time" placeholder="45 min" />
      </label>
      <label class="field">
        <span>Source URL</span>
        <input v-model="form.source_url" placeholder="https://..." />
      </label>
      <label class="field">
        <span>Categories (comma-separated)</span>
        <input v-model="categoriesText" placeholder="Dinner, Soup" />
      </label>
      <label class="field">
        <span>Tags (comma-separated)</span>
        <input v-model="tagsText" placeholder="weeknight, garlic, italian" />
      </label>
    </div>

    <div style="margin-top:1.25rem;">
      <div class="toolbar" style="margin-bottom:0.5rem;">
        <h3 style="margin:0; font-family:var(--serif);">Ingredients</h3>
        <div style="display:flex; gap:0.4rem;">
          <button type="button" class="btn secondary small" @click="showBulk = !showBulk">Paste bulk list</button>
          <button type="button" class="btn secondary small" @click="addIngredient">+ Add row</button>
        </div>
      </div>

      <div v-if="showBulk" style="margin-bottom:0.75rem; display:flex; flex-direction:column; gap:0.4rem;">
        <textarea v-model="bulkText" rows="5" placeholder="One ingredient per line, e.g.&#10;1 1/2 cups flour&#10;1 tsp salt"></textarea>
        <div>
          <button type="button" class="btn small" @click="applyBulkIngredients">Parse &amp; Append</button>
        </div>
      </div>

      <div class="rows">
        <div v-for="(ing, idx) in form.ingredients" :key="idx" class="ing-row">
          <input v-model="ing.raw_text" placeholder="e.g. 2 cloves garlic, minced" aria-label="Ingredient" />
          <input v-model="ing.section" placeholder="Section (optional)" style="max-width:170px;" aria-label="Section" />
          <button type="button" class="btn danger small" @click="removeIngredient(idx)">&times;</button>
        </div>
      </div>
    </div>

    <div style="margin-top:1.25rem;">
      <div class="toolbar" style="margin-bottom:0.5rem;">
        <h3 style="margin:0; font-family:var(--serif);">Instructions</h3>
        <button type="button" class="btn secondary small" @click="addStep">+ Add step</button>
      </div>
      <div class="rows">
        <div v-for="(st, idx) in form.steps" :key="idx" class="step-row">
          <span class="step-num">{{ idx + 1 }}</span>
          <div style="flex:1; display:flex; flex-direction:column; gap:0.35rem;">
            <div style="display:flex; flex-wrap:wrap; gap:0.4rem;">
              <input v-model="st.title" placeholder="Step label (optional)" style="flex:1; min-width:160px;" />
              <input v-model.number="st.timer_minutes" type="number" min="0" placeholder="Timer min" style="width:110px;" />
            </div>
            <textarea v-model="st.instruction" rows="2" placeholder="Step instruction"></textarea>
          </div>
          <button type="button" class="btn danger small" @click="removeStep(idx)">&times;</button>
        </div>
      </div>
    </div>

    <label class="field" style="margin-top:1.2rem;">
      <span>Notes</span>
      <textarea v-model="form.notes" rows="3" placeholder="Substitutions, oven quirks, storage notes"></textarea>
    </label>
  </form>
</template>

<style scoped>
.editor-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(220px, 100%), 1fr));
  gap: 0.75rem;
}
.field {
  display: flex;
  flex-direction: column;
  gap: 0.28rem;
  font-size: 0.84rem;
  color: var(--muted);
}
.span-2 {
  grid-column: span 2;
}
.rows {
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
}
.ing-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
}
.ing-row input:first-child {
  flex: 1 1 240px;
}
.step-row {
  display: flex;
  align-items: flex-start;
  gap: 0.5rem;
}
.step-num {
  width: 1.65rem;
  height: 1.65rem;
  border-radius: 999px;
  background: var(--surface-2);
  border: 1px solid var(--border);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 0.82rem;
  font-weight: 700;
  color: var(--accent);
  flex-shrink: 0;
  margin-top: 0.25rem;
}
@media (max-width: 640px) {
  .span-2 {
    grid-column: span 1;
  }
}
</style>
