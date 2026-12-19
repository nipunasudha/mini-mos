import Link from 'next/link'
import { LocalTime } from '@/components/local-time'
import { listClients } from '@/lib/admin-api'
import { CreateClientForm } from './create-client-form'

export default async function AdminHome() {
  const clients = await listClients()
  return (
    <div className="stack">
      <h1>Clients</h1>
      <CreateClientForm />
      <section>
        <h2>All clients</h2>
        {clients.length === 0 ? (
          <p>There are no clients yet. Create one above.</p>
        ) : (
          <table>
            <thead>
              <tr>
                <th scope="col">Name</th>
                <th scope="col">ID</th>
                <th scope="col">Created</th>
              </tr>
            </thead>
            <tbody>
              {clients.map((client) => (
                <tr key={client.client_id}>
                  <td>
                    <Link href={`/admin/clients/${encodeURIComponent(client.client_id)}`}>{client.name}</Link>
                  </td>
                  <td>{client.client_id}</td>
                  <td>
                    <LocalTime iso={client.created_at} withDate />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>
    </div>
  )
}
