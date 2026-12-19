import { expect, type Page, test } from '@playwright/test'
import { createClient, deposit, phoneBill, signInAsClient } from './helpers'

const live = (page: Page) => expect(page.getByText('Live', { exact: true })).toBeVisible()
const row = (page: Page, type: string) => page.locator(`[data-type="${type}"]`)

test('a deposit can be followed through the panel', async ({ page }) => {
  const { id } = await createClient(page)
  await signInAsClient(page, id)
  await live(page)
  await expect(page.getByText('No messages yet')).toBeVisible()

  // The lamps are only on for a moment, so start watching before the deposit.
  const lit = Promise.all(
    [
      'ledger-outbox',
      'outbox-kafka',
      'kafka-scheduler',
      'scheduler-ledger',
      'ledger-bank',
      'bank-ledger',
    ].map((track) => page.locator(`[data-lit="${track}"]`).first().waitFor({ state: 'attached' })),
  )
  await deposit(page, '2500')
  await lit
  for (const type of [
    'deposits.allocated',
    'pots.shortfall',
    'payment.requested',
    'payment.sent',
    'payment.settled',
  ]) {
    await expect(row(page, type).first()).toBeVisible()
  }
  // The page follows the stream without a reload.
  await expect(phoneBill(page)).toHaveAttribute('data-status', 'paid')

  await row(page, 'payment.settled').locator('summary').click()
  await expect(row(page, 'payment.settled')).toContainText('"amount_cents": 4500')
  await expect(row(page, 'payment.settled')).toContainText('payments, partition')

  // After a reload the same messages are back, but they are old: nothing lights up.
  await page.reload()
  await live(page)
  await expect(row(page, 'payment.settled')).toBeVisible()
  await expect(page.locator('[data-lit]')).toHaveCount(0)
})

test('a client sees only their own messages, the admin sees everybody’s', async ({ page, context }) => {
  const a = await createClient(page)
  const b = await createClient(page)
  for (const { id } of [a, b]) {
    const client = await context.newPage()
    await signInAsClient(client, id)
    await live(client)
    await deposit(client, '2500')
    await expect(row(client, 'payment.settled')).toBeVisible()
    const keys = await client
      .locator('li[data-key]')
      .evaluateAll((rows) => rows.map((r) => r.getAttribute('data-key')))
    expect(new Set(keys)).toEqual(new Set([id]))
    // The bank's payments belong to everybody, so a client does not get them.
    await client.getByRole('button', { name: /^bank-emulator/ }).click()
    await client.getByText('Raw state').click()
    await expect(client.getByLabel('State of bank-emulator')).not.toContainText('reference')
    await client.close()
  }
  for (const { id } of [a, b]) {
    await page.getByLabel('Show client').selectOption(id)
    await expect(row(page, 'payment.settled')).toHaveCount(1)
  }
  await page.getByRole('button', { name: /^ledger-api/ }).click()
  await expect(page.getByText('every transaction adds up to zero')).toBeVisible()
})

test('the streams need the right session', async ({ page, browser }) => {
  const { id } = await createClient(page)
  const context = await browser.newContext()
  const client = await context.newPage()
  expect((await context.request.get('/client/stream')).status()).toBe(401)
  await signInAsClient(client, id)
  const [cookie] = await context.cookies(`${new URL(client.url()).origin}/client`)
  const headers = { cookie: `client_session=${cookie.value}; admin_session=${cookie.value}` }
  expect((await context.request.get('/admin/stream', { headers })).status()).toBe(401)
})

test('the pages work while the panel is disconnected', async ({ page }) => {
  const { id } = await createClient(page)
  await page.route('**/client/stream', (route) => route.fulfill({ status: 503 }))
  await signInAsClient(page, id)
  await expect(page.getByText('Disconnected, trying again')).toBeVisible()
  await deposit(page, '2500')
  await expect(phoneBill(page)).toHaveAttribute('data-status', 'paid')
  await page.unroute('**/client/stream')
  await live(page)
  await expect(row(page, 'payment.settled')).toBeVisible()
})
