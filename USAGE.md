# Managing Stalwart with Terraform

Start with the [provider configuration](README.md#quick-start). Run `terraform plan` after adding a resource. Review the proposed changes before running `terraform apply`.

## Read existing objects

Each resource has a data source with the same name. Look up an object by ID or, when supported, by name. Plural data sources list IDs. See the [domain lookup](examples/data-sources/stalwart_domain/) and [domain list](examples/data-sources/stalwart_domains/) examples.

Use [data sources](docs/data-sources/) to inspect runtime objects such as queued messages, logs, tasks and delivery reports.

## Bring existing settings under management

**Users and domains.** If the server reports a conflict on a primary key, the provider can adopt the existing object, apply your configuration and write its ID to state. This also applies to accounts created when a directory user first signs in. Review the configuration carefully because adoption can change an existing account.

To review differences before applying, first declare the resource in your configuration and import it by server ID. For example, with the [user example](examples/resources/stalwart_user/resource.tf) and its domain configured, replace `USER_ID` with the server ID and run

```sh
terraform import stalwart_user.alice USER_ID
terraform plan
```

**Server settings.** Singletons such as [HTTP](docs/resources/http.md) and [IMAP](docs/resources/imap.md) already exist on the server. Terraform manages their settings in place. Destroying a singleton removes it from Terraform state and leaves the server configuration intact.

**Backends.** Select a data store with the `type` attribute on [`stalwart_data_store`](examples/resources/stalwart_data_store/resource.tf). For backends with multiple instances, choose the matching resource, such as [`stalwart_directory_ldap`](examples/resources/stalwart_directory_ldap/resource.tf). Stalwart checks backend-specific rules when you apply.

## User passwords and app passwords

### Upgrading from v0.2.5

The updated `stalwart_user` resource manages the login password only. If your configuration includes `AppPassword` or `ApiKey` entries inside `credentials`, remove those entries from the configuration before planning with this version. Leave any `Password` entry in place. If there is no login password to manage, omit `credentials`.

If v0.2.5 saved Stalwart’s `****` mask during a refresh, Terraform may plan one in-place login password update. Verify that the configured password is the one you want before applying. The next plan should be clean.

The provider preserves existing app passwords and API keys on the server. If you want Terraform to manage an existing app password, [import it separately](#app-passwords) before applying. Continue managing API keys outside the user resource.

### Login passwords

Stalwart allows **one login password per account**. Use at most one `Password` entry in `stalwart_user.credentials`. For additional devices or applications, create separate [app passwords](#app-passwords) so you can revoke each one independently.

On Terraform 1.11 or later, use [an ephemeral variable and a write-only password](examples/resources/stalwart_user/resource.tf). Set `secret_wo` and `secret_wo_version` together. Supply the password at both plan and apply, including when applying a saved plan. Terraform retains only the version. To rotate the password, supply the new value and increment the version. Changing only the input value leaves the current password in place.

The legacy `secret` argument stores the configured login password in state. To migrate, replace `secret` with `secret_wo`, use a fresh password from an ephemeral variable and set `secret_wo_version = 1`. Apply once to rotate the password and remove the old value from current state. Earlier state snapshots, backups and plans can still contain the old password.

Omit `credentials` to leave the login password unmanaged. Set `credentials = []` to remove it. Both choices preserve app passwords and API keys.

Import leaves `credentials` unset. The first apply with a write-only password after import sets the supplied password. Stalwart masks stored passwords, so Terraform cannot detect an external password change.

### App passwords

Use a [stalwart_app_password](examples/resources/stalwart_app_password/resource.tf) resource per application. Set `account_id` to the user ID. Administrators managing another account need impersonation and permission to create, read, update and destroy app passwords.

Stalwart returns a new password only once. Use the complete value as returned. Some 0.16 releases generate passwords without an `app_` prefix. For encrypted delivery, set `pgp_key` to the recipient's ASCII-armored public key or a base64-encoded binary OpenPGP public key. Verify the key with the recipient before applying. Keep the private key with the recipient.

The [encrypted delivery example](examples/resources/stalwart_app_password/resource.tf) exposes `encrypted_secret` as base64-encoded OpenPGP ciphertext. The `secret` attribute stays null. Export the ciphertext for the recipient with the following command.

```sh
terraform output -raw encrypted_mail_password | base64 --decode > mail-password.gpg
```

The recipient can decrypt `mail-password.gpg` with their OpenPGP client outside Terraform. For example, on a private terminal, `gpg --decrypt mail-password.gpg` prints the password.

If you omit `pgp_key`, Terraform marks `stalwart_app_password.mail_client.secret` sensitive and stores the plaintext in state. Restrict access to state and saved plans.

Adding, changing or removing `pgp_key` replaces the credential. When migrating, update consumers to use the new credential. Old state versions, backups and previously saved plans can still contain the old password.

Increment `rotation_version` to replace the credential. The default replacement order revokes the old password first. If you use `create_before_destroy`, leave room in the user's app password quota for both credentials. Edits to `description`, `allowed_ips`, `expires_at` and `permissions` preserve the secret.

The [list data source](examples/data-sources/stalwart_app_passwords/) returns credential IDs within one account. Supply both IDs to import an existing app password.

```sh
terraform import stalwart_app_password.mail_client ACCOUNT_ID/CREDENTIAL_ID
```

Omit both `rotation_version` and `pgp_key` when importing to keep the current password. Both secret outputs are null after import. Add a public key to issue a new encrypted password on the next apply.

## Reload settings

The provider reloads changed settings automatically and combines redundant reloads during parallel operations. Users, domains and roles take effect immediately.

Set `auto_reload = false` on the provider to manage reloads yourself. Run the matching Stalwart action after applying changes.

| Change | Action |
| --- | --- |
| General settings | `ReloadSettings` |
| TLS certificates | `ReloadTlsCertificates` |
| Blocked IP addresses | `ReloadBlockedIps` |

## Account locales

Keep the locale spelling returned by your server. Stalwart 0.16.20 switched many names from underscores to hyphens, and some names changed further. For instance, `sr_RS@latin` became `sr-Latn-RS`. Provider v0.2.5 validates both lists when managing users, groups, account settings and search.

## Keep secrets out of state

When Stalwart returns a masked secret (`****`), Terraform preserves the configured value in state.

For credentials that support a source type, use `EnvironmentVariable` or `File`. Stalwart reads the value on the **server**. Using `Value` stores the credential in Terraform state.

```hcl
secret = {
  type          = "EnvironmentVariable"
  variable_name = "CLOUDFLARE_API_TOKEN"
}
```

With Terraform 1.11 or later, use a write-only argument when the resource provides one. The following example passes the secret to the server without saving it in the plan or state. Increment `secret_wo_version` when you rotate the secret.

```hcl
variable "oauth_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "stalwart_oauth_client" "app" {
  client_id         = "my-app"
  secret_wo         = var.oauth_secret
  secret_wo_version = 1
}
```
