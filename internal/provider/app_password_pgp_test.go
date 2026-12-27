package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/ProtonMail/go-crypto/openpgp/armor"
	openpgp "github.com/ProtonMail/go-crypto/openpgp/v2"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func testRecipient(t *testing.T) (*openpgp.Entity, string) {
	t.Helper()
	entity, err := openpgp.NewEntity("Recipient", "", "user@example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	var key bytes.Buffer
	if err := entity.Serialize(&key); err != nil {
		t.Fatal(err)
	}
	return entity, base64.StdEncoding.EncodeToString(key.Bytes())
}

func decryptForTest(t *testing.T, key *openpgp.Entity, encoded string) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	message, err := openpgp.ReadMessage(bytes.NewReader(raw), openpgp.EntityList{key}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !message.IsEncrypted {
		t.Fatal("expected an encrypted message")
	}
	body, err := io.ReadAll(message.UnverifiedBody)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestAppPasswordDelivery(t *testing.T) {
	private, public := testRecipient(t)
	schema := appPasswordSchema()
	config := func(key string) types.Object {
		state, err := remoteToObject(t.Context(), schema.Type().(types.ObjectType).AttributeTypes(), map[string]any{"pgpKey": key}, "a/b")
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	var armored bytes.Buffer
	w, err := armor.Encode(&armored, openpgp.PublicKeyType, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := private.Serialize(w); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	const secret = "disposable-password"
	for _, key := range []string{public, armored.String()} {
		recipient, err := appPasswordRecipient(config(key))
		if err != nil {
			t.Fatal(err)
		}
		plain, ciphertext, err := deliverAppPassword(t.Context(), recipient, secret, "b", func(context.Context) error { return errors.New("unexpected cleanup") })
		if err != nil || !plain.IsNull() {
			t.Fatal("expected only encrypted delivery")
		}
		if decryptForTest(t, private, ciphertext.ValueString()) != secret {
			t.Fatal("decryption mismatch")
		}
		if strings.Contains(appPasswordError(config(key), errors.New(secret)), secret) {
			t.Fatal("diagnostic exposed secret")
		}
	}
	var privateBytes bytes.Buffer
	if err := private.SerializePrivate(&privateBytes, nil); err != nil {
		t.Fatal(err)
	}
	single, _ := base64.StdEncoding.DecodeString(public)
	multiple := base64.StdEncoding.EncodeToString(append(single, single...))
	for _, key := range []string{"", "invalid", multiple, armored.String() + armored.String(), base64.StdEncoding.EncodeToString(privateBytes.Bytes())} {
		if _, err := appPasswordRecipient(config(key)); err == nil {
			t.Fatal("accepted invalid recipient")
		}
	}
}

func TestAppPasswordEncryptionFailure(t *testing.T) {
	// Simulate an encryption key that is no longer usable after validation.
	recipient, _ := testRecipient(t)
	recipient.Subkeys = nil
	for _, fail := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		revoked := false
		const secret = "disposable-password"
		plain, encrypted, err := deliverAppPassword(ctx, recipient, secret, "b", func(cleanup context.Context) error {
			revoked = true
			if cleanup.Err() != nil {
				t.Fatal("cleanup context already cancelled")
			}
			if fail {
				return errors.New(secret)
			}
			return nil
		})
		if !revoked || err == nil || !plain.IsNull() || !encrypted.IsNull() {
			t.Fatal("encryption failure must revoke the credential and return no outputs")
		}
		if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "manually") != fail {
			t.Fatal("unsafe or misleading cleanup diagnostic")
		}
	}
}

func TestAccAppPasswordPGP(t *testing.T) {
	first, key1 := testRecipient(t)
	second, key2 := testRecipient(t)
	const addr = "stalwart_app_password.encrypted"
	config := func(key, desc string, version int) string {
		return fmt.Sprintf(`
data "stalwart_domains" "test" {}
resource "stalwart_user" "recipient" {
  name = "acctest-recipient"
  domain_id = tolist(data.stalwart_domains.test.ids)[0]
}
resource "stalwart_app_password" "encrypted" {
  account_id = stalwart_user.recipient.id
  description = %q
  pgp_key = %s
  rotation_version = %d
}
`, desc, key, version)
	}
	var previous, previousCiphertext string
	check := func(key *openpgp.Entity, rotate bool) resource.TestCheckFunc {
		return func(s *terraform.State) error {
			attrs := s.RootModule().Resources[addr].Primary.Attributes
			secret := attrs["secret"]
			ciphertext := attrs["encrypted_secret"]
			if key != nil {
				if secret != "" || ciphertext == "" {
					return errors.New("expected only encrypted_secret")
				}
				secret = decryptForTest(t, key, ciphertext)
			} else if ciphertext != "" {
				return errors.New("unexpected encrypted secret")
			}
			if secret == "" || secret == maskedSecret {
				return errors.New("missing generated password")
			}
			if previous != "" && (secret != previous) != rotate {
				return errors.New("unexpected rotation status")
			}
			if !rotate && previous != "" && ciphertext != previousCiphertext {
				return errors.New("metadata change replaced ciphertext")
			}
			previous, previousCiphertext = secret, ciphertext
			return nil
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config("null", "plain", 1), Check: check(nil, false)},
			{Config: config(fmt.Sprintf("%q", key1), "encrypted", 1), Check: check(first, true)},
			{Config: config(fmt.Sprintf("%q", key1), "renamed", 1), Check: check(first, false)},
			{ResourceName: addr, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"pgp_key", "encrypted_secret", "rotation_version"}},
			{Config: config(fmt.Sprintf("%q", key1), "renamed", 2), Check: check(first, true)},
			{Config: config(fmt.Sprintf("%q", key2), "renamed", 2), Check: check(second, true)},
			{Config: config("null", "plain", 2), Check: check(nil, true)},
		},
	})
}
