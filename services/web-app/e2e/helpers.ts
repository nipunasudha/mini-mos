import { randomBytes } from 'node:crypto'
import { expect, type Page } from '@playwright/test'

export async function signInAsAdmin(page: Page) {
  await page.goto('/')
  await page.getByRole('button', { name: 'Sign in as admin' }).click()
  await expect(page.getByRole('heading', { name: 'Clients', exact: true })).toBeVisible()
}

/** Creates a client through the admin pages, leaves the admin on its page, and returns the ID. */
export async function createClient(page: Page): Promise<{ id: string; name: string }> {
  const name = `Test ${randomBytes(3).toString('hex')}`
  await signInAsAdmin(page)
  await page.getByLabel('Name').fill(name)
  await page.getByRole('button', { name: 'Create client' }).click()
  await page.waitForURL(/\/admin\/clients\/c-/)
  await expect(page.getByRole('heading', { name })).toBeVisible()
  return { id: page.url().split('/').at(-1) as string, name }
}

export async function signInAsClient(page: Page, id: string) {
  await page.goto('/')
  await page.getByRole('combobox', { name: 'Client' }).selectOption(id)
  await page.getByRole('button', { name: 'Sign in as client' }).click()
  await expect(page.getByRole('heading', { name: 'Pots and bills' })).toBeVisible()
}

export async function deposit(page: Page, amount: string) {
  await page.getByLabel('Amount in dollars').fill(amount)
  await page.getByRole('button', { name: 'Deposit', exact: true }).click()
  await expect(page.getByText('deposited and split into your pots')).toBeVisible()
}

export const phoneBill = (page: Page) => page.locator('[data-bill=phone]')
export const pot = (page: Page, name: string) => page.locator(`[data-pot=${name}]`)
