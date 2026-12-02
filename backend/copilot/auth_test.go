package copilot

import (
	"strings"
	"testing"

	"github.com/microsoft/copilot-sdk/go/v2/rpc"
)

func TestChallengeFromStepReturnsDeviceCodeFields(t *testing.T) {
	challenge, err := ChallengeFromStep(rpc.AuthLoginStepDeviceCode{
		UserCode:        "ABCD-EFGH",
		VerificationURI: "https://github.com/login/device",
		ExpiresIn:       600,
		Interval:        5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if challenge.UserCode != "ABCD-EFGH" || challenge.VerificationURI != "https://github.com/login/device" || challenge.ExpiresIn != 600 || challenge.Interval != 5 {
		t.Fatalf("challenge = %#v", challenge)
	}
}

func TestChallengeFromStepRejectsUnsupportedLoginStep(t *testing.T) {
	_, err := ChallengeFromStep(rpc.AuthLoginStepAwaiting{})
	if err == nil {
		t.Fatal("ChallengeFromStep() error = nil, want unsupported-step error")
	}
}

func TestLoginResultErrorExplainsPlaintextConsentIsDenied(t *testing.T) {
	err := LoginResultError(rpc.AuthLoginResultStatusNeedsPlaintextConsent)
	if err == nil {
		t.Fatal("LoginResultError() error = nil, want secure-storage explanation")
	}
	if got := err.Error(); !strings.Contains(got, "secure credential storage") || !strings.Contains(got, "will not store your token in plaintext") {
		t.Fatalf("LoginResultError() = %q, want secure-storage and plaintext-denial explanation", got)
	}
}

func TestCompletedResultFromStepAcceptsSDKPointerAndValueForms(t *testing.T) {
	for name, step := range map[string]rpc.AuthLoginStep{
		"pointer": &rpc.AuthLoginStepCompleted{Result: rpc.AuthLoginResultDto{Status: rpc.AuthLoginResultStatusCompleted}},
		"value":   rpc.AuthLoginStepCompleted{Result: rpc.AuthLoginResultDto{Status: rpc.AuthLoginResultStatusCompleted}},
	} {
		t.Run(name, func(t *testing.T) {
			result, err := CompletedResultFromStep(step)
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != rpc.AuthLoginResultStatusCompleted {
				t.Fatalf("result status = %q, want completed", result.Status)
			}
		})
	}
}
