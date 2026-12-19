package ledger

const (
	IncomeAccount   = "external:income"
	PayeesAccount   = "external:payees"
	ClearingAccount = "external:clearing" // sent to the bank, result not known yet
)

// Entry is one leg of a ledger transaction: +credit / -debit.
type Entry struct {
	AccountID   string `json:"account_id"`
	AmountCents int64  `json:"amount_cents"`
}

// DepositEntries debits external:income and credits each pot that got money.
// Zero shares are skipped because ledger_entries forbids zero amounts.
func DepositEntries(clientID string, amount int64, shares []Share) []Entry {
	entries := []Entry{{IncomeAccount, -amount}}
	for _, s := range shares {
		if s.AmountCents > 0 {
			entries = append(entries, Entry{AccountID(clientID, s.Pot), s.AmountCents})
		}
	}
	return entries
}

// PaymentEntries takes the money out of the pot and holds it until the bank reports back.
func PaymentEntries(clientID, pot string, amount int64) []Entry {
	return []Entry{{AccountID(clientID, pot), -amount}, {ClearingAccount, amount}}
}

// SettlementEntries passes held money on to the payee: the bank paid it.
func SettlementEntries(amount int64) []Entry {
	return []Entry{{ClearingAccount, -amount}, {PayeesAccount, amount}}
}

// ReturnEntries puts held money back into the pot: the bank could not pay it.
func ReturnEntries(clientID, pot string, amount int64) []Entry {
	return []Entry{{ClearingAccount, -amount}, {AccountID(clientID, pot), amount}}
}

// Sum must be 0 for every transaction (double-entry invariant).
func Sum(entries []Entry) int64 {
	var total int64
	for _, e := range entries {
		total += e.AmountCents
	}
	return total
}
