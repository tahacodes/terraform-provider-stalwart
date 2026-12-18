#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
terraform fmt -check -recursive examples

# Validate against this checkout, including changes that are not on the Registry yet.
tmp="$(mktemp -d)"
trap 'rm -rf -- "$tmp"' EXIT
mkdir "$tmp/bin" "$tmp/examples" "$tmp/quickstart"
go build -o "$tmp/bin/terraform-provider-stalwart" .
export TF_CLI_CONFIG_FILE="$tmp/terraform.rc"
cat > "$TF_CLI_CONFIG_FILE" <<EOF
provider_installation {
  dev_overrides {
    "registry.terraform.io/tahacodes/stalwart" = "$tmp/bin"
  }
}
EOF

# The resource examples share the sample domain and provider configuration.
cat examples/provider/*.tf examples/resources/*/*.tf examples/data-sources/*/*.tf > "$tmp/examples/main.tf"
cat > "$tmp/examples/variables.tf" <<'EOF'
variable "cloudflare_api_token" { type = string }
variable "database_password" { type = string }
variable "ldap_bind_password" { type = string }
EOF
terraform -chdir="$tmp/examples" validate

# Check the README's standalone quick start separately from the other examples.
awk '/^```hcl$/ { copy = 1; next } copy && /^```$/ { exit } copy' README.md > "$tmp/quickstart/main.tf"
test -s "$tmp/quickstart/main.tf"
terraform -chdir="$tmp/quickstart" validate
