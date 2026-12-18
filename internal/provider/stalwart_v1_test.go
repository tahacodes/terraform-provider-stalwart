package provider

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

// Exercise both directions with the generated schemas. A stale attribute name
// silently decodes as null and disappears from the subsequent create payload.
func TestV1ResourceRoundTrip(t *testing.T) {
	descriptors := make(map[string]resourceDescriptor)
	for _, d := range generatedResources {
		descriptors[d.Name] = d
	}

	for name, wire := range map[string]map[string]any{
		"mta_route_relay": {
			"@type": "Relay", "name": "outbound", "host": "smtp.example.net",
			"auth": map[string]any{
				"@type": "Basic", "username": "relay",
				"secret": map[string]any{"@type": "EnvironmentVariable", "variableName": "RELAY_PASSWORD"},
			},
		},
		"directory_ldap": {
			"@type": "Ldap", "description": "directory", "baseDn": "dc=example,dc=com", "filterRecipient": "(mail=?)",
		},
		"domain": {
			"name": "example.com", "enable": false,
			"branding": map[string]any{
				"logo": "https://example.com/logo.png",
				"translations": map[string]any{
					"en-US": map[string]any{"displayName": "Example"},
					"fr-FR": map[string]any{"footerText": "Bienvenue"},
				},
			},
		},
		"group": {
			"@type": "Group", "domainId": "a", "name": "sales",
			"aliases": map[string]any{"0": map[string]any{"name": "team", "domainId": "a", "enable": true}},
			"permissions": map[string]any{
				"@type": "Merge", "enabledPermissions": map[string]any{"imapMetadataGet": true, "sysOAuthGrantQuery": true},
			},
		},
		"mta_stage_data":  {"dkimSignDomain": map[string]any{"else": "sender_domain"}},
		"system_settings": {"services": map[string]any{"imap": map[string]any{"hostname": "mail.example.com"}}},
	} {
		t.Run(name, func(t *testing.T) {
			d, ok := descriptors[name]
			if !ok {
				t.Fatal("missing resource")
			}
			r := genericResource{descriptor: d}
			attrTypes := d.Schema.Type().(types.ObjectType).AttributeTypes()
			state, err := remoteToObject(t.Context(), attrTypes, wire, "a")
			if err != nil {
				t.Fatal(err)
			}
			payload, err := r.payload(t.Context(), state, types.ObjectNull(attrTypes), state, false)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(payload, wire) {
				t.Errorf("got %#v, want %#v", payload, wire)
			}
		})
	}
}

func TestV1Permissions(t *testing.T) {
	server := providerserver.NewProtocol6(New("test")())()
	const permissions = `["imapMetadataGet","imapMetadataPrivate","imapMetadataSet","jmapMetadataGet","jmapMetadataPrivate","jmapMetadataSet","sysOAuthGrantGet","sysOAuthGrantQuery","sysOAuthGrantDestroy"]`
	for name, template := range map[string]string{
		"stalwart_role":  `{"description":"test","enabled_permissions":%s}`,
		"stalwart_group": `{"name":"test","domain_id":"a","permissions":{"type":"Merge","enabled_permissions":%s}}`,
	} {
		t.Run(name, func(t *testing.T) {
			validate := func(values string) []*tfprotov6.Diagnostic {
				t.Helper()
				resp, err := server.ValidateResourceConfig(t.Context(), &tfprotov6.ValidateResourceConfigRequest{
					TypeName: name,
					Config:   &tfprotov6.DynamicValue{JSON: []byte(fmt.Sprintf(template, values))},
				})
				if err != nil {
					t.Fatal(err)
				}
				return resp.Diagnostics
			}
			if diags := validate(permissions); len(diags) != 0 {
				t.Fatalf("v1 permissions failed validation: %s", diags[0].Detail)
			}
			diags := validate(`["jmapPrincipalCreate"]`)
			if len(diags) != 1 || diags[0].Severity != tfprotov6.DiagnosticSeverityError || !strings.Contains(diags[0].Detail, "jmapPrincipalCreate") {
				t.Fatal("expected a validation error for retired permission jmapPrincipalCreate")
			}
		})
	}
}
