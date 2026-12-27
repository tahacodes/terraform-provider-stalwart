package provider

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/tahacodes/terraform-provider-stalwart/internal/client"
)

var protoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"stalwart": providerserver.NewProtocol6WithError(New("acceptance")()),
}

func testAccPreCheck(t *testing.T) {
	t.Helper()

	for _, key := range []string{"STALWART_URL", "STALWART_USER", "STALWART_PASSWORD"} {
		if os.Getenv(key) == "" {
			t.Fatalf("%s must be set for acceptance tests", key)
		}
	}
}

func TestAccRoleLifecycle(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "stalwart_role" "test" {
  description = "created by acceptance test"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("stalwart_role.test", "description", "created by acceptance test"),
					resource.TestCheckResourceAttrSet("stalwart_role.test", "id"),
				),
			},
			{
				Config: `
resource "stalwart_role" "test" {
  description = "updated by acceptance test"
}
`,
				Check: resource.TestCheckResourceAttr("stalwart_role.test", "description", "updated by acceptance test"),
			},
			{
				ResourceName:      "stalwart_role.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// Stalwart added the nullable redirectRoot property in v0.16.10.
// Check both the absence of the field and the exact value when the server sends it.
func checkHTTPRedirect(t *testing.T, address string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		c, err := testAccClient(t.Context())
		if err != nil {
			return err
		}

		settings, err := c.Get(t.Context(), "x:Http", []string{singletonID})
		if err != nil {
			return err
		}
		if len(settings) != 1 {
			return fmt.Errorf("expected one HTTP settings object, got %d", len(settings))
		}

		if settings[0]["redirectRoot"] == nil {
			return resource.TestCheckNoResourceAttr(address, "redirect_root")(s)
		}
		return resource.TestCheckResourceAttr(address, "redirect_root", fmt.Sprint(settings[0]["redirectRoot"]))(s)
	}
}

func TestAccHTTPSingleton(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "stalwart_http" "test" {
  enable_hsts = true
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("stalwart_http.test", "id", "singleton"),
					resource.TestCheckResourceAttr("stalwart_http.test", "enable_hsts", "true"),
					resource.TestCheckResourceAttrSet("stalwart_http.test", "use_permissive_cors"),
					checkHTTPRedirect(t, "stalwart_http.test"),
				),
			},
			{
				Config: `
resource "stalwart_http" "test" {
  enable_hsts = false
}
`,
				Check: resource.TestCheckResourceAttr("stalwart_http.test", "enable_hsts", "false"),
			},
			{
				ResourceName:      "stalwart_http.test",
				ImportState:       true,
				ImportStateId:     "singleton",
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccSettingsReloadTakesEffect(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "stalwart_http" "test" {
  response_headers = {
    "X-Acc-Reload" = "applied"
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("stalwart_http.test", "response_headers.X-Acc-Reload", "applied"),
					checkServerHeader("X-Acc-Reload", "applied"),
				),
			},
		},
	})
}

func checkServerHeader(name, want string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		response, err := http.Get(os.Getenv("STALWART_URL") + "/healthz/live")
		if err != nil {
			return err
		}
		defer func() { _ = response.Body.Close() }()

		if got := response.Header.Get(name); got != want {
			return fmt.Errorf("header %s = %q, want %q", name, got, want)
		}

		return nil
	}
}

