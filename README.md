# Terraform Provider for Stalwart

Manages configuration of a [Stalwart](https://stalw.art) 1.x mail and collaboration server through its JMAP management API.

**Breaking change in v0.3.0.** The provider targets Stalwart v1.3.1. Review the [attribute and permission changes](CHANGELOG.md) before upgrading. Keep the provider on v0.2.x for Stalwart 0.16.

Stalwart exposes its entire management surface as JMAP objects under the `x:` namespace, reached by `POST /jmap` with standard `get`, `set` and `query` methods. This provider speaks that protocol directly, so every resource supports real reads and therefore real drift detection.

The provider generates 230 resources and 320 data sources from the server's schema. You can manage accounts, directories, storage, security, mail delivery, spam filtering, DNS automation, telemetry and server settings. Read-only data sources expose runtime data such as queued messages, tasks and received reports.

## Upgrading from v0.2.x

Update both resource arguments and data source references. The [changelog](CHANGELOG.md) covers the other backends and lists every permission added or removed.

| Resource (without `stalwart_`) | Old attribute | v0.3.0 |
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

Review the plan before applying. For example, an account locale of `"en_US"` now uses `"en-US"`.

## Resource semantics

- Server settings such as `stalwart_http` or `stalwart_imap` are singletons: they always exist on the server, so creating the resource adopts the current settings, and destroying it only removes the resource from state.
- Creating a non-singleton resource whose primary key (for example a user email or a domain name) already exists on the server adopts that object instead of failing: it is updated to match the configuration and its id is recorded in state, with a warning. This covers accounts that Stalwart creates by itself when a directory user logs in before Terraform manages them.
- Backend choices are variant unions. Singleton unions such as `stalwart_data_store` take a `type` attribute (for example `PostgreSql`), while multi-instance unions map to one resource per variant, such as `stalwart_directory_ldap` or `stalwart_dns_server_cloudflare`.
- The provider preserves the configured value in state when Stalwart masks a secret as `****`. Leave `stalwart_system_settings.include_secrets` disabled to keep credentials out of management API responses.
- Stalwart persists settings changes without applying them to the running server. The provider therefore triggers the matching reload action (`ReloadSettings`, `ReloadTlsCertificates` or `ReloadBlockedIps`) after each apply, with coalescing so parallel applies do not cause redundant reloads. Directory-backed resources such as users, domains and roles take effect immediately and never trigger a reload. Set `auto_reload = false` on the provider to manage reloads yourself.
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
- Stalwart 1.x (schema version v1.3.1)

## Using the provider

```hcl
terraform {
  required_providers {
    stalwart = {
      source  = "tahacodes/stalwart"
      version = "~> 0.3.0"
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

Stalwart publishes a description of its configuration at `GET /api/schema`. The [v1.3.1 snapshot](schema/v1.3.1.json) contains 188 object types, 476 field groups and 262 enums. The generator reads this local file so it can run without a server.

The [v1.3.1 release sources](https://github.com/stalwartlabs/stalwart/tree/v1.3.1/resources/schema) also provide the compressed schema in `resources/schema/schema.json.gz`. To refresh from a running server, use the matching version and regenerate the provider and docs together.

```sh
make schema STALWART_URL=https://mail.example.com STALWART_USER=admin STALWART_PASSWORD=... STALWART_VERSION=v1.3.1
make generate
make docs
```

## Development

```sh
make build      # compile
make test       # unit tests
make acceptance-server  # starts Stalwart v1.3.1 in Docker and prints the environment to export
make testacc    # run after exporting the printed variables
make docs       # regenerate docs/ from schema descriptions and examples
make lint
```

Acceptance tests create real objects on the server they target. Never point them at production.

## License

MIT. See [LICENSE](LICENSE).
