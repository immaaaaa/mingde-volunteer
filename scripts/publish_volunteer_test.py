"""Release failures must stop before any remote mutation."""

import importlib.util
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
import urllib.request

spec = importlib.util.spec_from_file_location("publish_volunteer", Path(__file__).with_name("publish-volunteer.py"))
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)


class PublishTests(unittest.TestCase):
    def test_changed_asset_stops_before_github_or_push(self):
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory)
            (output / "BUILD.json").write_text(json.dumps({
                "version": "26.12.6", "commit": "candidate", "assets": {"program.zip": "invalid"},
            }))
            (output / "program.zip").write_bytes(b"changed content")
            with patch.object(release, "GitHub") as github, patch.object(release, "run") as run:
                with self.assertRaisesRegex(RuntimeError, "Prepared asset changed"):
                    release.publish("26.12.6", "candidate", output)
                github.assert_not_called()
                run.assert_not_called()

    def test_other_commit_stops_before_github_or_push(self):
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory)
            (output / "BUILD.json").write_text(json.dumps({"version": "26.12.6", "commit": "old"}))
            with patch.object(release, "GitHub") as github, patch.object(release, "run") as run:
                with self.assertRaisesRegex(RuntimeError, "does not match"):
                    release.publish("26.12.6", "new", output)
                github.assert_not_called()
                run.assert_not_called()

    def test_external_redirect_does_not_forward_credential(self):
        request = urllib.request.Request("https://api.github.com/asset", headers={"Authorization": "Bearer test"})
        redirected = release.PublicRedirect().redirect_request(
            request, None, 302, "Found", {}, "https://release-assets.githubusercontent.com/file",
        )
        self.assertIsNone(redirected.get_header("Authorization"))

    def test_same_host_redirect_retains_credential(self):
        request = urllib.request.Request("https://api.github.com/asset", headers={"Authorization": "Bearer test"})
        redirected = release.PublicRedirect().redirect_request(
            request, None, 302, "Found", {}, "https://api.github.com/next",
        )
        self.assertEqual(redirected.get_header("Authorization"), "Bearer test")


if __name__ == "__main__":
    unittest.main()
