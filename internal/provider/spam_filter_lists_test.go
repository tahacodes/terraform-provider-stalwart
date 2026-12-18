package provider

import (
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestMemoryLookupKeyReload(t *testing.T) {
	for _, d := range generatedResources {
		if d.Name == "memory_lookup_key" {
			if d.ReloadAction != "ReloadLookupStores" {
				t.Errorf("memory_lookup_key reload action = %q, want ReloadLookupStores", d.ReloadAction)
			}
			return
		}
	}
	t.Fatal("missing memory_lookup_key resource")
}

func TestAccSpamFilterLists(t *testing.T) {
	example, err := os.ReadFile("../../examples/resources/stalwart_memory_lookup_key/resource.tf")
	if err != nil {
		t.Fatal(err)
	}

	var checks []resource.TestCheckFunc
	var imports []resource.TestStep
	for _, entry := range []struct{ name, namespace, key string }{
		{"spam_trap", "spam-traps", "trap@example.com"},
		{"trusted_domain", "trusted-domains", "example.org"},
		{"blocked_domain", "blocked-domains", "unwanted.example.net"},
	} {
		addr := "stalwart_memory_lookup_key." + entry.name
		checks = append(checks,
			resource.TestCheckResourceAttr(addr, "namespace", entry.namespace),
			resource.TestCheckResourceAttr(addr, "key", entry.key),
		)
		imports = append(imports, resource.TestStep{
			ResourceName:      addr,
			ImportState:       true,
			ImportStateVerify: true,
		})
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: append([]resource.TestStep{{
			Config: string(example),
			Check:  resource.ComposeAggregateTestCheckFunc(checks...),
		}}, imports...),
	})
}
