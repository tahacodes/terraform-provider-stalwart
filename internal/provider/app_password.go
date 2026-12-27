package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const appPasswordType = "x:AppPassword"

// App password IDs are account-local. Stalwart returns the secret only in
// the create response, so this resource needs its own lifecycle.
type appPasswordResource struct{ genericResource }

func newAppPasswordResource() resource.Resource {
	return &appPasswordResource{genericResource{descriptor: resourceDescriptor{
		Name:     "app_password",
		JMAPType: appPasswordType,
		Schema:   appPasswordSchema(),
	}}}
}

func appPasswordSchema() schema.Schema {
	return schema.Schema{
		MarkdownDescription: "Manages one app password. A user can have multiple app passwords alongside a single login password. Create one resource per application or device. Stalwart generates the secret once. Set `pgp_key` to store only the encrypted password in state. Without a key, Terraform stores the plaintext password as sensitive data. Change `rotation_version` to replace the password. Import with `ACCOUNT_ID/CREDENTIAL_ID`. Both secret outputs are null after import until the credential is replaced.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true, MarkdownDescription: "Composite identifier in the form `account_id/credential_id`."},
			"account_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID of the user who owns the app password. Changing this replaces the password.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"credential_id": schema.StringAttribute{Computed: true, MarkdownDescription: "Credential ID within the user account."},
			"description":   schema.StringAttribute{Required: true, MarkdownDescription: "Label for the application or device."},
			"created_at":    schema.StringAttribute{Computed: true, MarkdownDescription: "Creation time reported by Stalwart."},
			"secret":        schema.StringAttribute{Computed: true, Sensitive: true, MarkdownDescription: "Generated password. Null when encrypted or imported."},
			"pgp_key": schema.StringAttribute{
				Optional:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				MarkdownDescription: "Recipient's ASCII-armored or base64-encoded binary OpenPGP public key. Adding, removing or changing this value replaces the app password.",
			},
			"encrypted_secret": schema.StringAttribute{Computed: true, MarkdownDescription: "Base64-encoded OpenPGP ciphertext. Decrypt outside Terraform. Null when no key is configured or after import."},
			"rotation_version": schema.Int64Attribute{
				Optional:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
				MarkdownDescription: "Increment this value to generate a new app password and revoke the old one. Adding or removing it also triggers replacement.",
			},
			"expires_at":  schema.StringAttribute{Optional: true, MarkdownDescription: "UTC expiration timestamp, for example `2030-01-01T00:00:00Z`. Omit for no expiration."},
			"allowed_ips": schema.SetAttribute{Optional: true, ElementType: types.StringType, MarkdownDescription: "Allowed IP addresses or CIDR ranges. Omit for unrestricted access."},
			"permissions": schema.SingleNestedAttribute{Optional: true, MarkdownDescription: "Permission policy. Omit to inherit the account permissions.", Attributes: map[string]schema.Attribute{
				"type":        schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("Inherit", "Disable", "Replace")}, MarkdownDescription: "Use `Inherit`, `Disable` or `Replace`."},
				"permissions": schema.SetAttribute{Optional: true, ElementType: types.StringType, MarkdownDescription: "Permissions to disable or grant, depending on the policy."},
			}},
		},
	}
}

