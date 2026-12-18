package provider

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

func TestLocaleValidation(t *testing.T) {
	server := providerserver.NewProtocol6(New("test")())()
	for name, config := range map[string]string{
		"stalwart_user":             `{"name":"test","domain_id":"a","locale":%q}`,
		"stalwart_group":            `{"name":"test","domain_id":"a","locale":%q}`,
		"stalwart_account_settings": `{"locale":%q}`,
		"stalwart_search":           `{"default_language":%[1]q,"supported_languages":[%[1]q]}`,
	} {
		t.Run(name, func(t *testing.T) {
			validate := func(locale string) []*tfprotov6.Diagnostic {
				t.Helper()
				resp, err := server.ValidateResourceConfig(t.Context(), &tfprotov6.ValidateResourceConfigRequest{
					TypeName: name,
					Config:   &tfprotov6.DynamicValue{JSON: []byte(fmt.Sprintf(config, locale))},
				})
				if err != nil {
					t.Fatal(err)
				}
				return resp.Diagnostics
			}

			// Import-generated configurations keep the server's spelling.
			for _, locale := range []string{"en_US", "en-US", "sr_RS@latin", "sr-Latn-RS", "ssy-ER"} {
				if diags := validate(locale); len(diags) != 0 {
					t.Errorf("rejected %q: %s", locale, diags[0].Summary)
				}
			}

			// A mechanical underscore-to-hyphen conversion would accept this.
			diags := validate("aa-ER@saaho")
			if len(diags) == 0 || diags[0].Severity != tfprotov6.DiagnosticSeverityError || !strings.Contains(diags[0].Detail, "aa-ER@saaho") {
				t.Error("expected an invalid locale diagnostic for aa-ER@saaho")
			}
		})
	}
}
