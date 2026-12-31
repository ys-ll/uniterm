package session

import (
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/ys-ll/uniterm/backend/credentials"
	"github.com/ys-ll/uniterm/backend/utils"
	"golang.org/x/crypto/ssh"
)

// sshAuthFallbackError marks a keyboard-interactive callback failure that may
// fall through to the next configured auth method, such as an unattended
// auto-answer receiving a prompt shape it cannot fill. Other callback errors
// (user cancellation, timeout, TOTP failure) abort the handshake so their real
// error is not replaced by the next method's generic auth failure.
type sshAuthFallbackError struct {
	err error
}

func (e *sshAuthFallbackError) Error() string { return e.err.Error() }
func (e *sshAuthFallbackError) Unwrap() error { return e.err }

// savedPasswordRefused marks the unattended "wrong password" error.
const savedPasswordRefused = "authentication failed (wrong password?)"

// savedPasswordChallenge answers a keyboard-interactive challenge with the
// saved password. A password login asks exactly one hidden question, but the
// server advertises the "password" method name separately from the prompt
// wording — hosts that disable "password" auth (appliance firmware, PAM-only
// setups) still send one non-echoed prompt, so the answer does not depend on
// the prompt's exact text. OpenSSH delivers its post-authentication account
// notice as a zero-question round; answering that round with empty answers
// lets the handshake finish — real OpenSSH servers send it on every
// successful PAM login, so it must not trip the repeated-prompt guard.
// OTP-shaped prompts are excluded: they expect a code, not the password
// (TOTP-enabled connections route through automaticTOTPChallenge instead).
// Any other shape fails closed: unattended callers must never block waiting
// for manual input.
func savedPasswordChallenge(config ConnectionConfig) ssh.KeyboardInteractiveChallenge {
	var answered bool
	return func(_ string, _ string, questions []string, echos []bool) ([]string, error) {
		if len(questions) == 0 {
			// Completion round: no prompts to answer and the one saved
			// password stays available for a later real prompt.
			return nil, nil
		}
		if answered || config.otpAlreadySent() {
			// The server came back with another prompt: the saved password
			// was rejected and there is nobody to retype it unattended.
			return nil, fmt.Errorf("ssh: %s", savedPasswordRefused)
		}
		if config.Password == "" || credentials.IsEncrypted(config.Password) ||
			len(questions) != 1 || len(echos) != 1 || echos[0] || otpPrompt.MatchString(questions[0]) {
			return nil, &sshAuthFallbackError{err: fmt.Errorf("ssh: keyboard-interactive prompt cannot be answered automatically")}
		}
		answered = true
		return []string{config.Password}, nil
	}
}

func makeSSHAuthMethods(config ConnectionConfig, kbCallback ssh.KeyboardInteractiveChallenge) ([]ssh.AuthMethod, error) {
	methods, _, err := makeSSHAuthMethodsForAttempt(config, kbCallback)
	return methods, err
}

func makeSSHAuthMethodsForAttempt(config ConnectionConfig, kbCallback ssh.KeyboardInteractiveChallenge) ([]ssh.AuthMethod, func(), error) {
	methods, cleanup, _, err := makeSSHAuthMethodsForAttemptWithCallback(config, kbCallback)
	return methods, cleanup, err
}