func (r *appPasswordResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	account, id, ok := strings.Cut(req.ID, "/")
	if !ok || account == "" || id == "" || strings.Contains(id, "/") {
		resp.Diagnostics.AddError("Invalid app password ID", "Expected ACCOUNT_ID/CREDENTIAL_ID.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("account_id"), account)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("credential_id"), id)...)
}

// Only these fields are writable. Removing a restriction restores its default.
func appPasswordPayload(ctx context.Context, plan, prior types.Object) (map[string]any, error) {
	out := map[string]any{}
	before := prior.Attributes()
	for name, value := range plan.Attributes() {
		switch name {
		case "description", "expires_at", "allowed_ips", "permissions":
		default:
			continue
		}
		if value.Equal(before[name]) || (prior.IsNull() && value.IsNull()) {
			continue
		}
		encoded, err := toJMAP(ctx, value)
		if err != nil {
			return nil, err
		}
		if value.IsNull() {
			switch name {
			case "permissions":
				encoded = map[string]any{"@type": "Inherit"}
			case "allowed_ips":
				encoded = map[string]any{}
			}
		}
		out[rootFieldName(name)] = encoded
	}
	return out, nil
}

func (r *appPasswordResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan types.Object
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	recipient, err := appPasswordRecipient(plan)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("pgp_key"), "Invalid app password recipient", err.Error())
		return
	}
	account := attributeString(plan, "account_id")
	payload, err := appPasswordPayload(ctx, plan, types.ObjectNull(plan.AttributeTypes(ctx)))
	if err != nil {
		resp.Diagnostics.AddError("Invalid app password", err.Error())
		return
	}
	c := r.client.ForAccount(account)
	created, err := c.Create(ctx, appPasswordType, payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create app password", appPasswordError(plan, err))
		return
	}
	id, _ := created["id"].(string)
	secret, _ := created["secret"].(string)
	if id == "" {
		resp.Diagnostics.AddError("Missing credential ID", "Stalwart returned no app password ID.")
		return
	}
	plain, encrypted, err := deliverAppPassword(ctx, recipient, secret, id, func(cleanup context.Context) error {
		return c.Destroy(cleanup, appPasswordType, id)
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to deliver app password", err.Error())
		return
	}
	// Record the one-time response even if reading the timestamp fails.
	attrs := plan.Attributes()
	attrs["id"] = types.StringValue(account + "/" + id)
	attrs["credential_id"] = types.StringValue(id)
	attrs["secret"] = plain
	attrs["encrypted_secret"] = encrypted
	attrs["created_at"] = types.StringNull()
	state, diags := types.ObjectValue(plan.AttributeTypes(ctx), attrs)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	remote, err := r.lookup(ctx, state)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read new app password", appPasswordError(state, err))
		return
	}
	if remote == nil {
		resp.Diagnostics.AddError("Missing app password", "The new credential could not be found.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("created_at"), remote["createdAt"])...)
}

// Stalwart can reuse a deleted credential's ID. Never carry the previous
// secret forward or apply changes when the creation timestamp differs.
func (r *appPasswordResource) lookup(ctx context.Context, state types.Object) (map[string]any, error) {
	account, id := attributeString(state, "account_id"), attributeString(state, "credential_id")
	if account == "" || id == "" {
		return nil, fmt.Errorf("missing account or credential ID")
	}
	objects, err := r.client.ForAccount(account).Get(ctx, appPasswordType, []string{id})
	if err != nil || len(objects) == 0 {
		return nil, err
	}
	obj := objects[0]
	created, _ := obj["createdAt"].(string)
	if obj["id"] != id || created == "" {
		return nil, fmt.Errorf("unexpected credential ID or missing creation timestamp")
	}
	if old := attributeString(state, "created_at"); old != "" && old != created {
		return nil, nil
	}
	return obj, nil
}

func (r *appPasswordResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var prior types.Object
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}
	remote, err := r.lookup(ctx, prior)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read app password", appPasswordError(prior, err))
		return
	}
	if remote == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	// Never put Stalwart's mask into state. Imported secrets remain null.
	state, err := appPasswordState(ctx, prior, remote)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read app password", appPasswordError(prior, err))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func appPasswordState(ctx context.Context, prior types.Object, remote map[string]any) (types.Object, error) {
	attrs := prior.Attributes()
	attrTypes := prior.AttributeTypes(ctx)
	for _, name := range []string{"description", "created_at", "expires_at", "allowed_ips", "permissions"} {
		raw := remote[rootFieldName(name)]
		if name == "permissions" && attrs[name].IsNull() {
			if p, ok := raw.(map[string]any); ok && p["@type"] == "Inherit" {
				continue
			}
		}
		value, err := toTerraform(ctx, attrTypes[name], raw)
		if err != nil {
			return prior, err
		}
		// The wire representation for an empty set is an empty object.
		if value.IsNull() && emptyStringSet(attrs[name]) {
			continue
		}
		if name == "permissions" && isSet(value) && isSet(attrs[name]) {
			old := attrs[name].(types.Object).Attributes()
			next := value.(types.Object).Attributes()
			if emptyStringSet(old["permissions"]) && next["permissions"].IsNull() && old["type"].Equal(next["type"]) {
				continue
			}
		}
		attrs[name] = value
	}
	state, diags := types.ObjectValue(attrTypes, attrs)
	return state, diagsError(diags)
}

func emptyStringSet(value attr.Value) bool {
	set, ok := value.(types.Set)
	return ok && isSet(set) && len(set.Elements()) == 0
}

func (r *appPasswordResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, prior types.Object
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}
	remote, err := r.lookup(ctx, prior)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read app password", appPasswordError(prior, err))
		return
	}
	if remote == nil {
		resp.Diagnostics.AddError("App password changed", "The credential disappeared or was replaced. Run terraform plan again.")
		return
	}
	patch, err := appPasswordPayload(ctx, plan, prior)
	if err != nil {
		resp.Diagnostics.AddError("Invalid app password", err.Error())
		return
	}
	c := r.client.ForAccount(attributeString(prior, "account_id"))
	if err := c.Update(ctx, appPasswordType, attributeString(prior, "credential_id"), patch); err != nil {
		resp.Diagnostics.AddError("Unable to update app password", appPasswordError(prior, err))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, fillUnknowns(plan, prior))...)
}

func (r *appPasswordResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var prior types.Object
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}
	remote, err := r.lookup(ctx, prior)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read app password", appPasswordError(prior, err))
		return
	}
	if remote == nil {
		return
	}
	c := r.client.ForAccount(attributeString(prior, "account_id"))
	if err := c.Destroy(ctx, appPasswordType, attributeString(prior, "credential_id")); err != nil {
		resp.Diagnostics.AddError("Unable to delete app password", appPasswordError(prior, err))
	}
}
