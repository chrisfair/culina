async function request(url, opts = {}) {
  const res = await fetch(url, {
    headers: opts.body instanceof FormData ? undefined : { 'Content-Type': 'application/json' },
    ...opts,
  })
  const ct = res.headers.get('content-type') || ''
  const data = ct.includes('application/json') ? await res.json() : await res.text()
  if (!res.ok) {
    const msg = data && typeof data === 'object' && data.error ? data.error : `Request failed (${res.status})`
    throw new Error(msg)
  }
  return data
}

export const api = {
  meta: () => request('/api/meta'),
  listRecipes: (params = {}) => {
    const qs = new URLSearchParams()
    Object.entries(params).forEach(([k, v]) => {
      if (v !== '' && v !== null && v !== undefined && v !== false) qs.set(k, String(v))
    })
    const q = qs.toString()
    return request(`/api/recipes${q ? `?${q}` : ''}`)
  },
  getRecipe: (id) => request(`/api/recipes/${id}`),
  randomRecipe: () => request('/api/recipes/random'),
  createRecipe: (r) => request('/api/recipes', { method: 'POST', body: JSON.stringify(r) }),
  updateRecipe: (id, r) => request(`/api/recipes/${id}`, { method: 'PUT', body: JSON.stringify(r) }),
  deleteRecipe: (id) => request(`/api/recipes/${id}`, { method: 'DELETE' }),
  markCooked: (id) => request(`/api/recipes/${id}/cook`, { method: 'POST' }),
  uploadImage: (id, file) => {
    const fd = new FormData()
    fd.append('image', file)
    return request(`/api/recipes/${id}/image`, { method: 'POST', body: fd })
  },
  importURL: (url, signal) =>
    request('/api/import/url', { method: 'POST', body: JSON.stringify({ url }), ...(signal ? { signal } : {}) }),
  importText: (text, signal) =>
    request('/api/import/text', { method: 'POST', body: JSON.stringify({ text }), ...(signal ? { signal } : {}) }),
  searchLocalByIngredients: (payload) =>
    request('/api/search/local-ingredients', { method: 'POST', body: JSON.stringify(payload) }),
  searchWebByIngredients: (payload, signal) =>
    request('/api/search/web-ingredients', {
      method: 'POST',
      body: JSON.stringify(payload),
      ...(signal ? { signal } : {}),
    }),
  listMealPlans: (start, end) => request(`/api/meal-plans?start=${encodeURIComponent(start)}&end=${encodeURIComponent(end)}`),
  addMealPlan: (entry) => request('/api/meal-plans', { method: 'POST', body: JSON.stringify(entry) }),
  deleteMealPlan: (id) => request(`/api/meal-plans/${id}`, { method: 'DELETE' }),
  mealPlansToShopping: (start, end, listId) =>
    request('/api/meal-plans/to-shopping-list', {
      method: 'POST',
      body: JSON.stringify({ start, end, list_id: listId || 0 }),
    }),
  listShoppingLists: () => request('/api/shopping-lists'),
  createShoppingList: (name) => request('/api/shopping-lists', { method: 'POST', body: JSON.stringify({ name }) }),
  listShoppingItems: (listId) => request(`/api/shopping-lists/${listId}/items`),
  addShoppingItem: (listId, rawText) =>
    request(`/api/shopping-lists/${listId}/items`, { method: 'POST', body: JSON.stringify({ raw_text: rawText }) }),
  addRecipeToShoppingList: (listId, recipeId, servings) =>
    request(`/api/shopping-lists/${listId}/from-recipe`, {
      method: 'POST',
      body: JSON.stringify({ recipe_id: recipeId, servings }),
    }),
  updateShoppingItem: (id, patch) =>
    request(`/api/shopping-items/${id}`, { method: 'PATCH', body: JSON.stringify(patch) }),
  deleteShoppingItem: (id) => request(`/api/shopping-items/${id}`, { method: 'DELETE' }),
  clearChecked: (listId) => request(`/api/shopping-lists/${listId}/clear-checked`, { method: 'POST' }),
  getSettings: () => request('/api/settings'),
  saveSettings: (s) => request('/api/settings', { method: 'PUT', body: JSON.stringify(s) }),
  getLANStatus: () => request('/api/lan'),
  setLANSharing: (enabled, port) =>
    request('/api/lan', { method: 'POST', body: JSON.stringify({ enabled, port: Number(port) || 8765 }) }),
  restoreBackup: (bundle) => request('/api/backup/restore', { method: 'POST', body: JSON.stringify(bundle) }),
  exportAll: (format) => request('/api/export-all', { method: 'POST', body: JSON.stringify({ format }) }),
}
