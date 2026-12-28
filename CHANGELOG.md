# Changelog

## v1.3.0

- Updated the management schema to Stalwart v1.4.0. Existing configurations need no migration. The new fields cover calendar publishing, Web Key Directory publishing and TLS key exchange groups.
- Added the `stalwart_calendar_link` resource and the `stalwart_calendar_link` and `stalwart_calendar_links` data sources. Authenticate as the calendar owner. Protect Terraform state because the subscription URL and secret grant access to the calendar.

Acceptance tests passed on Stalwart v1.0.0, v1.0.3, v1.1.1, v1.2.4 and v1.4.0. The new features require Stalwart v1.4.0 or later.

## v1.2.0

- Added [optional OpenPGP delivery](USAGE.md#app-passwords) for `stalwart_app_password` ([#17](https://github.com/tahacodes/terraform-provider-stalwart/issues/17)). Set `pgp_key` to receive `encrypted_secret` and keep the new plaintext password out of state. Changing the key replaces the credential.
- Added [write-only login passwords](USAGE.md#login-passwords) to `stalwart_user` for Terraform 1.11 and later ([#18](https://github.com/tahacodes/terraform-provider-stalwart/issues/18)). Use an ephemeral input for `secret_wo` and increment `secret_wo_version` when rotating. Existing `secret` configurations remain supported.

Stalwart allows one login password per account and multiple app passwords. Use a separate `stalwart_app_password` resource for each application. See [password migration](USAGE.md#user-passwords-and-app-passwords) before switching from plaintext storage. Older plans and state snapshots can retain previous passwords.

This release uses the Stalwart v1.3.2 management schema. We tested the password lifecycle on Stalwart v1.0.0, v1.0.3, v1.1.1, v1.2.4 and v1.3.2 with Terraform 1.11.4 and 1.17.3. Upgrading from provider v1.1.0 with the existing password configuration produced an empty plan on Terraform 1.9.8.

## v1.1.0

- [Manage app passwords](USAGE.md#user-passwords-and-app-passwords) with `stalwart_app_password` ([#15](https://github.com/tahacodes/terraform-provider-stalwart/issues/15)). Stalwart generates the secret once and Terraform stores it as sensitive state. Increment `rotation_version` to replace it. Import by `ACCOUNT_ID/CREDENTIAL_ID` without recovering the secret.
- Both app password data sources accept an optional `account_id` and default to the authenticated account.
- Fixed [#16](https://github.com/tahacodes/terraform-provider-stalwart/issues/16). Updating `stalwart_user` no longer resends masked secondary credentials or removes them when managing a login password. The resource now accepts only `Password` entries in `credentials`. Remove other credential types from that list before upgrading and import existing app passwords separately.

This release uses the Stalwart v1.3.2 management schema. The password lifecycle was tested on Stalwart v1.0.0 and v1.3.2.

## v1.0.1

This release targets Stalwart 1.x and uses the v1.3.2 management schema. It has no configuration changes. The only schema change is a clearer `max_header_size` description on `stalwart_email`: values above 1 MiB count as 1 MiB. It is tested against Stalwart v1.0.0, v1.0.3, v1.1.1, v1.2.4 and v1.3.2.

## v1.0.0

**Breaking change.** This release targets Stalwart 1.x and uses the v1.3.1 management schema. For Stalwart 0.16, use [provider v0.2.5](https://github.com/tahacodes/terraform-provider-stalwart/releases/tag/v0.2.5). Update resource arguments and data source references before running `terraform plan`.

### Attribute changes

The table uses Terraform names. A moved or removed object includes its nested attributes. The provider does not rewrite existing HCL.

| Resource | Migration |
| --- | --- |
| `stalwart_acme_provider` | Remove `max_retries`. Set `description`, previously read-only. |
| `stalwart_authentication` | `password_max_length` → `max_password_length`, `password_min_length` → `min_password_length`, `password_min_strength` → `min_password_strength` |
| `stalwart_directory_ldap` | `filter_mailbox` → `filter_recipient` |
| `stalwart_dmarc_report_settings` | `aggregate_max_report_size` → `max_aggregate_report_size`. Remove `aggregate_subject`. |
| `stalwart_tls_report_settings` | Remove `subject`. |
| `stalwart_dns_resolver` | `concurrency` → `max_concurrent_requests` |
| `stalwart_dns_server_*` | `polling_interval` → `poll_interval`. For `stalwart_dns_server_cloudflare`, also remove `email` and use the token in `secret`. |
| `stalwart_domain` | `is_enabled` → `enable`, `logo` → `branding.logo` |
| `stalwart_group`, `stalwart_mailing_list`, `stalwart_user` | `aliases[].enabled` → `aliases[].enable` |
| `stalwart_user` | `credentials[].otp_auth` → `credentials[].otp_url` |
| `stalwart_http` | Replace `use_x_forwarded` with `client_ip_source`. Use `"peer"` for direct connections. For a listener reachable only through trusted proxies, choose `"xForwardedFor"` or `"forwarded"` and set `forwarded_hops` to the number of trusted hops. |
| `stalwart_mta_route_relay` | `address` → `host`. For password authentication, set `auth.type = "Basic"` and move `auth_username` → `auth.username`, `auth_secret` → `auth.secret`. Omit `auth` for the default of no authentication. See the [relay example](examples/resources/stalwart_mta_route_relay/resource.tf). |
| `stalwart_sender_auth` | Move the entire `dkim_sign_domain` expression to `stalwart_mta_stage_data.dkim_sign_domain`. |
| `stalwart_system_settings` | Remove `thread_pool_size`. |
| `stalwart_network_listener` | `tls_implicit` → `implicit_tls` |
| `stalwart_mta_milter` | `hostname` → `host`, `timeout_command` → `command_timeout`, `timeout_connect` → `connect_timeout`, `timeout_data` → `data_timeout` |
| `stalwart_mta_connection_strategy`, `stalwart_mta_inbound_session` | `source_ips` → `local_ips` and `source_ips[].source_ip` → `local_ips[].local_ip` on connection strategies and `timeout` → `idle_timeout` on inbound sessions |
| `stalwart_tracer_otel_http`, `stalwart_tracer_otel_grpc` | `endpoint` → `url` |
| `stalwart_tenant` | `logo` → `branding.logo` |

The server also split `stalwart_ai_model` into provider-specific resources such as `stalwart_ai_model_open_ai` and replaced `stalwart_spam_llm` with `stalwart_spam_ai`. Check the [resource reference](docs/resources/) for backend-specific changes. For user and account settings, `encryption_at_rest.type` now accepts `Enabled` or `Disabled` in place of cipher-specific variants.

### Selected new fields on existing resources

| Resource (without `stalwart_`) | New attributes |
| --- | --- |
| `acme_provider` | Read-only `account_hash_prefix`, `caa_identities`, `issuer_domain_names` |
| `authentication` | `max_passkeys` |
| `directory_ldap` | `url_failover`, `tls_settings` |
| `domain` | `allow_scim_provisioning`, `public_hostname`, `dkim_management.rsa_key_size`, `dns_management.allow_subdomain_signing` and the [`branding` object](docs/resources/domain.md#nestedatt--branding) |
| `group`, `user` | `external_id` |
| `http` | `forwarded_hops` defaults to 1 when using a forwarding header. |
| `mta_route_relay` | `tls_settings` and [`auth`](docs/resources/mta_route_relay.md#nestedatt--auth). Choose `None`, `Basic`, `OAuthToken` or `OAuthClient` for `auth.type`. OAuth fields include `token`, `token_url`, `client_id`, `client_secret`, `refresh_token` and `scope`. |
| `mta_stage_data`, `sieve_user_interpreter` | `dkim_sign_domain` selects the signing domain separately for SMTP and user Sieve scripts. |
| `system_settings` | `max_buffered_memory`, `tenant_trusted_destinations`, `include_secrets`. Leave `include_secrets` disabled during normal operation. |
| `user` | `encryption_at_rest.header_protection` and read-only `credentials[].algorithm`, `credentials[].key_id`, `credentials[].public_key` for the new `Passkey` variant. |

Both LDAP and SMTP relays take [`tls_settings`](docs/resources/directory_ldap.md#nestedatt--tls_settings) with `type = "Default"` or `"Custom"`. The custom option supports `verify_hostname`, `ca_certificates`, `revocation_lists`, `certificate` and `private_key`.

The generator now exposes maps of objects, including `system_settings.services` with `hostname` and `cleartext` per protocol, `email.default_folders` and the `queued_message.recipients` data source attribute. Those fields already existed on the server. Domain branding now accepts translations keyed by locale. Check account locales too, as `en_US` became `en-US`.

### Other renamed and removed attributes

The tables below omit the `stalwart_` prefix. For nested stores, apply the same changes under `store` and `stores[]` where applicable.

| Resource or backend | Migration |
| --- | --- |
| `alert` | `email_alert` → `channel`. Use `channel.type = "Email"` for email notifications. |
| `application` | `auto_update_frequency` → `auto_update_interval`, `enabled` → `enable` |
| `asn`, `http_lookup` | `asn.expires` and `http_lookup.refresh` → `refresh_interval` |
| `cache` | Remove `dns_rbl`. Review the broader `spam_lookup` setting. |
| `calendar_alarm` | `from_email` → `from_address`. Remove `template`. |
| `calendar_scheduling` | `itip_max_size` → `max_itip_size`. Replace `http_rsvp_url` with the shared `public_url` base. Remove `email_template` and `http_rsvp_template`. |
| `coordinator` | `brokers` or `addresses` → `hosts`, `timeout_message` → `message_timeout`, `timeout_session` → `session_timeout`, `timeout_connection` → `connect_timeout`, `timeout_request` → `request_timeout`. Rename `capacity_client`, `capacity_read_buffer`, `capacity_subscription` to `client_capacity`, `read_buffer_capacity`, `subscription_capacity`. |
| `data_retention` | Split `archive_deleted_items_for` into `archive_deleted_contacts_for`, `archive_deleted_emails_for`, `archive_deleted_events_for`, `archive_deleted_files_for` and `archive_deleted_scripts_for`. |
| `directory_oidc` | Remove `require_audience` and `require_scopes`. Review `accepted_audiences` and `unscoped_tokens` before migrating. They have different semantics. |
| `email` | Replace `encrypt_at_rest` with `stalwart_encryption.at_rest_enable`. Remove `encrypt_on_append` here and review `encryption_at_rest.encrypt_on_append` on accounts and account settings. |
| `enterprise` | Remove `logo_url`. Server branding is configured in `stalwart_branding`. |
| `imap` | `max_concurrent` → `max_concurrent_connections`, `max_request_rate` → `rate_limit`, `timeout_anonymous` → `anonymous_timeout`, `timeout_authenticated` → `authenticated_timeout`, `timeout_idle` → `idle_timeout` |
| `jmap` | `changes_max_results` → `max_changes_results`, `get_max_results` → `max_get_results`, `push_max_attempts` → `max_push_attempts`, `query_max_results` → `max_query_results`, `set_max_objects` → `max_set_objects`, `snippet_max_results` → `max_snippet_results` |
| `masked_email` | `enabled` → `enable`. Remove `account_id` from configuration because the server supplies it. |
| `metrics` | `open_telemetry.endpoint` → `open_telemetry.url` |
| `oidc_provider` | Remove `anonymous_client_registration`, `require_client_registration`, `auth_code_max_attempts` and `refresh_token_renewal`. Review `client_metadata_documents`. |
| `public_key` | `account_id`, `email_addresses` and `expires_at` are now read-only. |
| `search` | Remove `index_tracing_fields`. |
| `sieve_system_interpreter` | Remove `duplicate_expiry`. |
| `spam_classifier` | `train_frequency` → `train_interval` |
| `task_manager` | Remove `max_attempts` and `total_deadline`. `alert_after` controls reporting of failures. |
| `web_dav` | `live_property_max_size` → `max_live_property_size`, `request_max_size` → `max_request_size`. Remove `dead_property_max_size` and review `stalwart_metadata.max_entry_size`. |
| FoundationDB | `cluster_file` → `cluster.path` with `cluster.type = "File"` |
| PostgreSQL, MySQL, Redis | Review `timeout` per backend. PostgreSQL uses `connect_timeout` and `response_timeout`, MySQL uses `idle_timeout`, and Redis uses `connect_timeout`. |
| Meilisearch | `max_retries` → `max_polls` |
| S3 | `access_key` → `access_key_id`, `region.custom_endpoint` → `region.url`, `region.custom_region` → `region.region`. Remove `security_token` and use `session_token` for temporary credentials. |
| Azure Blob Storage | `access_key` → `auth.account_key` with `auth.type = "SharedKey"`, or `sas_token` → `auth.sas_token` with `auth.type = "SasToken"`. |

For read-only data sources, replace `report.date_range_begin` with `report.date_range_start` in both DMARC report types. Remove references to `archived_item.content`, `task.document_type` and `task.trace_id`.

### Upgrading from a development build with the v1.2.3 schema

The v1.2.3 development build exposed index queue status, OAuth grants and passkeys as resources. The v1.3.1 generator exposes these objects through read-only data sources. Review any existing resource addresses in state before applying.

Use `data.stalwart_index_queue_statuses` in place of `data.stalwart_index_queue_statuss`. Rename `data.stalwart_o_auth_grant` and `data.stalwart_o_auth_grants` to `data.stalwart_oauth_grant` and `data.stalwart_oauth_grants`. The `stalwart_directory_oidc.trusted_provider` and `stalwart_enterprise.logo` attributes have also been removed.

### DNS provider credentials

All DNS variants use `poll_interval`. These additional changes use the suffix after `stalwart_dns_server_`.

| Variants | Migration |
| --- | --- |
| `alidns`, `baidu_cloud`, `huawei_cloud`, `nifcloud`, `volcengine` | `access_key` → `access_key_id`. On `alidns`, also rename `security_token` → `session_token`. |
| `bluecat_v2`, `cpanel`, `plesk` | `base_url` → `url` |
| `constellix`, `dns_made_easy`, `exoscale`, `godaddy`, `porkbun`, `spaceship`, `web_support` | `api_key` → `api_key_id`. On `porkbun`, move `secret_api_key` into `secret`. |
| `dnsimple`, `domeneshop`, `lua_dns`, `name_dot_com`, `vercel` | `auth_token` → `token`. On `dnsimple`, remove the deprecated `secret`. |
| `glesys` | `api_user` → `username` |
| `infoblox` | `port` is now a number. |
| `lightsail`, `route53` | `secret_access_key` → `secret_key` |
| `netcup` | Remove `customer_number` and `password`. Supply `api_key` as a secret object. |
| `tencent_cloud` | `secret_id` → `access_key_id` |
| `ultra_dns` | `endpoint` → `url` |

### Permissions

The case-sensitive `Permission` enum grew from 660 to 732 values. It applies to `enabled_permissions` and `disabled_permissions` on roles, the corresponding fields under `permissions` on accounts and tenants, and `credentials[].permissions.permissions` on users. The `permissions.type` and `credentials[].permissions.type` choices are unchanged.

#### Removed permissions (37)

Remove the following retired values from configured sets. Review the [v1.3.1 permission list](schema/v1.3.1.json) before granting replacements.

- `jmapPrincipalCreate`, `jmapPrincipalDestroy`, `jmapPrincipalUpdate`
- `oAuthClientOverride`, `oAuthClientRegistration`
- `sysActionDestroy`, `sysActionGet`, `sysActionQuery`, `sysActionUpdate`
- `sysArchivedItemCreate`
- `sysArfExternalReportCreate`, `sysArfExternalReportUpdate`
- `sysClusterNodeCreate`, `sysClusterNodeDestroy`, `sysClusterNodeUpdate`
- `sysDmarcExternalReportCreate`, `sysDmarcExternalReportUpdate`, `sysDmarcInternalReportCreate`
- `sysLogCreate`, `sysLogDestroy`, `sysLogUpdate`
- `sysMetricCreate`, `sysMetricDestroy`, `sysMetricUpdate`
- `sysQueuedMessageCreate`
- `sysSpamLlmGet`, `sysSpamLlmUpdate`, `sysSpamTrainingSampleUpdate`
- `sysTlsExternalReportCreate`, `sysTlsExternalReportUpdate`, `sysTlsInternalReportCreate`
- `sysTraceCreate`, `sysTraceDestroy`, `sysTraceUpdate`
- `taskIndexDocument`, `taskIndexTrace`, `taskUnindexDocument`

#### Added permissions (109)

- `calendarBookingManageTemplates`, `calendarBookingPublish`, `calendarPollInvite`, `calendarPollPublicLink`
- `imapMetadataGet`, `imapMetadataPrivate`, `imapMetadataSet`
- `jmapMetadataGet`, `jmapMetadataPrivate`, `jmapMetadataSet`
- `scimAccess`
- `sysBlockedSenderCreate`, `sysBlockedSenderDestroy`, `sysBlockedSenderGet`, `sysBlockedSenderQuery`
- `sysBookingCreate`, `sysBookingDestroy`, `sysBookingGet`, `sysBookingQuery`, `sysBookingUpdate`
- `sysBookingPageCreate`, `sysBookingPageDestroy`, `sysBookingPageGet`, `sysBookingPageQuery`, `sysBookingPageUpdate`
- `sysBookingProfileGet`, `sysBookingProfileUpdate`
- `sysBookingSlotGet`, `sysBookingSlotQuery`
- `sysBrandingGet`, `sysBrandingUpdate`
- `sysCalendarSettingsGet`, `sysCalendarSettingsUpdate`
- `sysEncryptionGet`, `sysEncryptionUpdate`
- `sysExchangeGet`, `sysExchangeUpdate`
- `sysExternalPublicKeyCreate`, `sysExternalPublicKeyDestroy`, `sysExternalPublicKeyGet`, `sysExternalPublicKeyQuery`, `sysExternalPublicKeyUpdate`
- `sysIndexQueueStatusGet`, `sysIndexQueueStatusQuery`, `sysIndexQueueStatusUpdate`
- `sysMailRuleCreate`, `sysMailRuleDestroy`, `sysMailRuleGet`, `sysMailRuleQuery`, `sysMailRuleUpdate`
- `sysMessagingGatewayCreate`, `sysMessagingGatewayDestroy`, `sysMessagingGatewayGet`, `sysMessagingGatewayQuery`, `sysMessagingGatewayUpdate`
- `sysMetadataGet`, `sysMetadataUpdate`
- `sysOAuthGrantDestroy`, `sysOAuthGrantGet`, `sysOAuthGrantQuery`
- `sysPasskeyCreate`, `sysPasskeyDestroy`, `sysPasskeyGet`, `sysPasskeyQuery`, `sysPasskeyUpdate`
- `sysPollCreate`, `sysPollDestroy`, `sysPollGet`, `sysPollQuery`, `sysPollUpdate`
- `sysPollResponseCreate`, `sysPollResponseDestroy`, `sysPollResponseGet`, `sysPollResponseQuery`, `sysPollResponseUpdate`
- `sysPublicOptOutCreate`, `sysPublicOptOutDestroy`, `sysPublicOptOutGet`, `sysPublicOptOutQuery`, `sysPublicOptOutUpdate`
- `sysSafeSenderCreate`, `sysSafeSenderDestroy`, `sysSafeSenderGet`, `sysSafeSenderQuery`
- `sysSmimeTrustAnchorCreate`, `sysSmimeTrustAnchorDestroy`, `sysSmimeTrustAnchorGet`, `sysSmimeTrustAnchorQuery`, `sysSmimeTrustAnchorUpdate`
- `sysSpamAiGet`, `sysSpamAiUpdate`
- `sysSymmetricKeyCreate`, `sysSymmetricKeyDestroy`, `sysSymmetricKeyGet`, `sysSymmetricKeyQuery`, `sysSymmetricKeyUpdate`
- `sysVideoProviderCreate`, `sysVideoProviderDestroy`, `sysVideoProviderGet`, `sysVideoProviderQuery`, `sysVideoProviderUpdate`
- `taskBlobRecode`, `taskBookingMessage`, `taskBookingTimeout`, `taskDmarcReportWindow`, `taskExternalPublicKeyMaintenance`, `taskPollMessage`, `taskShareRevokeCleanup`, `taskTlsReportWindow`
