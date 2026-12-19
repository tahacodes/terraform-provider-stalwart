"""Find Stalwart releases and prepare a reviewable update in a disposable checkout."""

import argparse
import base64
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

VERSION_FILE = Path("schema/version")
PROVIDER = "registry.terraform.io/tahacodes/stalwart"


def version(tag):
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", tag):
        raise ValueError(f"Expected a stable vX.Y.Z tag, got {tag!r}")
    return tuple(map(int, tag[1:].split(".")))


def github(*args):
    return subprocess.check_output(["gh", *args], text=True).strip()


def proposed(tag):
    # Respect previously closed bot PRs and in-progress maintainer upgrades.
    if github("pr", "list", "--head", f"automation/stalwart-{tag}", "--state", "all",
              "--json", "number", "--jq", ".[].number"):
        return True
    pulls = github("pr", "list", "--state", "open", "--limit", "100",
                   "--json", "number,isCrossRepository", "--jq",
                   ".[] | select(.isCrossRepository == false) | .number")
    for number in pulls.splitlines():
        files = github("api", "--paginate", "repos/{owner}/{repo}/pulls/" + number + "/files",
                       "--jq", ".[].filename")
        if f"schema/{tag}.json" in files.splitlines():
            return True
    return False


def latest_release(current):
    # A new upstream major needs an explicit support decision. Keep finding
    # updates to this line even when another line has the latest release.
    major = version(current)[0]
    tags = github("api", "--paginate", "repos/stalwartlabs/stalwart/releases?per_page=100",
                  "--jq", ".[] | select(.draft == false and .prerelease == false) | .tag_name")
    candidates = [tag for tag in tags.splitlines()
                  if re.fullmatch(rf"v{major}\.[0-9]+\.[0-9]+", tag)]
    if not candidates:
        raise ValueError(f"No stable Stalwart v{major}.x release found")
    return max(candidates, key=version)


def check(preview):
    current = VERSION_FILE.read_text().strip()
    tag = latest_release(current)
    if version(tag) <= version(current):
        print("Already up to date.")
    elif not preview and proposed(tag):
        print(f"A PR already covers {tag}.")
    else:
        print(f"Preparing {tag}")
        with open(os.environ["GITHUB_OUTPUT"], "a") as output:
            print(f"tag={tag}", file=output)


def decode_schema(compressed, checksum):
    # Stalwart publishes a URL-safe, unpadded SHA-256 of the gzip file.
    digest = base64.urlsafe_b64encode(hashlib.sha256(compressed).digest()).rstrip(b"=")
    if digest != checksum.strip():
        raise ValueError("Stalwart schema checksum mismatch")
    raw = gzip.decompress(compressed)
    data = json.loads(raw)
    for key in ("objects", "schemas", "fields", "enums"):
        if not isinstance(data.get(key), dict) or not data[key]:
            raise ValueError(f"Missing or invalid schema section {key}")
    return raw


def download(tag):
    version(tag)
    base = f"https://raw.githubusercontent.com/stalwartlabs/stalwart/{tag}/resources/schema/"

    def fetch(name):
        return subprocess.check_output(["curl", "-fsS", "--retry", "3", "--max-time", "90",
                                        base + name])

    return decode_schema(fetch("schema.json.gz"), fetch("schema.json.sha256"))


def provider_schema(source=Path(".")):
    # Inspect the actual Terraform interface, including generator overrides.
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        subprocess.run(["go", "build", "-o", root / "terraform-provider-stalwart", "."],
                       cwd=source, check=True)
        config = root / "terraform.rc"
        config.write_text('provider_installation {\n  dev_overrides {\n'
                          f'    "{PROVIDER}" = "{root}"\n  }}\n}}\n')
        (root / "main.tf").write_text('terraform {\n  required_providers {\n'
                                      '    stalwart = { source = "tahacodes/stalwart" }\n  }\n}\n')
        raw = subprocess.check_output(
            ["terraform", "providers", "schema", "-json"], cwd=root,
            env={**os.environ, "TF_CLI_CONFIG_FILE": str(config), "CHECKPOINT_DISABLE": "1"},
        )
        return json.loads(raw)["provider_schemas"][PROVIDER]


def kind(attr):
    if "nested_type" in attr:
        return attr["nested_type"]["nesting_mode"] + " object"
    value = attr["type"]
    return value if isinstance(value, str) else json.dumps(value, separators=(",", ":"))


