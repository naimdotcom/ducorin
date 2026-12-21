package auth

import (
	"crypto/subtle"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

const totpPeriodSeconds = 30

var totpOptions = totp.ValidateOpts{Period: totpPeriodSeconds, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}

func newTOTPKey(accountName string) (*otp.Key, error) {
	return totp.Generate(totp.GenerateOpts{
		Issuer:      "Ducorin",
		AccountName: accountName,
		Period:      totpPeriodSeconds,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
}

// matchTOTPStep checks the code against the previous, current and next 30-second step (clock drift)
// and returns the matching step, so the caller can refuse a code that was already used.
func matchTOTPStep(secret, code string, now time.Time) (int64, bool) {
	currentStep := now.Unix() / totpPeriodSeconds
	for _, step := range []int64{currentStep - 1, currentStep, currentStep + 1} {
		expected, err := totp.GenerateCodeCustom(secret, time.Unix(step*totpPeriodSeconds, 0), totpOptions)
		if err != nil {
			return 0, false
		}
		if subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}
