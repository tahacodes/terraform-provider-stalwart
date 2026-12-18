# Changelog

## v0.2.5

This maintenance release supports Stalwart 0.16.x and preserves the Terraform schema from v0.2.4. For Stalwart 1.x, use [provider v1.0.0](https://github.com/tahacodes/terraform-provider-stalwart/releases/tag/v1.0.0).

- Terraform now accepts the locale names used before and after Stalwart v0.16.20 when importing users and configuring groups, account settings and search. Keep the spelling your server returns, such as `en_US` or `en-US`. See [issue #2](https://github.com/tahacodes/terraform-provider-stalwart/issues/2).
- The [compatibility table](README.md#compatibility) lists the supported server lines and provider version constraints.
