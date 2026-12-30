package httpapi

import "testing"

func TestRandomVerificationCodeIsSixDigits(t *testing.T) {
	for range 100 {
		code, err := randomVerificationCode()
		if err != nil {
			t.Fatal(err)
		}
		if !isVerificationCode(code) {
			t.Fatalf("verification code = %q", code)
		}
	}
}

func TestIsVerificationCode(t *testing.T) {
	for _, test := range []struct {
		value string
		valid bool
	}{
		{value: "012345", valid: true},
		{value: "12345", valid: false},
		{value: "1234567", valid: false},
		{value: "12345a", valid: false},
		{value: "１２３４５６", valid: false},
	} {
		if got := isVerificationCode(test.value); got != test.valid {
			t.Errorf("isVerificationCode(%q) = %t, want %t", test.value, got, test.valid)
		}
	}
}
