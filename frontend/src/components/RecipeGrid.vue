<script setup>
defineProps({
  recipes: { type: Array, default: () => [] },
  activeFilterCount: { type: Number, default: 0 },
  sortBy: { type: String, default: 'newest' },
  favoritesOnly: { type: Boolean, default: false },
  activeSource: { type: String, default: '' },
})

const emit = defineEmits([
  'open',
  'toggle-favorite',
  'random',
  'clear-filters',
  'reload',
  'import',
  'create',
  'update:sortBy',
  'update:favoritesOnly',
  'update:activeSource',
])
</script>

<template>
  <section>
    <div class="toolbar">
      <div style="display:flex; flex-wrap:wrap; gap:0.45rem; align-items:center;">
        <h2 class="section-heading" style="margin:0 0.5rem 0 0;">Recipes</h2>
        <button
          class="chip"
          :class="{ active: favoritesOnly }"
          @click="emit('update:favoritesOnly', !favoritesOnly); emit('reload')"
        >Favorites</button>
        <button
          class="chip"
          :class="{ active: activeSource === 'youtube' }"
          @click="emit('update:activeSource', activeSource === 'youtube' ? '' : 'youtube'); emit('reload')"
        >YouTube</button>
        <button
          class="chip"
          :class="{ active: activeSource === 'web' }"
          @click="emit('update:activeSource', activeSource === 'web' ? '' : 'web'); emit('reload')"
        >Web</button>
        <button v-if="activeFilterCount > 0" class="chip" @click="emit('clear-filters')">Clear filters</button>
      </div>

      <div style="display:flex; flex-wrap:wrap; gap:0.45rem; align-items:center;">
        <select
          :value="sortBy"
          aria-label="Sort recipes"
          @change="emit('update:sortBy', $event.target.value); emit('reload')"
        >
          <option value="newest">Newest</option>
          <option value="name">Name (A-Z)</option>
          <option value="rating">Top Rated</option>
          <option value="most_cooked">Most Cooked</option>
        </select>
        <button class="btn secondary small" :disabled="recipes.length === 0" @click="emit('random')">Surprise Me</button>
      </div>
    </div>

    <div v-if="recipes.length === 0" class="empty-state">
      <template v-if="activeFilterCount > 0">
        <p style="margin-top:0;">No recipes match the current filters.</p>
        <button class="btn secondary" @click="emit('clear-filters')">Show all recipes</button>
      </template>
      <template v-else>
        <p style="margin-top:0; font-family: var(--serif); font-size: 1.2rem; color: var(--text);">Your recipe box is empty.</p>
        <p>Import a recipe from a YouTube cooking video or website, or write one from scratch.</p>
        <div style="display:flex; flex-wrap:wrap; gap:0.6rem; justify-content:center; margin-top:1rem;">
          <button class="btn" @click="emit('import')">Import from YouTube / URL</button>
          <button class="btn secondary" @click="emit('create')">Write a Recipe</button>
        </div>
      </template>
    </div>

    <div v-else class="recipe-grid">
      <article v-for="r in recipes" :key="r.id" class="recipe-card" @click="emit('open', r.id)">
        <div class="recipe-thumb">
          <img v-if="r.image_path" :src="`/images/${r.image_path}`" :alt="r.name" loading="lazy" />
          <span v-else>{{ (r.name || '?').slice(0, 1).toUpperCase() }}</span>
          <span v-if="r.source_type === 'youtube'" class="source-pill youtube">YouTube</span>
          <span v-else-if="r.source_type === 'web'" class="source-pill">Web</span>
          <button
            type="button"
            class="fav-btn"
            :class="{ active: r.favorite }"
            :aria-label="r.favorite ? 'Remove favorite' : 'Favorite recipe'"
            @click.stop="emit('toggle-favorite', r)"
          >{{ r.favorite ? '★' : '☆' }}</button>
        </div>
        <div class="recipe-card-body">
          <h3 class="recipe-card-title">{{ r.name }}</h3>
          <div class="meta-line">
            <span v-if="r.total_time || r.cook_time">{{ r.total_time || r.cook_time }}</span>
            <span v-if="r.servings">{{ r.servings }} {{ r.servings_unit || 'servings' }}</span>
            <span v-if="r.rating > 0" style="color: var(--accent);">{{ '★'.repeat(r.rating) }}</span>
          </div>
          <div v-if="r.tags && r.tags.length" style="display:flex; flex-wrap:wrap; gap:0.28rem; margin-top:auto; padding-top:0.25rem;">
            <span v-for="t in r.tags.slice(0, 3)" :key="t" class="badge">{{ t }}</span>
          </div>
        </div>
      </article>
    </div>
  </section>
</template>
