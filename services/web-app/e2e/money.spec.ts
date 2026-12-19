import { expect, test } from '@playwright/test'
import { createClient, deposit, phoneBill, pot, signInAsClient } from './helpers'

test('a deposit pays a bill, and both sides see it', async ({ page, context }) => {
  const { id, name } = await createClient(page)

  // The same browser is now both: the admin in one tab and the client in the other.
  const client = await context.newPage()
  await signInAsClient(client, id)
  await expect(client.getByText(`Client: ${name}`)).toBeVisible()
  await deposit(client, '2500.00')
  await expect(phoneBill(client)).toHaveAttribute('data-status', 'paid')
  await expect(pot(client, 'phone')).toContainText('$5.00') // 50.00 in, 45.00 paid
  await expect(phoneBill(page)).toHaveAttribute('data-status', 'paid')

  await client.getByRole('link', { name: 'Transactions' }).click()
  await expect(client.getByText('Bill paid')).toBeVisible()
  await expect(client.getByText('Deposit split into pots')).toBeVisible()
})

test('a returned payment is refunded, then paid after the next deposit', async ({ page, context }) => {
  const { id } = await createClient(page)
  await page.getByRole('combobox', { name: 'Payments to return' }).selectOption('1')
  await page.getByRole('button', { name: 'Set returns' }).click()
  await expect(page.getByText('The bank will return the next payment.')).toBeVisible()
  await expect(page.getByText('Still to return: 1')).toBeVisible()

  const client = await context.newPage()
  await signInAsClient(client, id)
  await deposit(client, '2500')
  await expect(phoneBill(client)).toContainText('returned once')
  await expect(phoneBill(client)).toHaveAttribute('data-status', 'scheduled')
  await expect(pot(client, 'phone')).toContainText('$50.00')
  await expect(page.getByText('Still to return: 0')).toBeVisible()

  await deposit(client, '2500')
  await expect(phoneBill(client)).toHaveAttribute('data-status', 'paid')
})

test('a deposit that got no answer is added once when tried again', async ({ page }) => {
  const { id } = await createClient(page)
  await signInAsClient(page, id)
  // The first request reaches the app and the ledger, but its answer is lost on the way back.
  let lost = false
  await page.route('**/client', async (route) => {
    if (route.request().method() !== 'POST' || lost) return route.continue()
    lost = true
    await route.fetch()
    await route.abort()
  })
  await page.getByLabel('Amount in dollars').fill('100')
  await page.getByRole('button', { name: 'Deposit', exact: true }).click()
  await expect(page.getByText('never added twice')).toBeVisible()
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByText('$100.00 deposited')).toBeVisible()
  // The plan puts the first 600.00 of every deposit into rent.
  await expect(pot(page, 'rent')).toContainText('$100.00')
})

test('an impossible amount is refused before anything is sent', async ({ page }) => {
  const { id } = await createClient(page)
  await signInAsClient(page, id)
  for (const amount of ['0', '-5', '1.234', '100000.01']) {
    await page.getByLabel('Amount in dollars').fill(amount)
    await page.getByRole('button', { name: /Deposit|Try again/ }).click()
    await expect(page.getByText('Enter an amount from $0.01')).toBeVisible()
  }
  await expect(pot(page, 'rent')).toContainText('$0.00')
})
