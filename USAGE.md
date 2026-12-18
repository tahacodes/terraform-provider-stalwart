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

## Reload settings

The provider reloads changed settings automatically and combines redundant reloads during parallel operations. Users, domains and roles take effect immediately.

Set `auto_reload = false` on the provider to manage reloads yourself. Run the matching Stalwart action after applying changes.

| Change | Action |
| --- | --- |
| General settings | `ReloadSettings` |
| TLS certificates | `ReloadTlsCertificates` |
| Blocked IP addresses | `ReloadBlockedIps` |
| Lookup lists | `ReloadLookupStores` |

## Spam filter lists

Use one [`stalwart_memory_lookup_key`](examples/resources/stalwart_memory_lookup_key/resource.tf) per entry under **Settings → Spam Filter → Lists**.

| List | `namespace` | Example `key` |
| --- | --- | --- |
| Spam traps | `spam-traps` | `trap@example.com` |
| Trusted domains | `trusted-domains` | `example.org` |
| Blocked domains | `blocked-domains` | `unwanted.example.net` |

A spam trap must already accept mail. Adding a key does not create a mailbox.

## Keep secrets out of state

When Stalwart returns a masked secret (`****`), Terraform preserves the configured value in state. Leave `stalwart_system_settings.include_secrets` disabled to keep credentials out of management API responses.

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
