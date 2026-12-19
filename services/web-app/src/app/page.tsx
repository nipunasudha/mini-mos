import { connection } from 'next/server'
import { clientsToChooseFrom } from '@/lib/sign-in'
import type { Client } from '@/lib/types'
import { signInAsAdmin, signInAsClient } from './actions'
import styles from './page.module.css'

export default async function SignIn() {
  await connection() // the client list is read for each visit, never at build time
  const clients: Client[] | null = await clientsToChooseFrom().catch(() => null)
  return (
    <main className={styles.page}>
      <header className={styles.intro}>
        <h1>See how bills get paid</h1>
        <p>
          mini-MOS splits a client&rsquo;s pay into pots and pays their bills through a bank. Come in as a
          client or as the admin. You can be both at once, in two tabs.
        </p>
      </header>
      <div className={styles.doors}>
        <form action={signInAsClient} className={styles.door} data-role="client">
          <h2>Client</h2>
          <p>See your pots, bills and transactions, and make a deposit.</p>
          {clients === null ? (
            <p className="bad" role="alert">
              ledger-api is not answering, so the client list is missing. Reload this page once it is up.
            </p>
          ) : clients.length === 0 ? (
            <p>There are no clients yet. Enter as the admin to create one.</p>
          ) : (
            <>
              <label className="field">
                Client
                <select name="client_id" required>
                  {clients.map((client) => (
                    <option key={client.client_id} value={client.client_id}>
                      {client.name} ({client.client_id})
                    </option>
                  ))}
                </select>
              </label>
              <button type="submit">Sign in as client</button>
            </>
          )}
        </form>
        <form action={signInAsAdmin} className={styles.door} data-role="admin">
          <h2>Admin</h2>
          <p>See every client, create new ones, and make the bank send a payment back.</p>
          <button type="submit">Sign in as admin</button>
        </form>
      </div>
      <p className="quiet">This is a demo. There are no passwords, so keep it on your own machine.</p>
    </main>
  )
}
