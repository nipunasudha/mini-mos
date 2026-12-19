import 'server-only'
import * as ledger from './ledger'

// The sign-in page shows the client list to anyone who can open the app. There are no
// passwords either: this is a demo that only runs on localhost or through a port-forward.
export const clientsToChooseFrom = ledger.listClients
