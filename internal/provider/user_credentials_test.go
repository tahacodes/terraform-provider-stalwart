package provider

import (
	"reflect"
	"testing"
)

func TestPatchPasswords(t *testing.T) {
	raw := map[string]any{
		"0":  map[string]any{"@type": "AppPassword"},
		"1":  map[string]any{"@type": "Password"},
		"2":  map[string]any{"@type": "ApiKey"},
		"10": map[string]any{"@type": "Password"},
		"11": map[string]any{"@type": "Passkey"},
	}
	first := map[string]any{"@type": "Password", "secret": "new", "otpUrl": maskedSecret}
	second := map[string]any{"@type": "Password", "expiresAt": "2030-01-01T00:00:00Z"}
	added := map[string]any{"@type": "Password", "secret": "another"}
	for _, tc := range []struct {
		name          string
		desired, want map[string]any
	}{
		{"remove all passwords", map[string]any{}, map[string]any{"credentials/1": nil, "credentials/10": nil}},
		{"rotate and remove", map[string]any{"0": first}, map[string]any{"credentials/1/secret": "new", "credentials/10": nil}},
		{"edit and append", map[string]any{"0": first, "1": second, "2": added}, map[string]any{"credentials/1/secret": "new", "credentials/10/expiresAt": second["expiresAt"], "credentials/12": added}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			patch := map[string]any{}
			if err := patchPasswords(patch, raw, tc.desired); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(patch, tc.want) {
				t.Fatalf("got %v, want %v", patch, tc.want)
			}
		})
	}
}
