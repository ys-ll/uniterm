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
