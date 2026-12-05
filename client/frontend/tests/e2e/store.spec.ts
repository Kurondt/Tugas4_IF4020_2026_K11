import { expect, test, type Page } from '@playwright/test'

async function openPage(page: Page, name: string) {
  await page.getByRole('button', { name: 'Open navigation' }).click()
  await page
    .getByRole('navigation', { name: 'Main' })
    .getByRole('link', { name, exact: true })
    .click()
  await expect(page.getByRole('dialog', { name: 'Navigation' })).toBeHidden()
}

test('activates, checks a balance, tops up, purchases, checks history, and quotes', async ({
  page,
}, info) => {
  const account = `test-${info.project.name}-${Date.now()}`
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Wallet', exact: true })).toBeVisible()
  await openPage(page, 'Accounts')
  await page.getByLabel('Account ID').fill(account)
  const profiles: Record<string, string> = { desktop: 'profile_a', mobile: 'profile_b' }
  await page.getByLabel('CKKS profile').selectOption(profiles[info.project.name] ?? 'profile_a')
  await page.getByRole('button', { name: 'Activate account' }).click()
  await expect(page.getByText('Account activated.')).toBeVisible()
  await expect(page.getByText('Ciphertext · Base64')).toBeVisible()

  const downloadEvent = page.waitForEvent('download')
  await page.getByRole('button', { name: `Export backup for ${account}` }).click()
  const download = await downloadEvent
  expect(download.suggestedFilename()).toBe(`ckks-${account}.zip`)
  const backup = await download.path()
  await page.getByLabel('Account backup (.zip)').setInputFiles(backup)
  await page.getByRole('button', { name: 'Import account' }).click()
  await expect(page.getByText(`Imported ${account}.`)).toBeVisible()

  await openPage(page, 'Wallet')
  await expect(page.getByText('IDR 0.00')).toBeVisible()
  await page.getByLabel('Amount (IDR)').fill('100000')
  await page.getByRole('button', { name: 'Add funds' }).click()
  await expect(page.getByText('IDR 100,000.00')).toBeVisible()
  await page.reload()
  await expect(page.getByText('IDR 100,000.00')).toBeVisible()

  await openPage(page, 'Shop')
  await page.getByRole('button', { name: 'Select Strawberry Cake' }).click()
  await page.getByLabel('Quantity').fill('2')
  await page.getByLabel('Discount').selectOption('COMBO10')
  await page.getByRole('button', { name: 'Submit purchase' }).click()
  await expect(page.getByText('Purchase recorded.')).toBeVisible()
  await expect(page.getByText('IDR 22,000.00')).toBeVisible()
  await expect(page.getByText('IDR 78,000.00')).toBeVisible()

  await openPage(page, 'History')
  await expect(page.getByRole('heading', { name: 'Strawberry Cake' })).toBeVisible()
  await expect(page.getByText('Quantity 2 · COMBO10', { exact: true })).toBeVisible()
  await expect(page.getByText('Encrypted details · Base64')).toBeVisible()

  await openPage(page, 'Batch Quotes')
  const items = page.getByLabel(/^Item \d+$/)
  await items.nth(0).getByLabel('Product').selectOption('PRD-001')
  await items.nth(1).getByLabel('Product').selectOption('PRD-002')
  await page.getByRole('button', { name: 'Calculate quotes' }).click()
  await expect(page.getByText('Shared ciphertext · Base64')).toBeVisible()
  const quotes = page.locator('.quote-results')
  await expect(quotes.getByText('IDR 12,500.00')).toBeVisible()
  await expect(quotes.getByText('IDR 25,000.00')).toBeVisible()
  await openPage(page, 'Wallet')
  await expect(page.getByText('IDR 78,000.00')).toBeVisible()
})

test('opens and dismisses navigation and shows the About banner', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto('/')
  const toggle = page.getByRole('button', { name: 'Open navigation' })
  await toggle.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('dialog', { name: 'Navigation' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(toggle).toBeFocused()

  await openPage(page, 'About')
  await expect(page.getByRole('heading', { name: 'CKKS Store' })).toBeVisible()
  await expect(page.locator('.about-hero img')).toHaveJSProperty('complete', true)
  await page.getByRole('link', { name: 'About the project' }).click()
  await expect(page.getByRole('heading', { name: 'How the store works' })).toBeInViewport()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
    page.viewportSize()!.width,
  )
})

test('shows the unavailable store state and keeps pending keys', async ({ page }, info) => {
  const account = `unavailable-${info.project.name}-${Date.now()}`
  await page.goto('/accounts')
  await page.getByLabel('Account ID').fill(account)
  await page.getByRole('button', { name: 'Activate account' }).click()
  await expect(page.getByRole('alert')).toContainText(
    'This service is not available on the store server yet.',
  )
  const saved = page.getByRole('listitem').filter({ has: page.getByText(account, { exact: true }) })
  await expect(saved).toContainText('Pending activation')
})

test('keeps purchase submission blocked across navigation until history is checked', async ({
  page,
}, info) => {
  await page.goto('/accounts')
  await page.getByLabel('Account ID').fill(`write-review-${info.project.name}-${Date.now()}`)
  await page.getByRole('button', { name: 'Activate account' }).click()
  await expect(page.getByText('Account activated.')).toBeVisible()
  await openPage(page, 'Shop')
  await page.getByRole('button', { name: 'Select Strawberry Cake' }).click()

  let release!: () => void
  const hold = new Promise<void>((resolve) => {
    release = resolve
  })
  await page.route('**/local/accounts/*/transact', async (route) => {
    const response = await route.fetch()
    await hold
    await route.fulfill({
      response,
      status: 502,
      json: { error: 'Check the history before retrying.', uncertain: true },
    })
  })
  await page.getByRole('button', { name: 'Submit purchase' }).click()
  await expect(page.getByRole('button', { name: 'Submitting purchase…' })).toBeDisabled()
  await openPage(page, 'About')
  await openPage(page, 'Shop')
  await page.getByRole('button', { name: 'Select Strawberry Cake' }).click()
  await expect(page.getByRole('button', { name: 'Submitting purchase…' })).toBeDisabled()
  release()
  await expect(page.getByRole('button', { name: 'Submit purchase' })).toBeDisabled()
  await page.reload()
  await page.getByRole('button', { name: 'Select Strawberry Cake' }).click()
  await expect(page.getByRole('button', { name: 'Submit purchase' })).toBeDisabled()

  await page.getByRole('link', { name: 'Check transaction history' }).click()
  await expect(page.getByRole('heading', { name: 'Transaction history' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Strawberry Cake' })).toBeVisible()
  await openPage(page, 'Shop')
  await page.getByRole('button', { name: 'Select Strawberry Cake' }).click()
  await expect(page.getByRole('button', { name: 'Submit purchase' })).toBeEnabled()
})
