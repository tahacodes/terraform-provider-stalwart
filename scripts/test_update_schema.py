import base64
import gzip
import hashlib
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import update_schema as update


class ReleaseTests(unittest.TestCase):
    def test_numeric_version_order_and_stable_tags(self):
        self.assertGreater(update.version("v1.10.0"), update.version("v1.9.9"))
        for bad in ("v1.3.2-rc.1", "latest", "v2.0", "v1.2.3/../other", "v1.2.3\ntag=v9"):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                update.version(bad)

    def test_release_selection_stays_on_the_current_major(self):
        tags = "v2.0.1\nv1.9.9\nv1.10.0\nv1.11.0-rc.2\nv0.16.28\nv1.2.4\nnightly"
        with patch.object(update, "github", return_value=tags):
            self.assertEqual(update.latest_release("v1.3.1"), "v1.10.0")
            with self.assertRaisesRegex(ValueError, "No stable"):
                update.latest_release("v3.0.0")

    def test_prepare_protects_the_release_table(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "schema").mkdir()
            (root / "schema/version").write_text("v1.3.1\n")
            raw = b'{"enums": {}}'
            (root / "schema/v1.3.1.json").write_bytes(raw)
            (root / "README.md").write_text("Published provider v1.0.0\n")
            provider = {"resource_schemas": {}, "data_source_schemas": {}}
            cwd = Path.cwd()
            try:
                os.chdir(root)
                with patch.object(update, "download", return_value=raw) as download, \
                     patch.object(update, "provider_schema", return_value=provider), \
                     patch.object(update.subprocess, "run"):
                    with self.assertRaisesRegex(ValueError, "same Stalwart major"):
                        update.prepare("v2.0.0", root / "report")
                    download.assert_not_called()
                    update.prepare("v1.3.2", root / "report")
                    self.assertEqual(update.VERSION_FILE.read_text(), "v1.3.2\n")
                    self.assertEqual((root / "README.md").read_text(), "Published provider v1.0.0\n")
            finally:
                os.chdir(cwd)

    def test_duplicate_and_preview(self):
        with tempfile.TemporaryDirectory() as tmp:
            output = Path(tmp, "output")
            output.touch()
            current = Path(tmp, "version")
            current.write_text("v1.2.3\n")
            with patch.object(update, "VERSION_FILE", current), \
                 patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                 patch.object(update, "github") as gh:
                for tag in ("v1.2.2", "v1.2.3"):
                    gh.side_effect = [tag]
                    update.check(False)
                gh.side_effect = ["v1.3.1", "5"]  # Existing bot PR, even if closed.
                update.check(False)
                gh.side_effect = ["v1.3.1", "", "6", "Makefile\nschema/v1.3.1.json"]
                update.check(False)
                self.assertEqual(output.read_text(), "")
                gh.side_effect = ["v1.3.1"]
                update.check(True)
                gh.side_effect = ["v1.3.2", "", "6", "schema/v1.3.1.json"]
                update.check(False)
                self.assertEqual(output.read_text(), "tag=v1.3.1\ntag=v1.3.2\n")

    def test_snapshot_integrity_and_structure(self):
        def checksum(data):
            return base64.urlsafe_b64encode(hashlib.sha256(data).digest()).rstrip(b"=")

        raw = json.dumps({key: {"x": 1} for key in ("objects", "fields", "schemas", "enums")}).encode()
        archive = gzip.compress(raw)
        self.assertEqual(update.decode_schema(archive, checksum(archive)), raw)
        with self.assertRaisesRegex(ValueError, "checksum"):
            update.decode_schema(archive, checksum(raw))
        empty = gzip.compress(b"{}")
        with self.assertRaisesRegex(ValueError, "section"):
            update.decode_schema(empty, checksum(empty))


class ComparisonTests(unittest.TestCase):
    def test_nested_changes_and_renames(self):
        def schema(fields):
            return {"nested_type": {"nesting_mode": "list", "attributes": fields}}

        field = {"type": "bool", "description": "Enable this alias", "optional": True}
        before = {"aliases": schema({
            "enabled": field,
            "port": {"type": "string"},
            "name": {"type": "string", "optional": True},
        })}
        after = {"aliases": schema({
            "enable": field,
            "port": {"type": "number", "required": True},
            "name": {"type": "string", "computed": True},
        })}
        report = list(update.attributes("user", before, after))
        self.assertIn("Removed `user.aliases.enabled` (possible rename to `enable`)", report)
        self.assertIn("Changed `user.aliases.port` from `string` to `number`", report)
        self.assertIn("Now required `user.aliases.port`", report)
        self.assertIn("Now read-only `user.aliases.name`", report)
        self.assertEqual(list(update.attributes("user", after, after)), [])

    def test_resource_data_source_and_enum_removals(self):
        before = {"resource_schemas": {"old": {}}, "data_source_schemas": {"old": {}}}
        after = {"resource_schemas": {}, "data_source_schemas": {}}
        report = list(update.changes(before, after, {"Locale": [{"name": "en_US"}]}, {}))
        self.assertEqual(report, ["Removed `old`", "Removed `data.old`",
                                  "Removed from server enum `Locale` `en_US`"])


if __name__ == "__main__":
    unittest.main()
