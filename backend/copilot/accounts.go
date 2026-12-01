package copilot

import "github.com/microsoft/copilot-sdk/go/v2/rpc"

// AccountSummary is the non-secret account projection exposed to uniTerm's UI.
// Credential material remains owned by the Copilot runtime.
type AccountSummary struct {
	ID                 string `json:"id"`
	Kind               string `json:"kind"`
	Host               string `json:"host"`
	Login              string `json:"login"`
	Label              string `json:"label,omitempty"`
	Active             bool   `json:"active"`
	SupportsInference  bool   `json:"supportsInference"`
	UsableForInference bool   `json:"usableForInference"`
	Health             string `json:"health,omitempty"`
	StatusMessage      string `json:"statusMessage,omitempty"`
}

// SummarizeAccounts strips SDK account records down to GitHub account metadata.
// It intentionally ignores non-GitHub identities and never forwards credentials.
func SummarizeAccounts(accounts []rpc.Account) []AccountSummary {
	result := make([]AccountSummary, 0, len(accounts))
	for _, account := range accounts {
		if account.Kind != rpc.AccountKindGitHub && account.Kind != rpc.AccountKindGitHubEnterpriseCloud {
			continue
		}

		summary := AccountSummary{
			ID:                account.AccountID,
			Kind:              string(account.Kind),
			Host:              account.Host,
			Login:             account.Login,
			Active:            account.Active,
			SupportsInference: account.SupportsInference,
		}
		if account.Label != nil {
			summary.Label = *account.Label
		}
		if account.Health != nil {
			summary.Health = string(*account.Health)
		}
		if account.StatusMessage != nil {
			summary.StatusMessage = *account.StatusMessage
		}
		canSelect := account.Switchable != nil && *account.Switchable
		summary.UsableForInference = account.SupportsInference && summary.Health == string(rpc.AccountHealthAvailable) && (account.Active || canSelect)
		result = append(result, summary)
	}
	return result
}
