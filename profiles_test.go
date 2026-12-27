package main

import "testing"

func TestParseProfiles(t *testing.T) {
	ids, err := parseProfiles("work,personal_2")
	if err != nil || len(ids) != 2 || ids[0] != "work" || ids[1] != "personal_2" {
		t.Fatalf("valid list: %v %v", ids, err)
	}
	for _, bad := range []string{"", "work,work", "../profile", "--arg", "a b", "a,"} {
		if _, err := parseProfiles(bad); err == nil {
			t.Fatalf("invalid profile list accepted: %q", bad)
		}
	}
}
