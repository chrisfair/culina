import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { api } from '../api.js'
import App from '../App.vue'
import RecipeGrid from '../components/RecipeGrid.vue'
import RecipeDetail from '../components/RecipeDetail.vue'
import RecipeEditor from '../components/RecipeEditor.vue'
import ImportModal from '../components/ImportModal.vue'
import MealPlanner from '../components/MealPlanner.vue'
import ShoppingList from '../components/ShoppingList.vue'
import SettingsView from '../components/SettingsView.vue'
import IngredientSearch from '../components/IngredientSearch.vue'

const sampleRecipe = {
  id: 1,
  slug: 'garlic-chicken',
  name: 'Garlic Chicken',
  description: 'Crispy pan chicken.',
  image_path: 'chicken.jpg',
  servings: 4,
  servings_unit: 'servings',
  prep_time: '10 min',
  cook_time: '25 min',
  total_time: '35 min',
  source_url: 'https://youtube.com/watch?v=abc',
  source_type: 'youtube',
  youtube_channel: 'Chef Demo',
  rating: 4,
  favorite: false,
  notes: 'Rest 5 minutes before slicing.',
  cook_count: 2,
  categories: ['Dinner'],
  tags: ['garlic', 'skillet', 'easy'],
  ingredients: [
    { id: 1, section: 'Main', raw_text: '1 lb chicken thighs', quantity: 1, unit: 'lb', item: 'chicken thighs' },
    { id: 2, section: 'Main', raw_text: '2 cloves garlic', quantity: 2, unit: 'clove', item: 'garlic' },
  ],
  steps: [
    { id: 1, section: 'Cook', title: 'Sear', instruction: 'Sear chicken 7 minutes.', timer_minutes: 7 },
    { id: 2, section: 'Cook', title: '', instruction: 'Serve warm.', timer_minutes: 0 },
  ],
}

