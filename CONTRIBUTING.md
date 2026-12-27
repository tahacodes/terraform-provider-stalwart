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

CI exercises Stalwart v0.16.0, v0.16.17, v0.16.19, v0.16.20 and v0.16.27. Use `STALWART_IMAGE=stalwartlabs/stalwart:v0.16.27 make acceptance-server` to select a version. The test container uses its built-in spam rules so newer rule syntax cannot break older servers.

## Update the schema

The provider uses the v0.16.17 snapshot plus the v0.16.20 locale list. Keep both locale formats available. Check imports on either side of the change before publishing.

To refresh the snapshot from a matching test server, set `STALWART_URL`, `STALWART_USER` and `STALWART_PASSWORD`, then run

```sh
make schema STALWART_VERSION=v0.16.17
make generate
make docs
```

Edit files under `examples/` or `templates/` to change generated documentation. Run `make docs` and commit the regenerated files with the sources.

## Release documentation

Keep the compatibility tables in [README.md](README.md#compatibility) and [templates/index.md.tmpl](templates/index.md.tmpl) aligned. Link each provider tag to its versioned Terraform Registry page. Record the server versions tested in the release notes and confirm the documented provider version installs with `terraform init`.
