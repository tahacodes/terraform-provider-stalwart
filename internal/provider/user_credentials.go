package provider

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/attr"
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
