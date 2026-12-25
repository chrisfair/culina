<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { api } from '../api.js'
import { addDays, startOfWeekMonday, toISODate } from '../format.js'

const props = defineProps({
  recipes: { type: Array, default: () => [] },
  shoppingLists: { type: Array, default: () => [] },
})

const emit = defineEmits(['open-recipe', 'sent-to-shopping', 'notify'])

const SLOTS = ['breakfast', 'lunch', 'dinner', 'snack']
const DAY_NAMES = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']

const weekStart = ref(startOfWeekMonday(new Date()))
const entries = ref([])
const showAdd = ref(false)
const addDate = ref('')
const addSlot = ref('dinner')
const addRecipeId = ref('')
const addCustomText = ref('')
const addServings = ref(4)
const targetListId = ref(props.shoppingLists[0]?.id || 0)

watch(() => props.shoppingLists, (lists) => {
  if (!targetListId.value && lists.length) targetListId.value = lists[0].id
}, { immediate: true })

const weekDays = computed(() =>
  DAY_NAMES.map((label, idx) => {
    const d = addDays(weekStart.value, idx)
    return { label, iso: toISODate(d), dayNum: d.getDate(), month: d.toLocaleString('en-US', { month: 'short' }) }
  })
)

const rangeStart = computed(() => weekDays.value[0].iso)
const rangeEnd = computed(() => weekDays.value[6].iso)
const weekLabel = computed(() => `${weekDays.value[0].month} ${weekDays.value[0].dayNum} – ${weekDays.value[6].month} ${weekDays.value[6].dayNum}`)

async function loadWeek() {
  entries.value = await api.listMealPlans(rangeStart.value, rangeEnd.value)
}

function entriesFor(dateISO, slot) {
  return entries.value.filter((e) => e.date === dateISO && e.slot === slot)
}

function openAdd(dateISO, slot) {
  addDate.value = dateISO
  addSlot.value = slot
  addRecipeId.value = ''
  addCustomText.value = ''
  addServings.value = 4
  showAdd.value = true
}

async function submitAdd() {
  const rid = addRecipeId.value ? Number(addRecipeId.value) : null
  const custom = addCustomText.value.trim()
  if (!rid && !custom) return
  try {
    await api.addMealPlan({
      date: addDate.value,
      slot: addSlot.value,
      recipe_id: rid,
      custom_text: custom,
      servings: Number(addServings.value) || 4,
    })
    showAdd.value = false
    await loadWeek()
  } catch (e) {
    emit('notify', e.message)
  }
}

async function removeEntry(id) {
  await api.deleteMealPlan(id)
  await loadWeek()
}

async function sendWeekToShopping() {
  try {
    const res = await api.mealPlansToShopping(rangeStart.value, rangeEnd.value, targetListId.value)
    if (res.added === 0) {
      emit('notify', 'No recipe ingredients to add for this week.')
      return
    }
    emit('sent-to-shopping')
  } catch (e) {
    emit('notify', e.message)
  }
}

function shiftWeek(days) {
  weekStart.value = addDays(weekStart.value, days)
  loadWeek()
}

function goThisWeek() {
  weekStart.value = startOfWeekMonday(new Date())
  loadWeek()
}

onMounted(loadWeek)
</script>

