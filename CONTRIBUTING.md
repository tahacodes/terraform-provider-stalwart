# Contributing

Use Go 1.26.6 or later and Terraform 1.9 or later. Use Terraform 1.11 or later to validate all examples and run the write-only password tests. Live acceptance tests require Docker. Use a disposable server because the tests create objects and change server settings.

## Build and test

```sh
make build
make test
make lint
make generate
make docs
./scripts/validate-examples.sh
```

Run `make acceptance-server`, export the test credentials it prints, then run `make testacc`. Remove the container with the command printed by the startup script.

CI exercises Stalwart v1.0.0, v1.0.3, v1.1.1, v1.2.4 and the [selected schema version](schema/version). Use `make acceptance-server STALWART_VERSION=v1.0.3` to test a specific version.

## Update the schema

[schema/version](schema/version) selects the checked-in Stalwart schema used for code generation and the default acceptance server. Older snapshots remain available for comparison.

To refresh the snapshot from a matching test server, set `STALWART_URL`, `STALWART_USER` and `STALWART_PASSWORD`, then run

```sh
make schema STALWART_VERSION="$(cat schema/version)"
make generate
make docs
```

Edit files under `examples/` or `templates/` to change generated documentation. Run `make docs` and commit the regenerated files with the sources.

### Automatic schema updates

The [existing workflow](.github/workflows/update-schema.yml) checks stable Stalwart 1.x releases daily at 05:23 UTC. It skips versions covered by an open maintainer PR or a previous automation PR. For a newer release, it checks the compressed schema against its published checksum, updates `schema/version`, regenerates code and docs, and runs tests before proposing a PR.

To inspect a candidate, run **Update Stalwart schema** from the Actions tab with **Preview** selected. Preview also works for a release already covered by a PR. Download the `schema-update` artifact for the patch and schema report.

The generation job compares Terraform schemas on code PRs. Review removed attributes, type changes, required fields and removed enum values. Possible renames are inferred from types and descriptions. Check nested fields, backend behavior and acceptance results before merging.

GitHub requires [permission for Actions to create pull requests](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/enabling-features-for-your-repository/managing-github-actions-settings-for-a-repository#preventing-github-actions-from-creating-or-approving-pull-requests). A maintainer may need to [approve CI runs on bot PRs](https://docs.github.com/en/actions/concepts/security/github_token#when-github_token-triggers-workflow-runs).

## Release documentation

Keep the compatibility tables in [README.md](README.md#compatibility) and [templates/index.md.tmpl](templates/index.md.tmpl) aligned. Link each provider tag to its versioned Terraform Registry page. Record the server versions tested in the release notes and confirm the documented provider version installs with `terraform init`.