describe('Culina components', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.useFakeTimers()
    window.confirm = vi.fn(() => true)
    window.print = vi.fn()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('RecipeGrid renders empty states, filters, and cards', async () => {
    const empty = mount(RecipeGrid, { props: { recipes: [], activeFilterCount: 0 } })
    await empty.find('.empty-state button.btn').trigger('click')
    expect(empty.emitted('import')).toBeTruthy()
    await empty.find('.empty-state button.btn.secondary').trigger('click')
    expect(empty.emitted('create')).toBeTruthy()

    const filteredEmpty = mount(RecipeGrid, { props: { recipes: [], activeFilterCount: 2 } })
    await filteredEmpty.find('.empty-state button.btn.secondary').trigger('click')
    expect(filteredEmpty.emitted('clear-filters')).toBeTruthy()

    const w = mount(RecipeGrid, {
      props: {
        recipes: [sampleRecipe, { ...sampleRecipe, id: 2, name: 'Soup', image_path: '', source_type: 'web', favorite: true, rating: 0, tags: [] }],
        activeFilterCount: 1,
      },
    })
    expect(w.text()).toContain('Garlic Chicken')
    await w.find('.recipe-card').trigger('click')
    expect(w.emitted('open')[0]).toEqual([1])
    await w.find('.fav-btn').trigger('click')
    expect(w.emitted('toggle-favorite')).toBeTruthy()
    await w.find('select').setValue('name')
    expect(w.emitted('update:sortBy')[0]).toEqual(['name'])
    const chips = w.findAll('button.chip')
    await chips[0].trigger('click') // Favorites
    await chips[1].trigger('click') // YouTube
    await chips[2].trigger('click') // Web
    await chips[3].trigger('click') // Clear filters
    await w.findAll('button').find((b) => b.text() === 'Surprise Me').trigger('click')
    expect(w.emitted('random')).toBeTruthy()
  })

  it('RecipeDetail handles scaling, rating, cook mode, photo upload, delete', async () => {
    vi.spyOn(api, 'updateRecipe').mockResolvedValue({ ...sampleRecipe, rating: 5, favorite: true })
    vi.spyOn(api, 'markCooked').mockResolvedValue({ ...sampleRecipe, cook_count: 3 })
    vi.spyOn(api, 'uploadImage').mockResolvedValue({ image_path: 'new.jpg' })

    const w = mount(RecipeDetail, {
      props: { recipe: sampleRecipe, shoppingLists: [{ id: 1, name: 'Groceries' }, { id: 2, name: 'Costco' }] },
    })

    // Scaling buttons & +/- buttons
    const scaleChips = w.findAll('button.chip')
    await scaleChips[0].trigger('click') // 1/2x
    expect(w.text()).toContain('1/2 lb chicken thighs')
    await scaleChips[2].trigger('click') // 2x
    expect(w.text()).toContain('2 lb chicken thighs')
    await scaleChips[3].trigger('click') // 3x
    await scaleChips[1].trigger('click') // 1x

    const pmBtns = w.findAll('button.btn.secondary.small')
    await pmBtns.find((b) => b.text() === '+').trigger('click')
    await pmBtns.find((b) => b.text() === '−').trigger('click')

    // Star rating & favorite & cook
    await w.findAll('.star-btn')[3].trigger('click')
    await w.findAll('.star-btn')[4].trigger('click')
    await w.findAll('button').find((b) => b.text().includes('Favorite')).trigger('click')
    await w.findAll('button').find((b) => b.text() === 'I Made This').trigger('click')
    await w.findAll('button').find((b) => b.text() === 'Add to Shopping List').trigger('click')
    await w.findAll('button').find((b) => b.text().includes('Start 7 min timer')).trigger('click')
    expect(w.emitted('start-timer')).toBeTruthy()
    await w.findAll('button').find((b) => b.text() === 'Print').trigger('click')
    expect(window.print).toHaveBeenCalled()
    await w.findAll('button').find((b) => b.text() === 'Edit').trigger('click')
    expect(w.emitted('edit')).toBeTruthy()
    await w.findAll('button').find((b) => b.text() === 'Delete').trigger('click')
    expect(w.emitted('delete')).toEqual([[1]])

    // Photo upload
    const fileInput = w.find('input[type="file"]')
    const file = new File(['x'], 'pic.png', { type: 'image/png' })
    Object.defineProperty(fileInput.element, 'files', { value: [file], configurable: true })
    await fileInput.trigger('change')
    await flushPromises()
    expect(api.uploadImage).toHaveBeenCalled()

    // Cook mode + keyboard nav
    await w.findAll('button').find((b) => b.text() === 'Cook Mode').trigger('click')
    expect(w.text()).toContain('Step 1 of 2')
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight' }))
    await flushPromises()
    expect(w.text()).toContain('Step 2 of 2')
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft' }))
    await flushPromises()
    await w.find('.cook-overlay button.btn').trigger('click')
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()

    // Upload error branch + recipe prop watcher
    vi.spyOn(api, 'uploadImage').mockRejectedValueOnce(new Error('upload failed'))
    Object.defineProperty(fileInput.element, 'files', { value: [file], configurable: true })
    await fileInput.trigger('change')
    await flushPromises()
    await w.setProps({ recipe: { ...sampleRecipe, id: 2, image_path: '', servings: 6 } })
    await flushPromises()
    expect(w.text()).toContain('6 servings')
    w.unmount()
  })

  it('RecipeEditor handles add/remove rows, bulk paste, and submit', async () => {
    const w = mount(RecipeEditor, { props: { initial: { name: '', ingredients: [], steps: [] } } })
    await w.find('button.btn.secondary.small').trigger('click') // Cancel
    expect(w.emitted('cancel')).toBeTruthy()

    await w.find('input[required]').setValue('Skillet Eggs')
    await w.findAll('button').find((b) => b.text() === 'Paste bulk list').trigger('click')
    await w.find('textarea[placeholder*="One ingredient"]').setValue('- 2 eggs\n1 tbsp butter')
    await w.findAll('button').find((b) => b.text().includes('Parse & Append')).trigger('click')
    await w.findAll('button').find((b) => b.text() === '+ Add row').trigger('click')
    await w.findAll('button').find((b) => b.text() === '+ Add step').trigger('click')
    await w.find('textarea[placeholder="Step instruction"]').setValue('Cook eggs.')
    await w.find('form').trigger('submit')
    expect(w.emitted('save')[0][0].name).toBe('Skillet Eggs')
    expect(w.emitted('save')[0][0].ingredients.length).toBe(2)

    await w.find('.ing-row button.danger').trigger('click')
    await w.find('.step-row button.danger').trigger('click')
  })

  it('ImportModal handles YouTube, web, text, and errors', async () => {
    vi.spyOn(api, 'importURL').mockResolvedValueOnce({ recipe: sampleRecipe, provider: 'yt' })
    vi.spyOn(api, 'importText').mockResolvedValueOnce({ recipe: sampleRecipe, provider: 'agy' })

    const w = mount(ImportModal, { props: { initialTab: 'youtube', providerLabel: 'agy' } })
    await w.find('input[type="url"]').setValue('https://youtu.be/abc')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.emitted('imported')).toHaveLength(1)

    await w.findAll('button.chip')[1].trigger('click') // Web
    await w.findAll('button.chip')[2].trigger('click') // Text
    await w.find('textarea').setValue('1 egg cook')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.emitted('imported')).toHaveLength(2)

    vi.spyOn(api, 'importText').mockRejectedValueOnce(new Error('agy missing'))
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.text()).toContain('agy missing')

    await w.find('button.btn.secondary.small').trigger('click')
    expect(w.emitted('close')).toBeTruthy()

    // In-flight spinner, elapsed timer, and cancel abort handling
    let rejectPending
    vi.spyOn(api, 'importURL').mockImplementationOnce((url, signal) => new Promise((_, reject) => {
      rejectPending = reject
      signal.addEventListener('abort', () => {
        const err = new Error('aborted')
        err.name = 'AbortError'
        reject(err)
      })
    }))
    await w.findAll('button.chip')[0].trigger('click') // YouTube
    await w.find('input[type="url"]').setValue('https://youtu.be/slow')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.find('.spinner').exists()).toBe(true)
    expect(w.find('.progress-bar').exists()).toBe(true)
    await vi.advanceTimersByTimeAsync(3000)
    expect(w.text()).toContain('Extracting (3s)...')
    expect(w.text()).toContain('3s')
    await w.find('button.btn.secondary:not(.small)').trigger('click') // Cancel while busy
    await flushPromises()
    expect(w.find('.spinner').exists()).toBe(false)
    expect(w.text()).not.toContain('aborted')
    expect(rejectPending).toBeTruthy()
    w.unmount()
  })

  it('MealPlanner loads week, adds/removes meals, and sends to shopping', async () => {
    vi.spyOn(api, 'listMealPlans').mockResolvedValue([
      { id: 1, date: new Date().toISOString().slice(0, 10), slot: 'dinner', recipe_id: 1, recipe_name: 'Garlic Chicken', servings: 4 },
    ])
    vi.spyOn(api, 'addMealPlan').mockResolvedValue({ id: 2 })
    vi.spyOn(api, 'deleteMealPlan').mockResolvedValue({ ok: true })
    vi.spyOn(api, 'mealPlansToShopping').mockResolvedValueOnce({ added: 3 }).mockResolvedValueOnce({ added: 0 })

    const w = mount(MealPlanner, {
      props: { recipes: [sampleRecipe], shoppingLists: [{ id: 1, name: 'Groceries' }, { id: 2, name: 'Costco' }] },
    })
    await flushPromises()
    expect(w.text()).toContain('Mon')

    await w.find('.slot-add').trigger('click')
    await w.find('.modal-panel select').setValue('1')
    await w.find('.modal-panel form').trigger('submit')
    await flushPromises()
    expect(api.addMealPlan).toHaveBeenCalled()

    await w.findAll('button').find((b) => b.text() === '←').trigger('click')
    await w.findAll('button').find((b) => b.text() === '→').trigger('click')
    await w.findAll('button').find((b) => b.text() === 'This Week').trigger('click')
    await w.findAll('button').find((b) => b.text() === 'Send Week to Shopping List').trigger('click')
    await flushPromises()
    expect(w.emitted('sent-to-shopping')).toBeTruthy()
    await w.findAll('button').find((b) => b.text() === 'Send Week to Shopping List').trigger('click')
    await flushPromises()
    expect(w.emitted('notify')).toBeTruthy()
  })

  it('ShoppingList manages lists, items, toggle, and clear checked', async () => {
    vi.spyOn(api, 'listShoppingItems').mockResolvedValue([
      { id: 1, list_id: 1, item: 'apples', quantity: 2, unit: 'lb', aisle: 'Produce', checked: false, notes: 'crisp' },
      { id: 2, list_id: 1, item: 'milk', quantity: 1, unit: 'gal', aisle: 'Dairy', checked: true },
    ])
    vi.spyOn(api, 'addShoppingItem').mockResolvedValue({ id: 3 })
    vi.spyOn(api, 'updateShoppingItem').mockResolvedValue({ ok: true })
    vi.spyOn(api, 'deleteShoppingItem').mockResolvedValue({ ok: true })
    vi.spyOn(api, 'clearChecked').mockResolvedValue({ ok: true })
    vi.spyOn(api, 'createShoppingList').mockResolvedValue({ id: 2, name: 'Costco' })

    const w = mount(ShoppingList, { props: { lists: [{ id: 1, name: 'Groceries', unchecked_count: 1 }] } })
    await flushPromises()
    expect(w.text()).toContain('Produce')
    expect(w.text()).toContain('Checked (1)')

    await w.find('input[placeholder*="Add item"]').setValue('2 eggs')
    await w.findAll('form')[0].trigger('submit')
    await flushPromises()
    expect(api.addShoppingItem).toHaveBeenCalled()

    await w.find('input[type="checkbox"]').trigger('change')
    await flushPromises()
    await w.find('.shop-list button.danger').trigger('click')
    await flushPromises()
    await w.findAll('button').find((b) => b.text().includes('Clear Checked')).trigger('click')
    await flushPromises()

    await w.findAll('button').find((b) => b.text() === '+ List').trigger('click')
    await w.find('input[placeholder*="List name"]').setValue('Costco')
    await w.findAll('form')[0].trigger('submit')
    await flushPromises()
    expect(api.createShoppingList).toHaveBeenCalledWith('Costco')
  })

  it('SettingsView saves config, toggles LAN sharing, restores backup, and runs batch export', async () => {
    vi.spyOn(api, 'restoreBackup').mockResolvedValue({ imported: 2 })
    vi.spyOn(api, 'exportAll').mockResolvedValue({ exported: 2, dir: '/tmp' })
    vi.spyOn(api, 'setLANSharing')
      .mockResolvedValueOnce({ running: true, port: 8765, urls: ['http://192.168.1.118:8765'] })
      .mockRejectedValueOnce(new Error('port busy'))
      .mockResolvedValueOnce({ running: false, port: 0, urls: [] })
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: vi.fn().mockResolvedValue() },
      configurable: true,
    })

    const w = mount(SettingsView, {
      props: {
        settings: { ai_provider: 'agy', agy_model: '', agy_path: '', gemini_api_key: '', gemini_model: 'gemini-2.5-flash', gemini_direct_video: true, lan_enabled: false, lan_port: 8765 },
        meta: { data_dir: '/data', exports_dir: '/data/exports', tools: { agy: { found: true, version: '1.6.4' }, yt_dlp: { found: false, hint: 'install' } }, lan: { running: false, port: 0, urls: [] } },
      },
    })
    await w.find('form').trigger('submit')
    expect(w.emitted('save')).toBeTruthy()
    await w.find('select').setValue('gemini_api')
    await flushPromises()
    expect(w.text()).toContain('Gemini API Key')

    await w.findAll('button').find((b) => b.text() === 'Start LAN Sharing').trigger('click')
    await flushPromises()
    expect(api.setLANSharing).toHaveBeenCalledWith(true, 8765)
    expect(w.emitted('lan-changed')).toBeTruthy()

    await w.findAll('button').find((b) => b.text() === 'Start LAN Sharing').trigger('click')
    await flushPromises()

    await w.setProps({
      meta: { data_dir: '/data', exports_dir: '/data/exports', tools: { agy: { found: true, version: '1.6.4' }, yt_dlp: { found: false, hint: 'install' } }, lan: { running: true, port: 8765, urls: ['http://192.168.1.118:8765'] } },
    })
    await flushPromises()
    await w.findAll('button').find((b) => b.text() === 'Copy URL').trigger('click')
    await flushPromises()
    await w.findAll('button').find((b) => b.text() === 'Stop LAN Sharing').trigger('click')
    await flushPromises()

    await w.findAll('button').find((b) => b.text() === 'Export All (.md)').trigger('click')
    await flushPromises()
    expect(api.exportAll).toHaveBeenCalledWith('md')

    const fi = w.find('input[type="file"]')
    const fakeFile = { text: async () => '{"recipes":[{"name":"A"}]}' }
    Object.defineProperty(fi.element, 'files', { value: [fakeFile], configurable: true })
    await fi.trigger('change')
    await flushPromises()
    expect(api.restoreBackup).toHaveBeenCalled()
  })

  it('IngredientSearch handles chips, local matches, web search, and import', async () => {
    vi.spyOn(api, 'searchLocalByIngredients').mockResolvedValue([
      { recipe: sampleRecipe, matched: ['chicken'], missing: ['garlic', 'oil', 'salt', 'pepper', 'lemon', 'thyme'], match_count: 1 },
    ])
    vi.spyOn(api, 'searchWebByIngredients').mockResolvedValue({
      provider: 'agy',
      results: [
        {
          title: 'Web Chicken',
          url: 'https://example.com/wc',
          source_name: 'example.com',
          is_youtube: false,
          summary: 'Tasty.',
          estimated_time: '25 min',
          matched_ingredients: ['chicken'],
          extra_ingredients: ['lemon'],
        },
        {
          title: 'YT Chicken',
          url: 'https://youtube.com/watch?v=1',
          source_name: 'youtube.com',
          is_youtube: true,
          summary: 'Video.',
          matched_ingredients: ['chicken'],
          extra_ingredients: [],
        },
      ],
    })
    vi.spyOn(api, 'importURL').mockResolvedValue({ recipe: sampleRecipe, provider: 'agy' })

    const w = mount(IngredientSearch, { props: { providerLabel: 'agy' } })
    await w.find('.ing-input-row input').setValue('chicken, chicken, garlic')
    await w.find('.ing-input-row').trigger('submit')
    await flushPromises()
    expect(w.findAll('.ing-chip')).toHaveLength(2)
    expect(w.text()).toContain('Already in Your Recipe Book (1)')

    await w.findAll('button').find((b) => b.text() === 'Search Internet').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('Internet Results (2)')

    await w.findAll('button').find((b) => b.text() === 'Import into Culina').trigger('click')
    await flushPromises()
    expect(w.emitted('imported')).toBeTruthy()

    await w.find('.match-card').trigger('click')
    expect(w.emitted('open-recipe')).toEqual([[1]])

    await w.find('.ing-chip button').trigger('click')
    await flushPromises()
    await w.findAll('button').find((b) => b.text() === 'Clear').trigger('click')
    await flushPromises()
    expect(w.findAll('.ing-chip')).toHaveLength(0)

    // Error branch on web search
    vi.spyOn(api, 'searchWebByIngredients').mockRejectedValueOnce(new Error('search down'))
    await w.find('.ing-input-row input').setValue('eggs')
    await w.findAll('button').find((b) => b.text() === 'Search Internet').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('search down')

    // Pending search throbber, phase progression, elapsed counter, and cancel
    vi.spyOn(api, 'searchWebByIngredients').mockImplementationOnce((payload, signal) => new Promise((_, reject) => {
      signal.addEventListener('abort', () => {
        const err = new Error('aborted')
        err.name = 'AbortError'
        reject(err)
      })
    }))
    await w.findAll('button').find((b) => b.text() === 'Search Internet').trigger('click')
    await flushPromises()
    expect(w.find('.spinner').exists()).toBe(true)
    expect(w.find('.progress-bar').exists()).toBe(true)
    expect(w.text()).toContain('Searching the web with agy...')
    await vi.advanceTimersByTimeAsync(6000)
    expect(w.text()).toContain('Checking recipe sources and matching your ingredients...')
    expect(w.text()).toContain('6s elapsed')
    await vi.advanceTimersByTimeAsync(10000)
    expect(w.text()).toContain('Formatting recipe options, almost ready...')
    expect(w.text()).toContain('16s elapsed')
    await w.findAll('button').find((b) => b.text() === 'Cancel').trigger('click')
    await flushPromises()
    expect(w.emitted('notify').at(-1)).toEqual(['Web search cancelled.'])
    expect(w.find('.spinner').exists()).toBe(false)

    // In-flight import timer on result card
    let resolveImport
    vi.spyOn(api, 'searchWebByIngredients').mockResolvedValueOnce({
      provider: 'agy',
      results: [
        {
          title: 'Slow Chicken',
          url: 'https://example.com/slow',
          source_name: 'example.com',
          is_youtube: false,
          summary: 'Slow.',
          matched_ingredients: ['eggs'],
          extra_ingredients: [],
        },
      ],
    })
    vi.spyOn(api, 'importURL').mockImplementationOnce(() => new Promise((resolve) => {
      resolveImport = resolve
    }))
    await w.findAll('button').find((b) => b.text() === 'Search Internet').trigger('click')
    await flushPromises()
    await w.findAll('button').find((b) => b.text() === 'Import into Culina').trigger('click')
    await vi.advanceTimersByTimeAsync(2000)
    expect(w.text()).toContain('Importing (2s)...')
    resolveImport({ recipe: sampleRecipe, provider: 'agy' })
    await flushPromises()
    w.unmount()
  })

  it('App orchestrates navigation, zoom, theme, recipes, timers, and settings', async () => {
    vi.spyOn(api, 'getSettings').mockResolvedValue({
      ai_provider: 'agy', agy_path: '', agy_model: '', gemini_api_key: '', gemini_model: 'gemini-2.5-flash', gemini_direct_video: true, theme: 'auto', text_scale: 100,
    })
    vi.spyOn(api, 'saveSettings').mockImplementation(async (s) => s)
    vi.spyOn(api, 'meta').mockResolvedValue({
      data_dir: '/data', exports_dir: '/data/exports', recipe_count: 1, unchecked_items: 2,
      categories: [{ name: 'Dinner', count: 1 }], tags: [{ name: 'garlic', count: 1 }],
      tools: { agy: { found: true, version: '1.6.4' }, yt_dlp: { found: true, version: '2026' } },
      lan: { running: true, port: 8765, urls: ['http://192.168.1.118:8765'] },
    })
    vi.spyOn(api, 'listRecipes').mockResolvedValue([sampleRecipe])
    vi.spyOn(api, 'listShoppingLists').mockResolvedValue([{ id: 1, name: 'Groceries', unchecked_count: 2 }])
    vi.spyOn(api, 'getRecipe').mockResolvedValue(sampleRecipe)
    vi.spyOn(api, 'randomRecipe').mockResolvedValue(sampleRecipe)
    vi.spyOn(api, 'createRecipe').mockResolvedValue(sampleRecipe)
    vi.spyOn(api, 'updateRecipe').mockResolvedValue({ ...sampleRecipe, favorite: true })
    vi.spyOn(api, 'deleteRecipe').mockResolvedValue({ ok: true })
    vi.spyOn(api, 'addRecipeToShoppingList').mockResolvedValue({ added: 2 })
    vi.spyOn(api, 'listMealPlans').mockResolvedValue([])
    vi.spyOn(api, 'listShoppingItems').mockResolvedValue([])

    const w = mount(App)
    await flushPromises()
    expect(w.text()).toContain('Garlic Chicken')

    // Zoom & theme controls
    await w.find('button[title="Larger text"]').trigger('click')
    await flushPromises()
    expect(document.documentElement.style.fontSize).toBe('110%')
    await w.find('button[title="Smaller text"]').trigger('click')
    await flushPromises()
    await w.find('button[title="Reset text size"]').trigger('click')
    await flushPromises()
    await w.find('button[title="Toggle color theme"]').trigger('click')
    await flushPromises()
    await w.find('button[title="Toggle color theme"]').trigger('click')
    await flushPromises()
    await w.find('button[title="Toggle color theme"]').trigger('click')
    await flushPromises()

    // Sidebar filters & navigation
    await w.findAll('.chip')[0].trigger('click') // category Dinner
    await flushPromises()
    await w.findAll('.chip')[1].trigger('click') // tag garlic
    await flushPromises()
    await w.find('.recipe-card').trigger('click')
    await flushPromises()
    await w.findAll('button').find((b) => b.text().includes('Start 7 min timer')).trigger('click')
    await flushPromises()
    expect(w.text()).toContain('7:00')
    await vi.advanceTimersByTimeAsync(1000)
    await w.find('.timer-dock button').trigger('click')
    await w.findAll('button').find((b) => b.text() === 'Add to Shopping List').trigger('click')
    await flushPromises()

    // New recipe -> save
    await w.findAll('button').find((b) => b.text() === '+ New Recipe').trigger('click')
    await flushPromises()
    await w.find('input[required]').setValue('New Dish')
    await w.find('form').trigger('submit')
    await flushPromises()

    // Switch through all sidebar views
    const navs = w.findAll('.nav-item')
    await navs[1].trigger('click') // Find by Ingredients
    await navs[2].trigger('click') // Meal Planner
    await navs[3].trigger('click') // Shopping List
    await navs[4].trigger('click') // Settings
    await flushPromises()
    await w.find('form').trigger('submit') // Save settings
    await flushPromises()

    // Delete from detail after opening random
    await w.find('.brand').trigger('click')
    await flushPromises()
    await w.findAll('button').find((b) => b.text() === 'Surprise Me').trigger('click')
    await flushPromises()
    await w.findAll('button').find((b) => b.text() === 'Delete').trigger('click')
    await flushPromises()
    w.unmount()
  })
})
