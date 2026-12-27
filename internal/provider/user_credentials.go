package provider

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Keep the server's indices. Terraform sees a compact list of passwords, but
// other credentials may occupy any slot in the account's indexed map.
func passwordEntries(raw any) (map[string]any, int, error) {
	entries, ok := raw.(map[string]any)
	if raw != nil && !ok {
		return nil, 0, fmt.Errorf("unexpected credentials format %T", raw)
	}
	passwords := make(map[string]any)
	next := 0
	for key, item := range entries {
		index, err := strconv.Atoi(key)
		entry, ok := item.(map[string]any)
		if err != nil || index < 0 || !ok || entry["@type"] == nil {
			return nil, 0, fmt.Errorf("invalid credential at index %q", key)
		}
		next = max(next, index+1)
		if entry["@type"] == "Password" {
			passwords[key] = entry
		}
	}
	return passwords, next, nil
}

func (r *genericResource) applyPatch(ctx context.Context, id string, patch map[string]any) error {
	if desired, ok := patch["credentials"]; ok && r.descriptor.Name == "user" {
		// A full list replacement would revoke every credential absent from HCL.
		// Read just before writing because the server compacts indices on deletion.
		objects, err := r.client.Get(ctx, r.descriptor.JMAPType, []string{id})
		if err != nil {
			return err
		}
		if len(objects) != 1 {
			return fmt.Errorf("cannot read credentials for user %q", id)
		}
		passwords, ok := desired.(map[string]any)
		if !ok {
			return fmt.Errorf("invalid password list")
		}
		delete(patch, "credentials")
		if err := patchPasswords(patch, objects[0]["credentials"], passwords); err != nil {
			return err
		}
	}
	return r.client.Update(ctx, r.descriptor.JMAPType, id, patch)
}

func patchPasswords(patch map[string]any, raw any, desired map[string]any) error {
	passwords, next, err := passwordEntries(raw)
	if err != nil {
		return err
	}
	indices := make([]int, 0, len(passwords))
	for key := range passwords {
		index, _ := strconv.Atoi(key)
		indices = append(indices, index)
	}
	slices.Sort(indices)
	for i := 0; i < max(len(indices), len(desired)); i++ {
		if i >= len(desired) {
			patch["credentials/"+strconv.Itoa(indices[i])] = nil
			continue
		}
		entry, ok := desired[strconv.Itoa(i)].(map[string]any)
		if !ok || entry["@type"] != "Password" {
			return fmt.Errorf("credentials[%d] must be a Password", i)
		}
		if i >= len(indices) {
			patch["credentials/"+strconv.Itoa(next)] = entry
			next++
			continue
		}
		// Patch individual fields to retain the server-assigned credential ID.
		for field, value := range entry {
			if field != "@type" && value != maskedSecret {
				patch["credentials/"+strconv.Itoa(indices[i])+"/"+field] = value
			}
		}
	}
	return nil
}

// Older state can contain secondary credentials. Filter both sides before
// preserveMasked matches passwords by position.
func passwordReference(value attr.Value) attr.Value {
	list, ok := value.(types.List)
	if !ok || !isSet(list) {
		return value
	}
	var passwords []attr.Value
	for _, item := range list.Elements() {
		obj, ok := item.(types.Object)
		if !ok || !isSet(obj) {
			return value
		}
		if attributeString(obj, "type") == "Password" {
			passwords = append(passwords, item)
		}
	}
	return types.ListValueMust(list.ElementType(context.Background()), passwords)
}

// A change to one password (or its expiry) must not reset other secrets.
func omitUnchangedPasswordFields(desired map[string]any, prior attr.Value) {
	list, ok := passwordReference(prior).(types.List)
	if !ok {
		return
	}
	for i, item := range list.Elements() {
		entry, ok := desired[strconv.Itoa(i)].(map[string]any)
		old, known := item.(types.Object)
		if !ok || !known {
			continue
		}
		for name, value := range old.Attributes() {
			if v, ok := value.(types.String); ok && isSet(v) && name != "type" && entry[objectFieldName(name)] == v.ValueString() {
				delete(entry, objectFieldName(name))
			}
		}
	}
}

