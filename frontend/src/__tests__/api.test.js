import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api.js'

function mockFetch(body, { ok = true, status = 200, contentType = 'application/json' } = {}) {
  globalThis.fetch = vi.fn().mockResolvedValue({
    ok,
    status,
    headers: { get: () => contentType },
    json: async () => body,
    text: async () => (typeof body === 'string' ? body : JSON.stringify(body)),
  })
}

describe('api client', () => {
  const origFetch = globalThis.fetch

  beforeEach(() => {
    vi.restoreAllMocks()
  })

  afterEach(() => {
    globalThis.fetch = origFetch
  })

  it('covers all REST methods and query encoding', async () => {
    mockFetch({ ok: true })
    await api.meta()
    await api.listRecipes()
    await api.listRecipes({ q: 'garlic', category: '', favorite: true, sort: 'name' })
    expect(globalThis.fetch).toHaveBeenCalledWith('/api/recipes?q=garlic&favorite=true&sort=name', expect.anything())

    await api.getRecipe(1)
    await api.randomRecipe()
    await api.createRecipe({ name: 'A' })
    await api.updateRecipe(1, { name: 'B' })
    await api.deleteRecipe(1)
    await api.markCooked(1)

    const file = new File(['abc'], 'a.png', { type: 'image/png' })
    await api.uploadImage(1, file)
    const uploadCall = globalThis.fetch.mock.calls[globalThis.fetch.mock.calls.length - 1]
    expect(uploadCall[1].headers).toBeUndefined()

    const ctrl = new AbortController()
    await api.importURL('https://example.com', ctrl.signal)
    expect(globalThis.fetch.mock.calls.at(-1)[1].signal).toBe(ctrl.signal)
    await api.importText('1 egg', ctrl.signal)
    expect(globalThis.fetch.mock.calls.at(-1)[1].signal).toBe(ctrl.signal)
    await api.searchLocalByIngredients({ ingredients: ['egg'] })
    await api.searchWebByIngredients({ ingredients: ['egg'] }, ctrl.signal)
    expect(globalThis.fetch.mock.calls.at(-1)[1].signal).toBe(ctrl.signal)
    await api.listMealPlans('2026-12-01', '2026-12-07')
    await api.addMealPlan({ date: '2026-12-01', slot: 'dinner' })
    await api.deleteMealPlan(5)
    await api.mealPlansToShopping('2026-12-01', '2026-12-07')
    await api.mealPlansToShopping('2026-12-01', '2026-12-07', 2)
    await api.listShoppingLists()
    await api.createShoppingList('Costco')
    await api.listShoppingItems(1)
    await api.addShoppingItem(1, '2 eggs')
    await api.addRecipeToShoppingList(1, 2, 4)
    await api.updateShoppingItem(3, { checked: true })
    await api.deleteShoppingItem(3)
    await api.clearChecked(1)
    await api.getSettings()
    await api.saveSettings({ theme: 'dark' })
    await api.getLANStatus()
    await api.setLANSharing(true, 8765)
    await api.restoreBackup({ recipes: [] })
    await api.exportAll('md')
  })

  it('handles JSON and plain-text error responses', async () => {
    mockFetch({ error: 'bad input' }, { ok: false, status: 400 })
    await expect(api.meta()).rejects.toThrow('bad input')

    mockFetch('Server broke', { ok: false, status: 500, contentType: 'text/plain' })
    await expect(api.meta()).rejects.toThrow('Request failed (500)')
  })
})
