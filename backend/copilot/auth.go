package copilot

import (
	"errors"
	"fmt"

	"github.com/microsoft/copilot-sdk/go/v2/rpc"
)

// LoginChallenge is safe to expose to the settings UI; it contains only the
// one-time device code and public verification URL, never a reusable token.
type LoginChallenge struct {
	FlowID          string `json:"flowId"`
	UserCode        string `json:"userCode"`
	VerificationURI string `json:"verificationUri"`
	ExpiresIn       int64  `json:"expiresIn"`
	Interval        int64  `json:"interval"`
}

// CompletedResultFromStep extracts the result from the SDK's terminal login step.
// The SDK's generated decoder returns pointers for AuthLoginStep union variants.
func CompletedResultFromStep(step rpc.AuthLoginStep) (rpc.AuthLoginResultDto, error) {
	switch value := step.(type) {
	case rpc.AuthLoginStepCompleted:
		return value.Result, nil
	case *rpc.AuthLoginStepCompleted:
		if value == nil {
			return rpc.AuthLoginResultDto{}, errors.New("Copilot returned an empty completed sign-in step")
		}
		return value.Result, nil
	default:
		kind := "unknown"
		if step != nil {
			kind = string(step.Kind())
		}
		return rpc.AuthLoginResultDto{}, fmt.Errorf("unexpected Copilot sign-in step %q", kind)
	}
}

func LoginResultError(status rpc.AuthLoginResultStatus) error {
	if status == rpc.AuthLoginResultStatusNeedsPlaintextConsent {
		return errors.New("GitHub Copilot could not use secure credential storage; uniTerm will not store your token in plaintext. Check that Windows Credential Manager is available, then try again.")
	}
	return fmt.Errorf("GitHub Copilot sign-in needs unsupported confirmation %q", status)
}

// ChallengeFromStep extracts the GitHub device-code challenge without exposing
// any SDK credential records. Other experimental login steps fail closed.
func ChallengeFromStep(step rpc.AuthLoginStep) (LoginChallenge, error) {
	var device rpc.AuthLoginStepDeviceCode
	switch value := step.(type) {
	case rpc.AuthLoginStepDeviceCode:
		device = value
	case *rpc.AuthLoginStepDeviceCode:
		if value == nil {
			return LoginChallenge{}, errors.New("Copilot returned an empty login step")
		}
		device = *value
	default:
		kind := "unknown"
		if step != nil {
			kind = string(step.Kind())
		}
		return LoginChallenge{}, fmt.Errorf("unsupported Copilot login step %q", kind)
	}
	if device.UserCode == "" || device.VerificationURI == "" {
		return LoginChallenge{}, errors.New("Copilot returned an incomplete device-code challenge")
	}
	return LoginChallenge{
		UserCode:        device.UserCode,
		VerificationURI: device.VerificationURI,
		ExpiresIn:       device.ExpiresIn,
		Interval:        device.Interval,
	}, nil
}