func (r *genericResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	if r.descriptor.Name != "user" {
		return
	}
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := validatePasswords(config.Attributes()["credentials"]); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("credentials"), "Invalid user password configuration", err.Error())
	}
}

func passwordItems(v attr.Value) []attr.Value {
	list, ok := v.(types.List)
	if !ok || !isSet(list) {
		return nil
	}
	return list.Elements()
}

func validatePasswords(v attr.Value) error {
	for i, item := range passwordItems(v) {
		if !isSet(item) {
			continue
		}
		fields := item.(types.Object).Attributes()
		wo, version := fields["secret_wo"], fields["secret_wo_version"]
		if isSet(wo) && isSet(fields["secret"]) {
			return fmt.Errorf("credentials[%d]: choose either secret or secret_wo", i)
		}
		if wo != nil && version != nil && !wo.IsUnknown() && !version.IsUnknown() && wo.IsNull() != version.IsNull() {
			return fmt.Errorf("credentials[%d]: set secret_wo and secret_wo_version together", i)
		}
	}
	return nil
}

// Terraform strips write-only values from the plan. Consult configuration
// for a new password or a version change, never for a metadata-only edit.
func applyWriteOnlyPasswords(entries map[string]any, config, prior attr.Value) error {
	if err := validatePasswords(config); err != nil {
		return err
	}
	old := passwordItems(passwordReference(prior))
	for i, item := range passwordItems(config) {
		if !isSet(item) {
			continue
		}
		fields := item.(types.Object).Attributes()
		version := fields["secret_wo_version"]
		if !isSet(version) {
			continue
		}
		entry, ok := entries[strconv.Itoa(i)].(map[string]any)
		if !ok {
			return fmt.Errorf("missing planned credential at index %d", i)
		}
		delete(entry, "secret")
		if i < len(old) && version.Equal(old[i].(types.Object).Attributes()["secret_wo_version"]) {
			continue
		}
		secret := attributeString(item.(types.Object), "secret_wo")
		if secret == "" || secret == maskedSecret {
			return fmt.Errorf("credentials[%d]: a new password is required", i)
		}
		entry["secret"] = secret
	}
	return nil
}

// Neither a mask nor a returned password hash belongs in the state. Only
// preserve the configured legacy secret or the non-secret rotation version.
func passwordState(ctx context.Context, reference, fresh attr.Value) (attr.Value, error) {
	if !isSet(fresh) {
		return fresh, nil
	}
	list := fresh.(types.List)
	items := list.Elements()
	old := passwordItems(reference)
	for i, item := range items {
		current := item.(types.Object)
		fields := current.Attributes()
		fields["secret"] = types.StringNull()
		fields["secret_wo"] = types.StringNull()
		fields["secret_wo_version"] = types.Int64Null()
		if i < len(old) && isSet(old[i]) {
			previous := old[i].(types.Object)
			if id := attributeString(previous, "credential_id"); id == "" || id == attributeString(current, "credential_id") {
				if version := previous.Attributes()["secret_wo_version"]; isSet(version) {
					fields["secret_wo_version"] = version
				} else if secret := previous.Attributes()["secret"]; isSet(secret) && !secret.Equal(types.StringValue(maskedSecret)) {
					fields["secret"] = secret
				}
			}
		}
		obj, diags := types.ObjectValue(current.AttributeTypes(ctx), fields)
		if diags.HasError() {
			return nil, diagsError(diags)
		}
		items[i] = obj
	}
	state, diags := types.ListValue(list.ElementType(ctx), items)
	return state, diagsError(diags)
}

// Error responses may echo submitted values. Never forward a server response
// from a write-only password request to Terraform diagnostics.
func (r *genericResource) requestError(config types.Object, err error) string {
	if r.descriptor.Name == "user" {
		for _, item := range passwordItems(config.Attributes()["credentials"]) {
			if isSet(item) && isSet(item.(types.Object).Attributes()["secret_wo"]) {
				return "Could not apply the user configuration. Check the password policy and account permissions. Server details were withheld to protect the write-only password."
			}
		}
	}
	return err.Error()
}
