package copilot

import (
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
