# Terraform Provider for Stalwart

Manages a [Stalwart](https://stalw.art) mail and collaboration server through its JMAP management API.

## Compatibility

Choose the provider version for your Stalwart server. Branch names follow the Stalwart major version.

| Branch | Stalwart | Terraform provider | Version constraint | Support |
| --- | --- | --- | --- | --- |
| — | ≤ 0.15.x | — | — | Unsupported |
| [`release/v0.x`](https://github.com/tahacodes/terraform-provider-stalwart/tree/release/v0.x) | 0.16.x | [v0.2.5](https://github.com/tahacodes/terraform-provider-stalwart/releases/tag/v0.2.5) | `~> 0.2.5` | Legacy maintenance |
| [`release/v1.x`](https://github.com/tahacodes/terraform-provider-stalwart/tree/release/v1.x) | 1.x | [v1.0.0](https://github.com/tahacodes/terraform-provider-stalwart/releases/tag/v1.0.0) | `~> 1.0` | Active |

Each provider build uses one server schema. [Acceptance tests](https://github.com/tahacodes/terraform-provider-stalwart/actions/workflows/test.yml) exercise selected server versions and operations. Features added in later server releases require a server that supports them.

Development for Stalwart 1.x happens on `main`. CI tests it against v1.0.0, v1.0.3, v1.1.1, v1.2.4 and the [selected schema version](schema/version). The maintenance branch tests v0.16.0, v0.16.17, v0.16.19, v0.16.20 and v0.16.27, covering both [account locale formats](https://github.com/tahacodes/terraform-provider-stalwart/issues/2).

On Stalwart 0.16.x, `stalwart_http.redirect_root` requires v0.16.10 or later. Omit it on earlier versions.

## Upgrading from v0.2.x

**The v1.0.0 upgrade requires configuration changes.** Update both resource arguments and data source references. See the [changelog](CHANGELOG.md) for additional backend and permission changes.

| Resource (without `stalwart_`) | Old attribute | v1.0.0 |
| --- | --- | --- |
| `acme_provider` | `max_retries` | Removed. Set the newly required `description`. |
| `authentication` | `password_min_length`, `password_max_length`, `password_min_strength` | `min_password_length`, `max_password_length`, `min_password_strength` |
| `directory_ldap` | `filter_mailbox` | `filter_recipient` |
| `dmarc_report_settings` | `aggregate_max_report_size`, `aggregate_subject` | `max_aggregate_report_size`, subject removed |
| `tls_report_settings` | `subject` | Removed |
| `dns_resolver` | `concurrency` | `max_concurrent_requests` |
| `dns_server_*` | `polling_interval` | `poll_interval`. Cloudflare also drops `email`. |
| `domain`, `tenant` | `logo` | `branding.logo` |
| `domain` | `is_enabled` | `enable` |
| `group`, `user`, `mailing_list` | `aliases[].enabled` | `aliases[].enable` |
| `user` | `credentials[].otp_auth` | `credentials[].otp_url` |
| `http` | `use_x_forwarded` | `client_ip_source` and `forwarded_hops`. Use `"peer"` for direct connections. |
| `mta_route_relay` | `address`, `auth_username`, `auth_secret` | `host`, `auth.username`, `auth.secret` with [`auth.type = "Basic"`](examples/resources/stalwart_mta_route_relay/resource.tf) |
| `sender_auth` | `dkim_sign_domain` | Move to `stalwart_mta_stage_data.dkim_sign_domain`. |
| `system_settings` | `thread_pool_size` | Removed |

Stalwart 1.x uses locale names such as `en-US`. If you are upgrading from a server that used `en_US`, update the configured locale as well. Run `terraform plan` before applying and commit your dependency lock file. A constraint like `~> 0.1` also permits future 0.x releases that may contain breaking changes.

## Provider coverage

The provider reads and writes Stalwart's `x:` objects through `POST /jmap`. Terraform compares the server's current settings with your configuration to detect drift.

Browse the 230 generated [resources](docs/resources/) and 320 [data sources](docs/data-sources/) for accounts, directories, storage, security, mail delivery, spam filtering, DNS automation, telemetry and server settings. For Stalwart 0.16.x, use the [v0.2.5 reference](https://github.com/tahacodes/terraform-provider-stalwart/tree/v0.2.5/docs).

### Spam filter lists

Use one [`stalwart_memory_lookup_key`](docs/resources/memory_lookup_key.md#example-usage) per entry under **Settings → Spam Filter → Lists**. The namespace selects the list.

| List | `namespace` | Example `key` |
| --- | --- | --- |
| Spam Traps | `spam-traps` | `trap@example.com` |
| Trusted Domains | `trusted-domains` | `example.org` |
| Blocked Domains | `blocked-domains` | `unwanted.example.net` |

Use an existing deliverable address for a spam trap. Adding the entry does not create a mailbox. If you set `auto_reload = false`, run Stalwart's `ReloadLookupStores` action after changing the lists.

## Resource semantics

- Server settings such as `stalwart_http` or `stalwart_imap` are singletons: they always exist on the server, so creating the resource adopts the current settings, and destroying it only removes the resource from state.
- Creating a non-singleton resource whose primary key (for example a user email or a domain name) already exists on the server adopts that object instead of failing: it is updated to match the configuration and its id is recorded in state, with a warning. This covers accounts that Stalwart creates by itself when a directory user logs in before Terraform manages them.
- Backend choices are variant unions. Singleton unions such as `stalwart_data_store` take a `type` attribute (for example `PostgreSql`), while multi-instance unions map to one resource per variant, such as `stalwart_directory_ldap` or `stalwart_dns_server_cloudflare`.
- The provider preserves the configured value in state when Stalwart masks a secret as `****`. Leave `stalwart_system_settings.include_secrets` disabled to keep credentials out of management API responses.
- Stalwart persists settings changes without applying them to the running server. The provider therefore triggers the matching reload action (`ReloadSettings`, `ReloadTlsCertificates`, `ReloadBlockedIps` or `ReloadLookupStores`) after each apply, with coalescing so parallel applies do not cause redundant reloads. Directory-backed resources such as users, domains and roles take effect immediately and never trigger a reload. Set `auto_reload = false` on the provider to manage reloads yourself.
- Every resource has a matching data source with the same name, looked up by `id` or, where the object has one, by `name`. Plural data sources such as `stalwart_domains` list all identifiers of a type. Read-only runtime objects that are deliberately not resources are also available as data sources: `stalwart_queued_message`, `stalwart_task`, `stalwart_log`, `stalwart_metric`, `stalwart_archived_item`, `stalwart_cluster_node`, `stalwart_api_key`, `stalwart_app_password`, the DMARC/TLS/ARF report objects and their plural forms. By default Stalwart masks secrets in data source responses as `****`.
- The provider checks required attributes at plan time. Stalwart validates additional constraints, including variant-specific fields, when you apply.

## Keeping secrets out of state

Two mechanisms keep secret values out of the Terraform state file:

- Most credentials are secret unions with three variants. `type = "Value"` embeds the secret in configuration and state; `type = "EnvironmentVariable"` and `type = "File"` make the server read the secret from its own environment or filesystem, so the value never touches Terraform at all:

  ```hcl
  secret = {
    type          = "EnvironmentVariable"
    variable_name = "CLOUDFLARE_API_TOKEN"
  }
  ```

- Plain string secrets (`stalwart_oauth_client.secret`, `stalwart_acme_provider.eab_hmac_key`) have a write-only companion. Set `secret_wo` instead of `secret` and the value is sent to the server but never stored in state or plan; change `secret_wo_version` to roll the secret. Requires Terraform 1.11 or later:

  ```hcl
  resource "stalwart_oauth_client" "app" {
    client_id         = "my-app"
    secret_wo         = var.oauth_secret
    secret_wo_version = 1
  }
  ```

## Requirements

- [Terraform](https://developer.hashicorp.com/terraform/downloads) >= 1.9
- [Go](https://go.dev/doc/install) >= 1.26.6 to build from source
- A Stalwart version from the [compatibility table](#compatibility)

## Using the provider

This example targets Stalwart 1.x. For Stalwart 0.16.x, use the [v0.2.5 example](https://github.com/tahacodes/terraform-provider-stalwart/tree/v0.2.5/examples/provider) and pin `~> 0.2.5`.

```hcl
terraform {
  required_providers {
    stalwart = {
      source  = "tahacodes/stalwart"
      version = "~> 1.0"
    }
  }
}

provider "stalwart" {
  endpoint = "https://mail.example.com"
  username = "admin"
  password = var.stalwart_admin_password
}

resource "stalwart_http" "this" {
  use_permissive_cors = true
  enable_hsts         = true
}
```

Credentials may also come from the environment, using the same variables as `stalwart-cli`:

| Variable | Purpose |
| --- | --- |
| `STALWART_URL` | Base URL of the server |
| `STALWART_USER` | Basic-auth username |
| `STALWART_PASSWORD` | Basic-auth password |
| `STALWART_TOKEN` | Bearer token, instead of username and password |

## Schema-driven design

Stalwart publishes a machine-readable description of its configuration at `GET /api/schema`. [schema/version](schema/version) selects the checked-in snapshot for generation and the default Docker acceptance server. Older snapshots remain available for comparison.

The [Stalwart release sources](https://github.com/stalwartlabs/stalwart/tree/main/resources/schema) include the compressed schema and its checksum. To refresh the selected snapshot from a running server, use the matching Stalwart version.

```sh
make schema STALWART_URL=https://mail.example.com STALWART_USER=admin STALWART_PASSWORD=... STALWART_VERSION="$(cat schema/version)"
make generate
make docs
```

### Automatic schema updates

The [update workflow](.github/workflows/update-schema.yml) checks the latest stable Stalwart 1.x release daily at 05:23 UTC. It skips versions already covered by a maintainer PR or a previous automation PR. For a newer release it verifies the upstream compressed schema against its published checksum, updates `schema/version` on `main`, regenerates the provider and docs, and runs the Go tests before opening a PR. Merging and tagging remain manual.

To try it without publishing, run **Update Stalwart schema** from the Actions tab with **Preview** selected. Preview also works when a PR already covers the new release. Download the `schema-update` artifact for the patch and full report. If generation fails, check the generator log for outdated required fields or unsupported types.

GitHub requires [permission for Actions to create pull requests](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/enabling-features-for-your-repository/managing-github-actions-settings-for-a-repository#preventing-github-actions-from-creating-or-approving-pull-requests). A maintainer may need to [approve CI runs on bot PRs](https://docs.github.com/en/actions/concepts/security/github_token#when-github_token-triggers-workflow-runs).

On each code PR, the generation job compares the base and proposed Terraform schemas. Review its job summary for removed attributes, type changes, required fields and removed server enum values. Possible renames are inferred from matching types and descriptions. Check the migration manually, especially for nested fields and changes in behavior. When releasing, update the provider tag in the compatibility table and list the tested Stalwart versions in the release notes.

## Development

```sh
make build      # compile
make test       # unit tests
make acceptance-server  # start the selected Stalwart image in Docker and print the test environment
make testacc    # acceptance tests, requires a reachable Stalwart server
make docs       # regenerate docs/ from schema descriptions and examples
make lint
```

Acceptance tests create real objects on the server they target. Never point them at production.

## License

MIT. See [LICENSE](LICENSE).
