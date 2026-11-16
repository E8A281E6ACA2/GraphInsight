"""Regression: an unrelated active KB cannot make dedicated-KB preflight pass."""
import contextlib
import io
import os
import sys
import unittest
from unittest.mock import patch

import check_e2e_preflight as preflight


class DedicatedKBPreflight(unittest.TestCase):
    def run_case(self, kb, items, expected, reason):
        output = io.StringIO()
        with patch.dict(os.environ, {"ADMIN_TOKEN": "fixture", "E2E_KB_ID": kb}, clear=True), \
                patch.object(sys, "argv", ["preflight"]), \
                patch.object(preflight, "_request", return_value=(200, {"code": 200, "data": {"items": items}})) as request, \
                contextlib.redirect_stdout(output):
            self.assertEqual(preflight.main(), expected)
            self.assertIn(reason, output.getvalue())
            if not kb:
                request.assert_not_called()

    def test_missing_id_fails_before_network(self):
        self.run_case("", [], 1, "dedicated_kb_required")

    def test_empty_catalog_fails(self):
        self.run_case("dedicated", [], 1, "dedicated_kb_not_visible_or_inactive")

    def test_unrelated_active_kb_fails(self):
        self.run_case("dedicated", [{"kb_id": "unrelated", "status": "active"}], 1, "dedicated_kb_not_visible_or_inactive")

    def test_archived_dedicated_kb_fails(self):
        self.run_case("dedicated", [{"kb_id": "dedicated", "status": "archived"}, {"kb_id": "other", "status": "active"}], 1, "dedicated_kb_not_visible_or_inactive")

    def test_matching_active_kb_passes(self):
        self.run_case("dedicated", [{"kb_id": "other", "status": "active"}, {"kb_id": "dedicated", "status": "active"}], 0, "PREFLIGHT_OK")


if __name__ == "__main__":
    unittest.main(verbosity=2)