// makeSSHAuthMethodsForAttemptWithCallback additionally returns a
// [ssh.ClientAuthCallback] that aborts the handshake when kbCallback failed
// with a terminal error. Without it x/crypto treats keyboard-interactive
// callback errors as a plain auth failure and silently falls through to the
// following method, masking cancellation, timeout and TOTP errors.
func makeSSHAuthMethodsForAttemptWithCallback(config ConnectionConfig, kbCallback ssh.KeyboardInteractiveChallenge) ([]ssh.AuthMethod, func(), ssh.ClientAuthCallback, error) {
	var methods []ssh.AuthMethod
	cleanup := func() {}

	if appendsOTP(config) {
		kbCallback = appendedOTPChallenge(config, kbCallback)
	} else if config.TOTPEnabled && config.AuthType != "kerberos" {
		kbCallback = automaticTOTPChallenge(config, kbCallback)
	}

	var authCallback ssh.ClientAuthCallback
	if kbCallback != nil {
		inner := kbCallback
		var mu sync.Mutex
		var callbackErr error
		kbCallback = func(user, instruction string, questions []string, echos []bool) ([]string, error) {
			answers, err := inner(user, instruction, questions, echos)
			if err != nil {
				var fallback *sshAuthFallbackError
				if !errors.As(err, &fallback) {
					mu.Lock()
					if callbackErr == nil {
						callbackErr = err
					}
					mu.Unlock()
				}
			}
			return answers, err
		}
		authCallback = func(*ssh.ClientAuthContext) (ssh.AuthMethod, error) {
			mu.Lock()
			defer mu.Unlock()
			if callbackErr != nil {
				return nil, callbackErr
			}
			return nil, nil
		}
	}

	// Password logins offer keyboard-interactive before the "password" method,
	// matching OpenSSH's default PreferredAuthentications order. OpenSSH's PAM
	// stack caches the result of the last auth method on the connection: when
	// the "password" method runs first and fails (for example on an account
	// that needs a PAM OTP), a following keyboard-interactive success leaves
	// pam_setcred() replaying the failed chain. sshd treats that as fatal and
	// closes the connection right after sending USERAUTH_SUCCESS. Trying
	// keyboard-interactive first avoids that failed method entry while keeping
	// both methods available for servers that only advertise "password".
	kbAppended := false
	if config.AuthType == "password" && kbCallback != nil {
		kb := ssh.KeyboardInteractive(kbCallback)
		if appendsOTP(config) {
			// A refused password+code is not repeated by the "password"
			// method, so give the user one chance to type it here.
			kb = ssh.RetryableAuthMethod(kb, 2)
		}
		methods = append(methods, kb)
		kbAppended = true
	}

	switch config.AuthType {
	case "password":
		// A still-encrypted (enc:v1) password means the vault is locked or the
		// load path didn't decrypt this field — never send ciphertext to the
		// server as a password. The keyboard-interactive fallback below still
		// gives the user a real prompt.
		if !credentials.IsEncrypted(config.Password) {
			methods = append(methods, passwordMethod(config))
		}
	case "key", "keyText":
		if signer, ok := parseAuthKeySigner(config); ok {
			methods = append(methods, ssh.PublicKeys(signer))
		} else if pub, ok := publicKeyFromFile(config); ok {
			method, release, err := agentPublicKeyAuthMethod(pub, config.KeyPath)
			if err != nil {
				return nil, cleanup, authCallback, err
			}
			cleanup = release
			methods = append(methods, method)
		}
	case "kerberos":
		method, release, err := kerberosAuthMethodWithCleanup(config.Host, config.KerberosRealm)
		if err != nil {
			return nil, cleanup, authCallback, err
		}
		cleanup = release
		methods = append(methods, method)
	case "agent":
		method, release, err := localAgentAuthMethod()
		if err != nil {
			return nil, cleanup, authCallback, err
		}
		cleanup = release
		methods = append(methods, method)
	}

	// Kerberos and agent authentication must report their own errors instead
	// of silently falling through to an SSH password prompt.
	if !kbAppended && kbCallback != nil && config.AuthType != "kerberos" && (config.AuthType != "agent" || config.TOTPEnabled) {
		methods = append(methods, ssh.KeyboardInteractive(kbCallback))
	}

	return methods, cleanup, authCallback, nil
}

// buildAuthMethods returns the auth methods used by non-interactive SIP sessions
// (SFTP, server monitor) that dial via dialSSHTCP. It shares parsePrivateKeyFile
// with the interactive SSH session so an encrypted private key + its passphrase
// (config.Password) authenticates identically everywhere — the "秘钥加密码" case
// from issue #647. Password auth additionally offers the saved password over
// keyboard-interactive for hosts that only advertise that method. Unattended
// callers never block: unknown or repeated questions fail without waiting for
// input (with automatic TOTP the keyboard-interactive wrapper answers password
// and OTP prompts, everything else fails closed).
func buildAuthMethods(config ConnectionConfig) ([]ssh.AuthMethod, error) {
	methods, _, err := buildAuthMethodsWithCleanup(config)
	return methods, err
}

func buildAuthMethodsWithCleanup(config ConnectionConfig) ([]ssh.AuthMethod, func(), error) {
	methods, cleanup, err := buildPrimaryAuthMethods(config)
	if err == nil && config.TOTPEnabled && !appendsOTP(config) && config.AuthType != "kerberos" {
		kb := ssh.KeyboardInteractive(automaticTOTPChallenge(config, nil))
		if isPasswordAuthType(config.AuthType) {
			methods = append([]ssh.AuthMethod{kb}, methods...)
		} else {
			methods = append(methods, kb)
		}
	}
	return methods, cleanup, err
}

// isPasswordAuthType reports whether buildPrimaryAuthMethods routes authType
// through its password branch (including unset or unknown values).
func isPasswordAuthType(authType string) bool {
	switch authType {
	case "key", "keyText", "kerberos", "agent":
		return false
	default:
		return true
	}
}