func TestAccUserWithAliases(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "stalwart_domain" "test" {
  name = "acctest-users.com"

  dkim_management = {
    type = "Manual"
  }
}

resource "stalwart_user" "test" {
  name      = "acctest-user"
  domain_id = stalwart_domain.test.id

  aliases = [
    {
      name      = "acctest-alias"
      domain_id = stalwart_domain.test.id
    },
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("stalwart_user.test", "email_address", "acctest-user@acctest-users.com"),
					resource.TestCheckResourceAttr("stalwart_user.test", "aliases.#", "1"),
					resource.TestCheckResourceAttr("stalwart_user.test", "aliases.0.name", "acctest-alias"),
				),
			},
			{
				Config: `
resource "stalwart_domain" "test" {
  name = "acctest-users.com"

  dkim_management = {
    type = "Manual"
  }
}

resource "stalwart_user" "test" {
  name      = "acctest-user"
  domain_id = stalwart_domain.test.id

  aliases = [
    {
      name      = "acctest-alias"
      domain_id = stalwart_domain.test.id
    },
    {
      name      = "acctest-alias-two"
      domain_id = stalwart_domain.test.id
    },
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("stalwart_user.test", "aliases.#", "2"),
					resource.TestCheckResourceAttr("stalwart_user.test", "aliases.1.name", "acctest-alias-two"),
				),
			},
		},
	})
}

func TestAccTracerVariant(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "stalwart_tracer_stdout" "test" {
  enable = true
  level  = "info"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("stalwart_tracer_stdout.test", "level", "info"),
					resource.TestCheckResourceAttrSet("stalwart_tracer_stdout.test", "id"),
				),
			},
			{
				Config: `
resource "stalwart_tracer_stdout" "test" {
  enable = true
  level  = "debug"
}
`,
				Check: resource.TestCheckResourceAttr("stalwart_tracer_stdout.test", "level", "debug"),
			},
		},
	})
}

func TestAccUnionSingleton(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "stalwart_asn" "test" {
  type = "Disabled"
}
`,
				Check: resource.TestCheckResourceAttr("stalwart_asn.test", "type", "Disabled"),
			},
			{
				ResourceName:      "stalwart_asn.test",
				ImportState:       true,
				ImportStateId:     "singleton",
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccWriteOnlySecret(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "stalwart_oauth_client" "test" {
  client_id         = "acctest-client"
  secret_wo         = "first-secret-value"
  secret_wo_version = 1
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("stalwart_oauth_client.test", "id"),
					resource.TestCheckResourceAttr("stalwart_oauth_client.test", "secret_wo_version", "1"),
					resource.TestCheckNoResourceAttr("stalwart_oauth_client.test", "secret_wo"),
				),
			},
			{
				Config: `
resource "stalwart_oauth_client" "test" {
  client_id         = "acctest-client"
  secret_wo         = "second-secret-value"
  secret_wo_version = 2
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("stalwart_oauth_client.test", "secret_wo_version", "2"),
					resource.TestCheckNoResourceAttr("stalwart_oauth_client.test", "secret_wo"),
				),
			},
		},
	})
}

func TestAccRequiredFieldsCreate(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "stalwart_network_listener" "test" {
  name     = "acctest-listener"
  protocol = "smtp"
  bind     = ["127.0.0.1:12525"]
}

resource "stalwart_web_hook" "test" {
  url = "https://hooks.example.com/stalwart"
}

resource "stalwart_memory_lookup_key" "test" {
  namespace = "acctest"
  key       = "probe"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("stalwart_network_listener.test", "id"),
					resource.TestCheckResourceAttrSet("stalwart_web_hook.test", "id"),
					resource.TestCheckResourceAttrSet("stalwart_memory_lookup_key.test", "id"),
				),
			},
			{
				ResourceName:      "stalwart_network_listener.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccDataSources(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "stalwart_domain" "test" {
  name = "acctest-data.com"

  dkim_management = {
    type = "Manual"
  }
}

resource "stalwart_role" "test" {
  description = "data source lookup target"
}

data "stalwart_http" "current" {}

data "stalwart_domain" "by_name" {
  name = stalwart_domain.test.name
}

data "stalwart_role" "by_id" {
  id = stalwart_role.test.id
}

data "stalwart_domains" "all" {
  depends_on = [stalwart_domain.test]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.stalwart_http.current", "id", "singleton"),
					resource.TestCheckResourceAttrSet("data.stalwart_http.current", "use_permissive_cors"),
					checkHTTPRedirect(t, "data.stalwart_http.current"),
					resource.TestCheckResourceAttrPair("data.stalwart_domain.by_name", "id", "stalwart_domain.test", "id"),
					resource.TestCheckResourceAttrPair("data.stalwart_role.by_id", "description", "stalwart_role.test", "description"),
					resource.TestCheckTypeSetElemAttrPair("data.stalwart_domains.all", "ids.*", "stalwart_domain.test", "id"),
				),
			},
		},
	})
}

func TestAccDomainWithUnions(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "stalwart_domain" "test" {
  name        = "acctest-provider.com"
  description = "created by acceptance test"

  dkim_management = {
    type = "Manual"
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("stalwart_domain.test", "name", "acctest-provider.com"),
					resource.TestCheckResourceAttr("stalwart_domain.test", "dkim_management.type", "Manual"),
					resource.TestCheckResourceAttrSet("stalwart_domain.test", "id"),
				),
			},
			{
				ResourceName:      "stalwart_domain.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccUserAdoptsExistingAccount(t *testing.T) {
	var existingID string

	domainConfig := `
resource "stalwart_domain" "test" {
  name = "acctest-adopt.com"

  dkim_management = {
    type = "Manual"
  }
}
`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: domainConfig,
				Check: func(s *terraform.State) error {
					domainID := s.RootModule().Resources["stalwart_domain.test"].Primary.ID
					id, err := createAccountOutsideTerraform(t, domainID)
					if err != nil {
						return err
					}
					existingID = id
					return nil
				},
			},
			{
				Config: domainConfig + `
data "stalwart_user" "existing" {
  name = "acctest-adopted"
}

resource "stalwart_user" "test" {
  name        = "acctest-adopted"
  domain_id   = stalwart_domain.test.id
  description = "Managed by Terraform"
  locale      = data.stalwart_user.existing.locale
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPtr("stalwart_user.test", "id", &existingID),
					resource.TestCheckResourceAttr("stalwart_user.test", "email_address", "acctest-adopted@acctest-adopt.com"),
					resource.TestCheckResourceAttr("stalwart_user.test", "description", "Managed by Terraform"),
					resource.TestCheckResourceAttrSet("stalwart_user.test", "locale"),
					resource.TestCheckResourceAttrPair("stalwart_user.test", "locale", "data.stalwart_user.existing", "locale"),
				),
			},
			{
				ResourceName:      "stalwart_user.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccClient(ctx context.Context) (*client.Client, error) {
	return client.New(ctx, client.Config{
		Endpoint: os.Getenv("STALWART_URL"),
		Username: os.Getenv("STALWART_USER"),
		Password: os.Getenv("STALWART_PASSWORD"),
	})
}

func createAccountOutsideTerraform(t *testing.T, domainID string) (string, error) {
	t.Helper()

	c, err := testAccClient(t.Context())
	if err != nil {
		return "", err
	}

	created, err := c.Create(t.Context(), "x:Account", map[string]any{
		"@type":       "User",
		"name":        "acctest-adopted",
		"domainId":    domainID,
		"description": "Created outside Terraform",
	})
	if err != nil {
		return "", err
	}

	id, _ := created["id"].(string)
	if id == "" {
		return "", fmt.Errorf("server returned no id")
	}

	return id, nil
}

func TestAccUserPreservesAppPasswords(t *testing.T) {
	config := func(description, secret string) string {
		entries := "[]"
		if secret != "" {
			entries = fmt.Sprintf(`[{ type = "Password", secret = %q }]`, secret)
		}
		return fmt.Sprintf(`
resource "stalwart_domain" "test" {
  name = "acctest-credentials.com"
  dkim_management = { type = "Manual" }
}
resource "stalwart_user" "plain" {
  name = "plain"
  domain_id = stalwart_domain.test.id
  description = %q
}
resource "stalwart_user" "managed" {
  name = "managed"
  domain_id = stalwart_domain.test.id
  description = %q
  credentials = %s
}
`, description, description, entries)
	}
	var c *client.Client
	ids := map[string]string{}
	seed := func(s *terraform.State) error {
		var err error
		c, err = testAccClient(t.Context())
		if err != nil {
			return err
		}
		for _, name := range []string{"plain", "managed"} {
			id := s.RootModule().Resources["stalwart_user."+name].Primary.ID
			app, err := c.ForAccount(id).Create(t.Context(), appPasswordType, map[string]any{"description": "external"})
			if err != nil {
				return err
			}
			appID, _ := app["id"].(string)
			if appID == "" {
				return fmt.Errorf("failed to create app password for %s", name)
			}
			ids[id] = appID
		}
		return nil
	}
	check := func(s *terraform.State) error {
		for id, appID := range ids {
			objects, err := c.Get(t.Context(), "x:Account", []string{id})
			if err != nil {
				return err
			}
			if len(objects) != 1 {
				return fmt.Errorf("missing account %s", id)
			}
			entries, _ := objects[0]["credentials"].(map[string]any)
			found := false
			for _, item := range entries {
				entry, _ := item.(map[string]any)
				if entry["@type"] == "AppPassword" && entry["credentialId"] == appID {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("app password %s removed from %s", appID, id)
			}
		}
		return nil
	}
	const original = "First-Example-5423-Zebra"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config("before", original), Check: seed},
			{Config: config("after", original), Check: check},
			{Config: config("after", "Second-Example-7421-Zebra"), Check: check},
			{Config: config("after", ""), Check: resource.ComposeAggregateTestCheckFunc(check, resource.TestCheckResourceAttr("stalwart_user.managed", "credentials.#", "0"))},
			{Config: config("after", original), Check: resource.ComposeAggregateTestCheckFunc(check, resource.TestCheckResourceAttr("stalwart_user.managed", "credentials.#", "1"))},
		},
	})
}
