package store

import "testing"

func TestValidateBranchName(t *testing.T) {
	valid := []string{"main", "feature/orders", "fix-123", "release_1.2", "a"}
	for _, name := range valid {
		if err := ValidateBranchName(name); err != nil {
			t.Errorf("%q should be valid: %v", name, err)
		}
	}

	invalid := []string{
		"",
		"-leading-dash",
		".hidden",
		"has space",
		"double..dot",
		"trailing/",
		"ends.lock",
		"HEAD",
		"head",
		"bad~char",
		"bad:char",
		"bad^char",
		"bad?char",
		"bad*char",
		"bad[char",
		"back\\slash",
		"trailing.",
		"a//b",
		"a@{b}",
	}
	for _, name := range invalid {
		if err := ValidateBranchName(name); err == nil {
			t.Errorf("%q should be rejected", name)
		}
	}

	long := ""
	for i := 0; i < 65; i++ {
		long += "a"
	}
	if err := ValidateBranchName(long); err == nil {
		t.Error("64+ character names should be rejected")
	}
}
