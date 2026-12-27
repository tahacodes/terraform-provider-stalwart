package provider

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestPatchPasswords(t *testing.T) {
	raw := map[string]any{
		"0":  map[string]any{"@type": "AppPassword"},
		"1":  map[string]any{"@type": "Password"},
		"2":  map[string]any{"@type": "ApiKey"},
		"10": map[string]any{"@type": "Password"},
		"11": map[string]any{"@type": "AppPassword"},
	}
	first := map[string]any{"@type": "Password", "secret": "new", "otpAuth": maskedSecret}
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

func TestPasswordStateAfterLegacyRefresh(t *testing.T) {
	// v0.2.5 could save the mask when the server added a second credential.
	for _, d := range generatedResources {
		if d.Name != "user" {
			continue
		}
		attrs := d.Schema.Type().(types.ObjectType).AttributeTypes()
		credentials := func(entries ...any) types.List {
			t.Helper()
			u, err := remoteToObject(t.Context(), attrs, map[string]any{"credentials": entries}, "u")
			if err != nil {
				t.Fatal(err)
			}
			return u.Attributes()["credentials"].(types.List)
		}
		app := map[string]any{"@type": "AppPassword", "credentialId": "a", "secret": maskedSecret}
		login := map[string]any{"@type": "Password", "credentialId": "b", "secret": maskedSecret}
		prior := passwordReference(credentials(app, login))
		state, err := passwordState(t.Context(), prior, credentials(login))
		if err != nil {
			t.Fatal(err)
		}
		items := passwordItems(preserveMasked(prior, state))
		if len(items) != 1 || !items[0].(types.Object).Attributes()["secret"].IsNull() {
			t.Fatal("a mask saved by an older provider must not become a login password")
		}
		return
	}
	t.Fatal("missing user resource")
}

func TestWriteOnlyPasswordPatch(t *testing.T) {
	var r genericResource
	for _, d := range generatedResources {
		if d.Name == "user" {
			r.descriptor = d
			break
		}
	}
	attrs := r.descriptor.Schema.Type().(types.ObjectType).AttributeTypes()
	makeUser := func(entries ...any) types.Object {
		t.Helper()
		user, err := remoteToObject(t.Context(), attrs, map[string]any{"credentials": entries}, "u")
		if err != nil {
			t.Fatal(err)
		}
		return user
	}
	password := func(version float64, secret string) map[string]any {
		entry := map[string]any{"@type": "Password", "secretWoVersion": version}
		if secret != "" {
			entry["secretWo"] = secret
		}
		return entry
	}
	prior := makeUser(password(1, ""), password(1, ""))
	plan := makeUser(password(1, ""), password(2, ""))
	config := makeUser(password(1, "unused"), password(2, "new password"))
	patch, err := r.updatePayload(t.Context(), plan, prior, config)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"0": map[string]any{"@type": "Password"}, "1": map[string]any{"@type": "Password", "secret": "new password"}}
	if !reflect.DeepEqual(patch["credentials"], want) {
		t.Fatal("only the second password should be sent, without version fields")
	}
	if strings.Contains(r.requestError(config, fmt.Errorf("response includes new password")), "new password") {
		t.Fatal("diagnostic exposed the password")
	}
	for _, bad := range []map[string]any{
		{"secretWo": "example"},
		{"secretWoVersion": float64(1)},
		{"secret": "legacy", "secretWo": "example", "secretWoVersion": float64(1)},
	} {
		if validatePasswords(makeUser(bad).Attributes()["credentials"]) == nil {
			t.Fatal("invalid combination was accepted")
		}
	}
}

func TestAccUserWriteOnlyPassword(t *testing.T) {
	const addr = "stalwart_user.write_only"
	t.Setenv("TF_VAR_login_password", "Example-WriteOnly-9842-Zebra")
	config := func(version int, description string) string {
		args := fmt.Sprintf("secret_wo = var.login_password\n    secret_wo_version = %d", version)
		if version == 0 {
			args = `secret = "Migration-Example-3529-Zebra"`
		}
		return fmt.Sprintf(`
variable "login_password" {
  type = string
  sensitive = true
  ephemeral = true
}
data "stalwart_domains" "test" {}
resource "stalwart_user" "write_only" {
  name = "acctest-wo"
  domain_id = tolist(data.stalwart_domains.test.ids)[0]
  description = %q
  credentials = [{
    type = "Password"
    %s
  }]
}
`, description, args)
	}
	check := func(version string) resource.TestCheckFunc {
		return resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(addr, "credentials.0.secret_wo_version", version),
			resource.TestCheckNoResourceAttr(addr, "credentials.0.secret_wo"),
			resource.TestCheckNoResourceAttr(addr, "credentials.0.secret"),
		)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config(1, "new"), Check: check("1")},
			{Config: config(1, "renamed"), Check: check("1")},
			{Config: config(2, "renamed"), Check: check("2")},
			{ResourceName: addr, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"credentials"}},
			{Config: config(0, "legacy"), Check: resource.TestCheckResourceAttrSet(addr, "credentials.0.secret")},
			{Config: config(3, "migrated"), Check: check("3")},
		},
	})
}