func buildPrimaryAuthMethods(config ConnectionConfig) ([]ssh.AuthMethod, func(), error) {
	cleanup := func() {}
	switch config.AuthType {
	case "key", "keyText":
		signer, ok := parseAuthKeySigner(config)
		if !ok {
			if pub, isPub := publicKeyFromFile(config); isPub {
				method, release, err := agentPublicKeyAuthMethod(pub, config.KeyPath)
				if err != nil {
					return nil, cleanup, err
				}
				return []ssh.AuthMethod{method}, release, nil
			}
			return nil, cleanup, utils.UserErr("ssh_key_unavailable", keySourceLabel(config))
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, cleanup, nil
	case "kerberos":
		method, release, err := kerberosAuthMethodWithCleanup(config.Host, config.KerberosRealm)
		if err != nil {
			return nil, cleanup, err
		}
		return []ssh.AuthMethod{method}, release, nil
	case "agent":
		method, release, err := localAgentAuthMethod()
		if err != nil {
			return nil, cleanup, err
		}
		return []ssh.AuthMethod{method}, release, nil
	default: // "", "password" and any unknown type fall back to password
		// Unattended dial: a still-encrypted (enc:v1) password means the vault
		// is locked — there is no interactive prompt to fall back on, so fail
		// with the vault error instead of sending ciphertext as a password.
		if credentials.IsEncrypted(config.Password) {
			return nil, cleanup, utils.UserErr("vault_locked")
		}
		methods := make([]ssh.AuthMethod, 0, 2)
		// Keyboard-interactive comes before ssh.Password: x/crypto only
		// attempts methods the server advertises, so hosts that disable the
		// "password" method still match keyboard-interactive; hosts that only
		// advertise "password" fall through to the method below. Unattended
		// callers never prompt: unknown or repeated questions fail closed.
		// TOTP-enabled connections prepend the automatic wrapper in
		// buildAuthMethodsWithCleanup instead (two keyboard-interactive
		// methods would make only the first one run). Ordering it first also
		// avoids OpenSSH's PAM setcred failure after a failed "password" method
		// on servers with both methods — see makeSSHAuthMethodsForAttempt.
		if config.Password != "" && (!config.TOTPEnabled || appendsOTP(config)) {
			methods = append(methods, ssh.KeyboardInteractive(appendedOTPChallenge(config, savedPasswordChallenge(config))))
		}
		methods = append(methods, passwordMethod(config))
		return methods, cleanup, nil
	}
}

// parseAuthKeySigner returns the SSH signer for an authType of "key" or
// "keyText". "keyText" parses the inline PEM text from KeyContent directly;
// "key" reads the private-key file at KeyPath. The passphrase (config.Password)
// decrypts an encrypted key in both cases. Returns (nil, false) on any error;
// the caller falls back to other auth methods so the SSH handshake surfaces a
// meaningful error to the user.
func parseAuthKeySigner(config ConnectionConfig) (ssh.Signer, bool) {
	if config.AuthType == "keyText" {
		return parsePrivateKey([]byte(config.KeyContent), config.Password)
	}
	return parsePrivateKeyFile(config.KeyPath, config.Password)
}

// keySourceLabel names the key source for error messages — the file path for
// "key", or a friendly label for inline "keyText" content.
func keySourceLabel(config ConnectionConfig) string {
	if config.AuthType == "keyText" {
		return "inline private key text"
	}
	return config.KeyPath
}

// parsePrivateKeyFile reads the private key at path and parses it via
// parsePrivateKey. A leading "~" in path (as written in OpenSSH config
// IdentityFile lines) is expanded to the user's home directory first.
// Returns (nil, false) on any error.
func parsePrivateKeyFile(path, passphrase string) (ssh.Signer, bool) {
	key, err := os.ReadFile(utils.ExpandHomePath(path))
	if err != nil {
		return nil, false
	}
	return parsePrivateKey(key, passphrase)
}

// parsePrivateKey parses a private key from raw bytes, using passphrase when
// the key is encrypted. Returns (nil, false) on any error.
func parsePrivateKey(key []byte, passphrase string) (ssh.Signer, bool) {
	if isPPK(key) {
		signer, err := parsePPK(key, passphrase)
		return signer, err == nil
	}
	if passphrase != "" {
		signer, err := ssh.ParsePrivateKeyWithPassphrase(key, []byte(passphrase))
		if err != nil {
			return nil, false
		}
		return signer, true
	}
	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		return nil, false
	}
	return signer, true
}