def attributes(path, old, new):
    removed = sorted(old.keys() - new.keys())
    added = sorted(new.keys() - old.keys())
    for name in removed:
        description = old[name].get("description")
        matches = [key for key in added if description and new[key].get("description") == description
                   and kind(new[key]) == kind(old[name])]
        hint = f" (possible rename to `{matches[0]}`)" if len(matches) == 1 else ""
        yield f"Removed `{path}.{name}`{hint}"
    for name in sorted(new):
        field = f"{path}.{name}"
        before, after = old.get(name, {}), new[name]
        if after.get("required") and not before.get("required"):
            yield f"Now required `{field}`"
        if not before:
            continue
        if kind(before) != kind(after):
            yield f"Changed `{field}` from `{kind(before)}` to `{kind(after)}`"
        if (before.get("optional") or before.get("required")) and not (
                after.get("optional") or after.get("required")):
            yield f"Now read-only `{field}`"
        if "nested_type" in before and "nested_type" in after:
            yield from attributes(field, before["nested_type"]["attributes"],
                                  after["nested_type"]["attributes"])
    if added:
        yield f"Added to `{path}` " + ", ".join(f"`{name}`" for name in added)


def changes(before, after, old_enums, new_enums):
    for group, prefix in [("resource_schemas", ""), ("data_source_schemas", "data.")]:
        old, new = before[group], after[group]
        for name in sorted(old.keys() - new.keys()):
            yield f"Removed `{prefix}{name}`"
        for name in sorted(new.keys() - old.keys()):
            yield f"Added `{prefix}{name}`"
        for name in sorted(old.keys() & new.keys()):
            yield from attributes(prefix + name, old[name]["block"]["attributes"],
                                  new[name]["block"]["attributes"])
    for name in sorted(old_enums):
        removed = {x["name"] for x in old_enums[name]} - {
            x["name"] for x in new_enums.get(name, [])}
        if removed:
            yield f"Removed from server enum `{name}` " + ", ".join(f"`{v}`" for v in sorted(removed))


def report(before, after, old_enums, new_enums):
    diff = list(changes(before, after, old_enums, new_enums))
    lines = "".join(f"- {line}\n" for line in diff) or "No structural changes detected.\n"
    return f"### Schema changes ({len(diff)})\n\n" + lines


def compare(base):
    # Older base commits have no schema/version file. Their Terraform schemas
    # still provide the field comparison, without an upstream enum comparison.
    def enums(source):
        tag = (source / VERSION_FILE).read_text().strip()
        version(tag)
        return json.loads((source / f"schema/{tag}.json").read_bytes())["enums"]

    old, new = {}, {}
    if (base / VERSION_FILE).exists():
        old, new = enums(base), enums(Path("."))
    print(report(provider_schema(base), provider_schema(), old, new))


def prepare(tag, output):
    current = VERSION_FILE.read_text().strip()
    if version(tag)[0] != version(current)[0]:
        raise ValueError(f"Expected the same Stalwart major version as {current}")
    if version(tag) <= version(current):
        raise ValueError(f"Expected a newer release than {current}")
    raw = download(tag)
    old = json.loads(Path(f"schema/{current}.json").read_bytes())
    before = provider_schema()
    # The README lists released provider versions. Only the development
    # snapshot should advance when an upstream schema is proposed.
    Path(f"schema/{tag}.json").write_bytes(raw)
    VERSION_FILE.write_text(tag + "\n")
    subprocess.run(["make", "generate"], check=True)
    after = provider_schema()
    subprocess.run(["make", "docs"], check=True)
    summary = (
        f"Update the Stalwart schema from {current} to "
        f"[{tag}](https://github.com/stalwartlabs/stalwart/releases/tag/{tag}).\n\n"
        "Review removed fields, possible renames, validator changes and acceptance results. "
        "Check the examples and migration notes before merging. "
        "Provider releases are tagged separately.\n\n"
    )
    output.mkdir(parents=True, exist_ok=True)
    details = report(before, after, old["enums"], json.loads(raw)["enums"])
    (output / "changes.md").write_text(summary + details)
    if len(details.encode()) > 54000:
        details = details.encode()[:53000].decode(errors="ignore").rpartition("\n")[0]
        details += "\n\nSee the workflow artifact for the full report.\n"
    (output / "body.md").write_text(summary + details)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    modes = parser.add_subparsers(dest="mode", required=True)
    modes.add_parser("check").add_argument("--preview", action="store_true")
    modes.add_parser("compare").add_argument("base", type=Path)
    update = modes.add_parser("prepare")
    update.add_argument("tag")
    update.add_argument("output", type=Path)
    args = parser.parse_args()
    if args.mode == "check":
        check(args.preview)
    elif args.mode == "compare":
        compare(args.base)
    else:
        prepare(args.tag, args.output)
