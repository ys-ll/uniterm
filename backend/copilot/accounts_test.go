package copilot

import (
	"testing"

	"github.com/microsoft/copilot-sdk/go/v2/rpc"
)

func TestSummarizeAccountsExposesOnlyGitHubAccountMetadata(t *testing.T) {
	label := "Personal GitHub"
	available := rpc.AccountHealthAvailable
	status := "Ready"
	canSwitch := true
	accounts := []rpc.Account{
		{
			AccountID:         "opaque-account-id",
			Kind:              rpc.AccountKindGitHub,
			Host:              "https://github.com",
			Login:             "octocat",
			Label:             &label,
			Active:            true,
			SupportsInference: true,
			Health:            &available,
			StatusMessage:     &status,
			Switchable:        &canSwitch,
		},
		{
			AccountID: "enterprise-account",
			Kind:      rpc.AccountKindEntra,
			Host:      "https://login.microsoftonline.com",
			Login:     "enterprise-user",
		},
	}

	got := SummarizeAccounts(accounts)
	if len(got) != 1 {
		t.Fatalf("SummarizeAccounts() returned %d accounts, want only 1 GitHub account", len(got))
	}
	if got[0].ID != "opaque-account-id" || got[0].Login != "octocat" || got[0].Host != "https://github.com" {
		t.Fatalf("account summary identity = %#v", got[0])
	}
	if !got[0].Active || !got[0].SupportsInference || !got[0].UsableForInference {
		t.Fatalf("account summary availability = %#v", got[0])
	}
	if got[0].Label != label || got[0].StatusMessage != status {
		t.Fatalf("account summary labels = %#v", got[0])
	}
}

func TestSummarizeAccountsDoesNotMarkUnavailableAccountsInferenceReady(t *testing.T) {
	canSwitch := false
	unavailable := rpc.AccountHealthUnavailable
	accounts := []rpc.Account{
		{
			AccountID:         "unavailable-account",
			Kind:              rpc.AccountKindGitHub,
			Host:              "https://github.com",
			Login:             "octocat",
			SupportsInference: true,
			Health:            &unavailable,
			Switchable:        &canSwitch,
		},
	}

	got := SummarizeAccounts(accounts)
	if len(got) != 1 {
		t.Fatalf("SummarizeAccounts() returned %d accounts, want 1", len(got))
	}
	if got[0].UsableForInference {
		t.Fatalf("unavailable account was marked inference-ready: %#v", got[0])
	}
}
