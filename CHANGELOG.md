# Changelog

## Unreleased

- Fixed [#16](https://github.com/tahacodes/terraform-provider-stalwart/issues/16) for Stalwart 0.16. User updates and login password changes preserve app passwords and API keys.
- **Configuration change.** Only a single `Password` entry belongs in `stalwart_user.credentials`. Remove inline `AppPassword` or `ApiKey` entries before upgrading. Existing credentials stay on the server. See the [migration guide](USAGE.md#upgrading-from-v025).
- Added [app password management](USAGE.md#app-passwords) with account-scoped data sources, import, rotation and optional OpenPGP encryption ([#15](https://github.com/tahacodes/terraform-provider-stalwart/issues/15), [#17](https://github.com/tahacodes/terraform-provider-stalwart/issues/17)).
- Added [write-only login passwords](USAGE.md#login-passwords) for Terraform 1.11 or later ([#18](https://github.com/tahacodes/terraform-provider-stalwart/issues/18)). Existing `secret` configurations remain supported and retain their password in state.

## v0.2.5

This maintenance release supports Stalwart 0.16.x and preserves the Terraform schema from v0.2.4. For Stalwart 1.x, use [provider v1.0.0](https://github.com/tahacodes/terraform-provider-stalwart/releases/tag/v1.0.0).

- Terraform now accepts the locale names used before and after Stalwart v0.16.20 when importing users and configuring groups, account settings and search. Keep the spelling your server returns, such as `en_US` or `en-US`. See [issue #2](https://github.com/tahacodes/terraform-provider-stalwart/issues/2).
- Updates now skip fields that are null in both the plan and the prior state. This lets `stalwart_http` update HSTS on servers before v0.16.10, which reject patches containing `redirectRoot`.
- The [compatibility table](README.md#compatibility) lists the supported server lines and provider version constraints.
