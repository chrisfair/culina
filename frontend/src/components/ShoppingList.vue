<script setup>
import { computed, ref, watch } from 'vue'
import { api } from '../api.js'
import { formatQty } from '../format.js'

const props = defineProps({
  lists: { type: Array, default: () => [] },
})

const emit = defineEmits(['changed', 'notify'])

const selectedListId = ref(props.lists[0]?.id || 0)
const items = ref([])
const newItemText = ref('')
const newListName = ref('')
const showNewList = ref(false)

watch(() => props.lists, (list) => {
  if (!selectedListId.value && list.length) selectedListId.value = list[0].id
  if (selectedListId.value) loadItems()
}, { immediate: true })

async function loadItems() {
  if (!selectedListId.value) return
  items.value = await api.listShoppingItems(selectedListId.value)
}

const groupedUnchecked = computed(() => {
  const map = new Map()
  for (const it of items.value) {
    if (it.checked) continue
    const aisle = it.aisle || 'Other'
    if (!map.has(aisle)) map.set(aisle, [])
    map.get(aisle).push(it)
  }
  return [...map.entries()].sort((a, b) => a[0].localeCompare(b[0]))
})

const checkedItems = computed(() => items.value.filter((i) => i.checked))

function formatItem(it) {
  const parts = []
  if (it.quantity && it.quantity > 0) parts.push(formatQty(it.quantity))
  if (it.unit) parts.push(it.unit)
  parts.push(it.item)
  return parts.join(' ')
}

async function addItem() {
  const text = newItemText.value.trim()
  if (!text || !selectedListId.value) return
  await api.addShoppingItem(selectedListId.value, text)
  newItemText.value = ''
  await loadItems()
  emit('changed')
}

async function toggleItem(it) {
  await api.updateShoppingItem(it.id, { checked: !it.checked })
  await loadItems()
  emit('changed')
}

async function removeItem(id) {
  await api.deleteShoppingItem(id)
  await loadItems()
  emit('changed')
}

async function clearChecked() {
  if (!selectedListId.value) return
  await api.clearChecked(selectedListId.value)
  await loadItems()
  emit('changed')
}

async function createList() {
  const name = newListName.value.trim()
  if (!name) return
  const created = await api.createShoppingList(name)
  newListName.value = ''
  showNewList.value = false
  selectedListId.value = created.id
  emit('changed')
  await loadItems()
}
</script>

<template>
  <section>
    <div class="toolbar">
      <div style="display:flex; flex-wrap:wrap; align-items:center; gap:0.5rem;">
        <h2 class="section-heading" style="margin:0 0.5rem 0 0;">Shopping List</h2>
        <select v-model.number="selectedListId" aria-label="Shopping list" @change="loadItems">
          <option v-for="l in lists" :key="l.id" :value="l.id">{{ l.name }} ({{ l.unchecked_count }})</option>
        </select>
        <button class="btn secondary small" @click="showNewList = !showNewList">+ List</button>
      </div>
      <button v-if="checkedItems.length > 0" class="btn secondary small" @click="clearChecked">
        Clear Checked ({{ checkedItems.length }})
      </button>
    </div>

    <form v-if="showNewList" class="card" style="display:flex; flex-wrap:wrap; gap:0.5rem; margin-bottom:0.85rem;" @submit.prevent="createList">
      <input v-model="newListName" placeholder="List name (e.g. Costco, Party)" style="flex:1; min-width:180px;" />
      <button type="submit" class="btn small">Create</button>
    </form>

    <form class="card" style="display:flex; flex-wrap:wrap; gap:0.5rem; margin-bottom:1rem;" @submit.prevent="addItem">
      <input v-model="newItemText" placeholder="Add item (e.g. 2 lbs chicken breast, 1 bunch cilantro)" style="flex:1; min-width:200px;" />
      <button type="submit" class="btn small">Add Item</button>
    </form>

    <div v-if="items.length === 0" class="empty-state">
      Nothing on this list yet. Add items above or send ingredients from a recipe or the Meal Planner.
    </div>

    <div v-else style="display:flex; flex-direction:column; gap:0.85rem;">
      <div v-for="[aisle, list] in groupedUnchecked" :key="aisle" class="card">
        <div class="aisle-head">{{ aisle }}</div>
        <ul class="shop-list">
          <li v-for="it in list" :key="it.id">
            <label>
              <input type="checkbox" :checked="it.checked" @change="toggleItem(it)" />
              <span>{{ formatItem(it) }}</span>
              <span v-if="it.notes" class="muted" style="font-size:0.82rem;">({{ it.notes }})</span>
            </label>
            <button type="button" class="btn danger small" style="padding:0.15rem 0.45rem;" @click="removeItem(it.id)">&times;</button>
          </li>
        </ul>
      </div>

      <div v-if="checkedItems.length > 0" class="card">
        <div class="aisle-head muted">Checked ({{ checkedItems.length }})</div>
        <ul class="shop-list checked">
          <li v-for="it in checkedItems" :key="it.id">
            <label>
              <input type="checkbox" :checked="it.checked" @change="toggleItem(it)" />
              <span>{{ formatItem(it) }}</span>
            </label>
            <button type="button" class="btn danger small" style="padding:0.15rem 0.45rem;" @click="removeItem(it.id)">&times;</button>
          </li>
        </ul>
      </div>
    </div>
  </section>
</template>

<style scoped>
.aisle-head {
  font-size: 0.78rem;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.07em;
  color: var(--accent);
  margin-bottom: 0.45rem;
}
.shop-list {
  list-style: none;
  padding: 0;
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
}
.shop-list li {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 0.5rem;
  padding: 0.2rem 0;
}
.shop-list label {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  cursor: pointer;
  flex: 1;
}
.shop-list.checked label span {
  text-decoration: line-through;
  color: var(--muted);
}
</style>
