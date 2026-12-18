package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestSystemSettingsReadNestedServices(t *testing.T) {
	// Stalwart returns a per-service object even when only the default
	// certificate is managed. Both read paths must tolerate that response.
	remote := map[string]any{
		"defaultCertificateId": "abc",
		"services": map[string]any{
			"carddav": map[string]any{"hostname": nil, "cleartext": false},
		},
	}

	schemas := make(map[string]attr.Type)
	for _, d := range generatedResources {
		if d.Name == "system_settings" {
			schemas["resource"] = d.Schema.Type()
		}
	}
	for _, d := range generatedDataSources {
		if d.Name == "system_settings" {
			schemas["data source"] = d.Schema.Type()
		}
	}
	for _, name := range []string{"resource", "data source"} {
		t.Run(name, func(t *testing.T) {
			schema, ok := schemas[name].(types.ObjectType)
			if !ok {
				t.Fatal("missing system_settings schema")
			}
			state, err := remoteToObject(t.Context(), schema.AttributeTypes(), remote, singletonID)
			if err != nil {
				t.Fatal(err)
			}
			if got := attributeString(state, "default_certificate_id"); got != "abc" {
				t.Errorf("default_certificate_id = %q, want abc", got)
			}
		})
	}
}

func TestAccSystemSettingsReadBack(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
data "stalwart_system_settings" "current" {}

resource "stalwart_system_settings" "test" {
  default_domain_id = data.stalwart_system_settings.current.default_domain_id
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("stalwart_system_settings.test", "id", "singleton"),
					resource.TestCheckResourceAttrSet("stalwart_system_settings.test", "default_domain_id"),
					resource.TestCheckResourceAttrPair("stalwart_system_settings.test", "default_domain_id", "data.stalwart_system_settings.current", "default_domain_id"),
				),
			},
			{
				ResourceName:      "stalwart_system_settings.test",
				ImportState:       true,
				ImportStateId:     "singleton",
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccSystemSettingsResetServiceHostname(t *testing.T) {
	const config = `
data "stalwart_system_settings" "current" {}

resource "stalwart_system_settings" "test" {
  services = merge(data.stalwart_system_settings.current.services, {
    carddav = merge(data.stalwart_system_settings.current.services["carddav"], {
      hostname = %s
    })
  })
}
`
	const addr = "stalwart_system_settings.test"
	const hostname = "services.carddav.hostname"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(config, `"contacts.example.com"`),
				Check:  resource.TestCheckResourceAttr(addr, hostname, "contacts.example.com"),
			},
			{
				Config: fmt.Sprintf(config, "null"),
				Check:  resource.TestCheckNoResourceAttr(addr, hostname),
			},
			{
				ResourceName:      addr,
				ImportState:       true,
				ImportStateId:     "singleton",
				ImportStateVerify: true,
			},
		},
	})
}
