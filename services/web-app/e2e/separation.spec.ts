import { expect, test } from '@playwright/test'
import { createClient, signInAsClient } from './helpers'

test('a signed-out visitor sees neither side', async ({ page }) => {
  for (const path of ['/client', '/client/transactions', '/admin', '/admin/clients/c-1001']) {
    await page.goto(path)
    await expect(page).toHaveURL('/')
  }
})

test('a client cannot use the admin side', async ({ browser }) => {
  const adminContext = await browser.newContext()
  const admin = await adminContext.newPage()
  const { id } = await createClient(admin)

  // Remember a real admin action, to replay it as somebody else.
  const sent = admin.waitForRequest((r) => r.method() === 'POST' && !!r.headers()['next-action'])
  await admin.getByRole('button', { name: 'Set returns' }).click()
  const action = await sent
  await expect(admin.getByText('Still to return: 1')).toBeVisible()
  await admin.getByRole('combobox', { name: 'Payments to return' }).selectOption('0')
  await admin.getByRole('button', { name: 'Set returns' }).click()
  await expect(admin.getByText('Still to return: 0')).toBeVisible()

  const clientContext = await browser.newContext()
  const client = await clientContext.newPage()
  await signInAsClient(client, id)
  for (const path of ['/admin', `/admin/clients/${id}`]) {
    await client.goto(path)
    await expect(client).toHaveURL('/')
  }

  // The client's own cookie, renamed, is not an admin session. Nor does it work on the
  // action itself, at the admin address or at the client's own.
  const [cookie] = await clientContext.cookies(`${new URL(client.url()).origin}/client`)
  expect(cookie.name).toBe('client_session')
  for (const path of [`/admin/clients/${id}`, '/client']) {
    const response = await clientContext.request.post(path, {
      headers: {
        'next-action': action.headers()['next-action'],
        'content-type': action.headers()['content-type'],
        cookie: `client_session=${cookie.value}; admin_session=${cookie.value}`,
      },
      data: action.postDataBuffer() as Buffer,
      maxRedirects: 0,
    })
    expect(await response.text()).not.toContain('The bank will return')
  }
  await admin.reload()
  await expect(admin.getByText('Still to return: 0')).toBeVisible()
})

test('each cookie stays on its own side and is out of reach of scripts', async ({ page, context }) => {
  const { id } = await createClient(page)
  await signInAsClient(page, id)
  const byName = Object.fromEntries((await context.cookies()).map((c) => [c.name, c]))
  for (const [name, path] of [
    ['client_session', '/client'],
    ['admin_session', '/admin'],
  ]) {
    expect(byName[name]).toMatchObject({ path, httpOnly: true, sameSite: 'Lax' })
  }
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL('/')
  await page.goto('/client')
  await expect(page).toHaveURL('/')
  await page.goto('/admin') // signing out of one side leaves the other alone
  await expect(page).toHaveURL('/admin')
})