<template>
  <section>
    <div class="toolbar">
      <div style="display:flex; flex-wrap:wrap; align-items:center; gap:0.5rem;">
        <h2 class="section-heading" style="margin:0 0.5rem 0 0;">Meal Planner</h2>
        <button class="btn secondary small" @click="shiftWeek(-7)">&larr;</button>
        <button class="btn secondary small" @click="goThisWeek">This Week</button>
        <button class="btn secondary small" @click="shiftWeek(7)">&rarr;</button>
        <span class="muted" style="font-size:0.9rem; font-weight:600;">{{ weekLabel }}</span>
      </div>

      <div style="display:flex; flex-wrap:wrap; align-items:center; gap:0.45rem;">
        <select v-if="shoppingLists.length > 1" v-model.number="targetListId" aria-label="Target list">
          <option v-for="l in shoppingLists" :key="l.id" :value="l.id">{{ l.name }}</option>
        </select>
        <button class="btn small" @click="sendWeekToShopping">Send Week to Shopping List</button>
      </div>
    </div>

    <div class="planner-grid">
      <div v-for="day in weekDays" :key="day.iso" class="day-col card">
        <div class="day-head">
          <strong>{{ day.label }}</strong>
          <span class="muted">{{ day.month }} {{ day.dayNum }}</span>
        </div>

        <div v-for="slot in SLOTS" :key="slot" class="slot-box">
          <div class="slot-head">
            <span class="slot-label">{{ slot }}</span>
            <button type="button" class="slot-add" :aria-label="`Add ${slot} on ${day.iso}`" @click="openAdd(day.iso, slot)">+</button>
          </div>
          <div v-for="entry in entriesFor(day.iso, slot)" :key="entry.id" class="meal-chip">
            <button
              v-if="entry.recipe_id"
              type="button"
              class="meal-link"
              @click="emit('open-recipe', entry.recipe_id)"
            >{{ entry.recipe_name || 'Recipe' }}</button>
            <span v-else class="meal-text">{{ entry.custom_text }}</span>
            <button type="button" class="meal-del" aria-label="Remove" @click="removeEntry(entry.id)">&times;</button>
          </div>
        </div>
      </div>
    </div>

    <div v-if="showAdd" class="modal-backdrop" @click.self="showAdd = false">
      <div class="modal-panel" style="width:min(440px, 100%);">
        <div class="toolbar" style="margin-bottom:0.75rem;">
          <h3 style="margin:0; font-family:var(--serif);">Plan {{ addSlot }} ({{ addDate }})</h3>
          <button class="btn secondary small" @click="showAdd = false">Close</button>
        </div>
        <form @submit.prevent="submitAdd" style="display:flex; flex-direction:column; gap:0.75rem;">
          <label class="field">
            <span>Choose recipe</span>
            <select v-model="addRecipeId">
              <option value="">-- Free-text note instead --</option>
              <option v-for="r in recipes" :key="r.id" :value="r.id">{{ r.name }}</option>
            </select>
          </label>
          <label v-if="!addRecipeId" class="field">
            <span>Note</span>
            <input v-model="addCustomText" placeholder="e.g. Leftovers, eat out" />
          </label>
          <label v-else class="field">
            <span>Servings</span>
            <input v-model.number="addServings" type="number" step="0.5" min="0.5" />
          </label>
          <div style="display:flex; justify-content:flex-end; gap:0.45rem;">
            <button type="button" class="btn secondary" @click="showAdd = false">Cancel</button>
            <button type="submit" class="btn">Add</button>
          </div>
        </form>
      </div>
    </div>
  </section>
</template>

<style scoped>
.planner-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(180px, 100%), 1fr));
  gap: 0.7rem;
}
.day-col {
  padding: 0.75rem;
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
}
.day-head {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  border-bottom: 1px solid var(--border);
  padding-bottom: 0.35rem;
  font-size: 0.9rem;
}
.slot-box {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
}
.slot-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.slot-label {
  font-size: 0.72rem;
  text-transform: uppercase;
  letter-spacing: 0.06em;
  color: var(--muted);
}
.slot-add {
  background: transparent;
  border: 1px solid var(--border);
  color: var(--muted);
  border-radius: 5px;
  width: 1.35rem;
  height: 1.35rem;
  line-height: 1;
  cursor: pointer;
}
.slot-add:hover {
  border-color: var(--accent);
  color: var(--accent);
}
.meal-chip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.3rem;
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 6px;
  padding: 0.28rem 0.42rem;
  font-size: 0.8rem;
}
.meal-link {
  background: none;
  border: none;
  padding: 0;
  color: var(--accent);
  text-align: left;
  cursor: pointer;
  font-size: 0.8rem;
  flex: 1;
}
.meal-text {
  flex: 1;
}
.meal-del {
  background: none;
  border: none;
  color: var(--muted);
  cursor: pointer;
  padding: 0 0.15rem;
}
.meal-del:hover {
  color: var(--red);
}
.field {
  display: flex;
  flex-direction: column;
  gap: 0.28rem;
  font-size: 0.84rem;
  color: var(--muted);
}
</style>
