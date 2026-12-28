# Terraform Provider for Stalwart

Manage [Stalwart](https://stalw.art) domains, mailboxes, DNS, spam filters and server settings with Terraform. The provider reads the current configuration through Stalwart’s JMAP management API, so `terraform plan` shows changes made outside Terraform.

[Provider reference](https://registry.terraform.io/providers/tahacodes/stalwart/1.3.0/docs) · [Examples](examples/) · [Release notes](https://github.com/tahacodes/terraform-provider-stalwart/releases/tag/v1.3.0)

## Compatibility

Choose the provider that matches your Stalwart server.

| Stalwart server | Provider on the Terraform Registry | Support |
| --- | --- | --- |
| 1.x | [v1.3.0](https://registry.terraform.io/providers/tahacodes/stalwart/1.3.0/docs) | Active |
| 0.16.x | [v0.3.0](https://registry.terraform.io/providers/tahacodes/stalwart/0.3.0/docs) | Legacy maintenance |
| 0.15.x and earlier | — | Unsupported |

Provider v1.3.0 adds calendar subscription links, OpenPGP Web Key Directory publishing and TLS key exchange group settings for Stalwart v1.4.0 or later. Existing configurations need no migration from provider v1.2.0.

To manage a [calendar link](https://registry.terraform.io/providers/tahacodes/stalwart/1.3.0/docs/resources/calendar_link), authenticate as the calendar owner. Anyone with the subscription URL can read the published calendar. Terraform marks the URL and secret as sensitive and stores both in state. Restrict access to state and its backups.

Moving from provider 0.x to 1.x requires configuration changes. See the [field mappings and permission changes](CHANGELOG.md#v100). The [release notes](https://github.com/tahacodes/terraform-provider-stalwart/releases) list the server versions tested with each provider.

## Quick start

This read-only example lists domain IDs on Stalwart 1.x. For Stalwart 0.16.x, change `version` to `"0.3.0"`.

### 1. Create `main.tf`

```hcl
terraform {
  required_version = ">= 1.9"

  required_providers {
    stalwart = {
      source  = "tahacodes/stalwart"
      version = "1.3.0"
    }
  }
}

provider "stalwart" {}

data "stalwart_domains" "all" {}

output "domain_ids" {
  value = data.stalwart_domains.all.ids
}
```

### 2. Connect to Stalwart

Set `STALWART_URL` to your server’s base URL. Authenticate with either a bearer token in `STALWART_TOKEN` or a username and password in `STALWART_USER` and `STALWART_PASSWORD`. The account needs permission to list domains.

### 3. Preview the result

```sh
terraform init
terraform plan
```

Look for `domain_ids` in the plan. This example reads the server without creating or changing any domains.

## Manage your server

| Task | Example |
| --- | --- |
| Add a domain and a mailbox | [Domain](examples/resources/stalwart_domain/resource.tf) · [User](examples/resources/stalwart_user/resource.tf) |
| Create and rotate an app password | [App password](examples/resources/stalwart_app_password/resource.tf) |
| Manage access | [Group](examples/resources/stalwart_group/resource.tf) · [Role](examples/resources/stalwart_role/resource.tf) |
| Configure network access | [HTTP](examples/resources/stalwart_http/resource.tf) · [Listener](examples/resources/stalwart_network_listener/resource.tf) |
| Connect a directory or database | [LDAP](examples/resources/stalwart_directory_ldap/resource.tf) · [PostgreSQL](examples/resources/stalwart_data_store/resource.tf) |
| Manage spam traps and trusted or blocked domains | [Spam filter lists](#spam-filter-lists) |

Review `terraform plan` before applying. If a domain or user already exists, the provider can adopt it and update it to match your configuration. Removing a singleton such as `stalwart_http` from Terraform leaves its server settings in place.

See [Managing Stalwart](USAGE.md) for imports, automatic reloads and secrets. Browse all 231 [resources](docs/resources/) and 320 [data sources](docs/data-sources/).

### Login and app passwords

A Stalwart account can have **one login password** and multiple app passwords. On Terraform 1.11 or later, use an [ephemeral variable with `secret_wo`](examples/resources/stalwart_user/resource.tf) to keep the login password out of plans and state. Increment `secret_wo_version` to change it.

Create a separate [app password](examples/resources/stalwart_app_password/resource.tf) for each application or device. Set `pgp_key` to encrypt the generated password before Terraform saves it. See [password rotation and migration](USAGE.md#user-passwords-and-app-passwords) for existing credentials.

### Spam filter lists

Use one [`stalwart_memory_lookup_key`](examples/resources/stalwart_memory_lookup_key/resource.tf) per entry. The namespace selects `spam-traps`, `trusted-domains` or `blocked-domains`. A spam trap needs an existing deliverable address.

## Stalwart 0.16.x notes

- **Upgrading from v0.2.5** requires removing inline `AppPassword` and `ApiKey` entries from `stalwart_user.credentials` if present. See the [v0.3.0 migration guide](https://github.com/tahacodes/terraform-provider-stalwart/blob/v0.3.0/USAGE.md#upgrading-from-v025).
- **HTTP redirects** require Stalwart 0.16.10 or later. Omit `redirect_root` on earlier releases.
- **Account locales** use names such as `en_US` through 0.16.19 and `en-US` from 0.16.20 onward. Provider v0.3.0 accepts both formats. Keep the spelling returned by your server.

## Development

See [Contributing](CONTRIBUTING.md) to build the provider, generate docs and run tests against a disposable server.

[MIT license](LICENSE).
