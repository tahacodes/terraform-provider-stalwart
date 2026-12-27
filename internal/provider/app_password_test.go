package provider

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAppPasswordPayloadAndRefresh(t *testing.T) {
	schema := appPasswordSchema()
	attrs := schema.Type().(types.ObjectType).AttributeTypes()
	for _, secret := range []any{nil, "generated"} {
		prior, err := remoteToObject(t.Context(), attrs, map[string]any{
			"accountId": "a", "credentialId": "b", "description": "test", "secret": secret, "rotationVersion": float64(1),
			"expiresAt": "2030-01-01T00:00:00Z", "allowedIps": map[string]any{"127.0.0.1": true},
			"permissions": map[string]any{"@type": "Disable", "permissions": map[string]any{"emailSend": true}},
		}, "a/b")
		if err != nil {
			t.Fatal(err)
		}
		refreshed, err := appPasswordState(t.Context(), prior, map[string]any{"description": "test", "secret": "****"})
		if err != nil {
			t.Fatal(err)
		}
		if !refreshed.Attributes()["secret"].Equal(prior.Attributes()["secret"]) {
			t.Fatal("refresh changed the secret")
		}
		payload, err := appPasswordPayload(t.Context(), refreshed, prior)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"expiresAt": nil, "allowedIps": map[string]any{}, "permissions": map[string]any{"@type": "Inherit"}}
		if !reflect.DeepEqual(payload, want) {
			t.Fatal("patch should only reset the removed restrictions")
		}
	}
}

func TestAccAppPassword(t *testing.T) {
	const user = `
resource "stalwart_domain" "test" {
  name = "acctest-apppassword.com"
  dkim_management = { type = "Manual" }
}
resource "stalwart_user" "test" {
  name = "app-test"
  domain_id = stalwart_domain.test.id
  credentials = [{ type = "Password", secret = "Fixture-Example-5423-Zebra" }]
}
`
	const addr = "stalwart_app_password.test"
	config := func(version int, description, extras string) string {
		return user + fmt.Sprintf(`
resource "stalwart_app_password" "test" {
  account_id = stalwart_user.test.id
  description = %q
  rotation_version = %d
  %s
}
data "stalwart_app_password" "test" {
  account_id = stalwart_user.test.id
  id = stalwart_app_password.test.credential_id
}
data "stalwart_app_passwords" "test" {
  account_id = stalwart_user.test.id
  depends_on = [stalwart_app_password.test]
}
`, description, version, extras)
	}
	var original string
	check := func(rotated bool) resource.TestCheckFunc {
		return func(s *terraform.State) error {
			a := s.RootModule().Resources[addr].Primary.Attributes
			// Early 0.16 servers return usable passwords without the app_ prefix.
			if a["secret"] == "" || a["secret"] == maskedSecret {
				return fmt.Errorf("missing generated app password")
			}
			if original == "" {
				original = a["secret"]
			}
			if (a["secret"] != original) != rotated {
				return fmt.Errorf("unexpected app password rotation status")
			}
			if a["id"] != a["account_id"]+"/"+a["credential_id"] {
				return fmt.Errorf("unexpected composite ID")
			}
			return nil
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config(1, "First", ""), Check: resource.ComposeAggregateTestCheckFunc(check(false),
				resource.TestCheckResourceAttrSet(addr, "created_at"),
				resource.TestCheckResourceAttr("data.stalwart_app_passwords.test", "ids.#", "1"),
				resource.TestCheckResourceAttr("data.stalwart_app_password.test", "description", "First"),
				resource.TestCheckNoResourceAttr("data.stalwart_app_password.test", "secret"))},
			{Config: config(1, "Updated", `
  expires_at = "2035-01-01T00:00:00Z"
  allowed_ips = ["127.0.0.1"]
  permissions = { type = "Disable", permissions = ["emailSend"] }
`), Check: resource.ComposeAggregateTestCheckFunc(check(false), resource.TestCheckResourceAttr("data.stalwart_app_password.test", "description", "Updated"))},
			{ResourceName: addr, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"secret", "rotation_version"}},
			{Config: config(1, "Updated", ""), Check: check(false)},
			{Config: config(2, "Rotated", ""), Check: check(true)},
			{Config: user},
		},
	})
}
