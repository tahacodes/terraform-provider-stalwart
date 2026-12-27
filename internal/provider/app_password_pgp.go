package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	openpgp "github.com/ProtonMail/go-crypto/openpgp/v2"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var errInvalidRecipient = errors.New("supply one ASCII-armored or base64-encoded OpenPGP public key with a valid encryption key")

// Reject bad keys during planning, before Terraform can replace an existing
// credential. Check again at apply for newly resolved or expired keys.
func (r *appPasswordResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || config.Attributes()["pgp_key"].IsUnknown() {
		return
	}
	if _, err := appPasswordRecipient(config); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("pgp_key"), "Invalid app password recipient", err.Error())
	}
}

func appPasswordRecipient(config types.Object) (*openpgp.Entity, error) {
	if config.Attributes()["pgp_key"].IsNull() {
		return nil, nil
	}
	key := strings.TrimSpace(attributeString(config, "pgp_key"))
	var data io.Reader
	if strings.HasPrefix(key, "-----BEGIN PGP PUBLIC KEY BLOCK-----") {
		if strings.Count(key, "-----BEGIN ") != 1 || !strings.HasSuffix(key, "-----END PGP PUBLIC KEY BLOCK-----") {
			return nil, errInvalidRecipient
		}
		block, err := armor.Decode(strings.NewReader(key))
		if err != nil || block.Type != openpgp.PublicKeyType {
			return nil, errInvalidRecipient
		}
		data = block.Body
	} else {
		raw, err := base64.StdEncoding.DecodeString(key)
		if err != nil {
			return nil, errInvalidRecipient
		}
		data = bytes.NewReader(raw)
	}
	packets := packet.NewReader(data)
	entity, err := openpgp.ReadEntity(packets)
	if err != nil || entity.PrivateKey != nil {
		return nil, errInvalidRecipient
	}
	if _, err := packets.Next(); err != io.EOF {
		return nil, errInvalidRecipient
	}
	for _, subkey := range entity.Subkeys {
		if subkey.PrivateKey != nil {
			return nil, errInvalidRecipient
		}
	}
	if _, ok := entity.EncryptionKey(time.Now(), nil); !ok {
		return nil, errInvalidRecipient
	}
	return entity, nil
}

func encryptAppPassword(recipient *openpgp.Entity, secret string) (string, error) {
	var buf bytes.Buffer
	writer, err := openpgp.Encrypt(&buf, []*openpgp.Entity{recipient}, nil, nil, nil, nil)
	if err != nil {
		return "", err
	}
	if _, err := io.WriteString(writer, secret); err != nil {
		_ = writer.Close()
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// Never put plaintext in a Terraform value when a recipient is configured.
// An unusable one-time response requires revocation, even on cancellation.
func deliverAppPassword(ctx context.Context, recipient *openpgp.Entity, secret, id string, revoke func(context.Context) error) (types.String, types.String, error) {
	if secret != "" && secret != maskedSecret {
		if recipient == nil {
			return types.StringValue(secret), types.StringNull(), nil
		}
		if ciphertext, err := encryptAppPassword(recipient, secret); err == nil {
			return types.StringNull(), types.StringValue(ciphertext), nil
		}
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := revoke(cleanup); err != nil {
		return types.StringNull(), types.StringNull(), fmt.Errorf("delivery and automatic revocation failed. Revoke credential %q on the target account manually", id)
	}
	return types.StringNull(), types.StringNull(), errors.New("delivery failed and the new credential was revoked")
}

// Stalwart or a reverse proxy may include response bodies in errors.
func appPasswordError(state types.Object, err error) string {
	if isSet(state.Attributes()["pgp_key"]) {
		return "The Stalwart request failed. Server details were withheld to protect the app password."
	}
	return err.Error()
}
