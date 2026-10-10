"""
Tests for the ZERAXIS → Discord Live Run Card relay.

Run:
    cd integrations/discord
    .venv/bin/pytest test_relay.py -v

All tests are fully offline — no real Discord or Postgres connections.
"""

from __future__ import annotations

import datetime
import json
import os
import sys
import tempfile
import types
import unittest
from unittest.mock import MagicMock, patch

os.environ.setdefault("DISCORD_WEBHOOK_URL", "")

from relay import (
    COLOR_RUNNING, COLOR_COMPLETE, COLOR_FAILED, COLOR_INCOMPLETE,
    Outbox, DiscordCard, RunState, MilestoneParser,
    build_running_card, build_final_card,
    _wrap_embed, _lifecycle_block, _stage_line, _utcnow,
    STAGES,
)


# ── Helpers ──────────────────────────────────────────────────────────────────

def _fresh(url="https://discord.test/webhook"):
    fd, path = tempfile.mkstemp(suffix=".db")
    os.close(fd)
    outbox = Outbox(path)
    card = DiscordCard(url, outbox, "run-test-1")
    return card, outbox, path


def _state(run_id="run-test-1"):
    return RunState(run_id, datetime.datetime.utcnow())


def _ok(status=200, body=None):
    r = MagicMock()
    r.status_code = status
    r.json.return_value = body or {"id": "111222333444555666"}
    r.text = json.dumps(body or {"id": "111222333444555666"})
    r.headers = {}
    return r


def _err(status, headers=None):
    r = MagicMock()
    r.status_code = status
    r.json.return_value = {}
    r.text = ""
    r.headers = headers or {}
    return r


def _inject_pg(fetchone_values):
    """
    Inject a fake psycopg2 module into sys.modules with sequenced fetchone results.
    Returns a cleanup() function that restores the original state.
    """
    mock_cur = MagicMock()
    mock_cur.fetchone.side_effect = list(fetchone_values)
    mock_conn = MagicMock()
    mock_conn.cursor.return_value = mock_cur
    fake_pg = types.ModuleType("psycopg2")
    fake_pg.connect = MagicMock(return_value=mock_conn)
    orig = sys.modules.get("psycopg2")
    sys.modules["psycopg2"] = fake_pg

    def cleanup():
        if orig is None:
            sys.modules.pop("psycopg2", None)
        else:
            sys.modules["psycopg2"] = orig
    return cleanup


# ── 1. Initial run-card creation ──────────────────────────────────────────────

class TestRunCardCreate(unittest.TestCase):

    def setUp(self):
        self.card, self.outbox, self.db = _fresh()

    def tearDown(self):
        os.unlink(self.db)

    @patch("relay.requests.request")
    def test_create_uses_wait_true(self, mock_req):
        mock_req.return_value = _ok(200, {"id": "9876543210"})
        ok = self.card.create(build_running_card(_state()))
        self.assertTrue(ok)
        self.assertIn("?wait=true", mock_req.call_args[0][1])
        self.assertEqual(mock_req.call_args[0][0], "POST")

    @patch("relay.requests.request")
    def test_message_id_captured_from_response(self, mock_req):
        mock_req.return_value = _ok(200, {"id": "MSGID123"})
        self.card.create(build_running_card(_state()))
        self.assertEqual(self.card.message_id, "MSGID123")

    @patch("relay.requests.request")
    def test_message_id_persisted_to_outbox(self, mock_req):
        mock_req.return_value = _ok(200, {"id": "PERSISTED"})
        self.card.create(build_running_card(_state()))
        self.assertEqual(self.outbox.get_message_id("run-test-1"), "PERSISTED")

    @patch("relay.requests.request")
    def test_no_duplicate_create_if_message_exists(self, mock_req):
        mock_req.return_value = _ok(200, {"id": "FIRST"})
        self.card.create(build_running_card(_state()))
        mock_req.return_value = _ok(200, {"id": "FIRST"})
        self.card.create(build_running_card(_state()))
        methods = [c[0][0] for c in mock_req.call_args_list]
        self.assertEqual(methods.count("POST"), 1)
        self.assertIn("PATCH", methods)

    def test_no_url_returns_false(self):
        fd, db = tempfile.mkstemp(suffix=".db")
        os.close(fd)
        card = DiscordCard("", Outbox(db), "run-x")
        ok = card.create(build_running_card(_state("run-x")))
        self.assertFalse(ok)
        os.unlink(db)

    @patch("relay.requests.request")
    def test_missing_id_in_response_handled(self, mock_req):
        mock_req.return_value = _ok(200, {"not_id": "oops"})
        ok = self.card.create(build_running_card(_state()))
        self.assertFalse(ok)
        self.assertIsNone(self.card.message_id)


# ── 2. Message editing ────────────────────────────────────────────────────────

class TestRunCardEdit(unittest.TestCase):

    def setUp(self):
        self.card, self.outbox, self.db = _fresh()

    def tearDown(self):
        os.unlink(self.db)

    @patch("relay.requests.request")
    def test_edit_uses_patch_with_message_id(self, mock_req):
        mock_req.return_value = _ok(200, {"id": "EDITME"})
        self.card.create(build_running_card(_state()))
        mock_req.reset_mock()
        mock_req.return_value = _ok(200, {"id": "EDITME"})
        state = _state()
        state.record_detection("rule-sensitive-file-write", "payment-demo-v17")
        self.card.edit(build_running_card(state))
        method, url = mock_req.call_args[0][0], mock_req.call_args[0][1]
        self.assertEqual(method, "PATCH")
        self.assertIn("EDITME", url)
        self.assertIn("/messages/", url)

    @patch("relay.requests.request")
    def test_edit_without_message_id_falls_back_to_create(self, mock_req):
        mock_req.return_value = _ok(200, {"id": "FALLBACK"})
        self.card.edit(build_running_card(_state()))
        self.assertEqual(mock_req.call_args[0][0], "POST")

    @patch("relay.requests.request")
    def test_edit_failure_logs_error_not_raised(self, mock_req):
        mock_req.return_value = _ok(200, {"id": "X1"})
        self.card.create(build_running_card(_state()))
        mock_req.return_value = _err(500)
        ok = self.card.edit(build_running_card(_state()))
        self.assertFalse(ok)

    @patch("relay.requests.request")
    def test_edit_confirmed_only_after_success(self, mock_req):
        mock_req.return_value = _ok(200, {"id": "C1"})
        self.card.create(build_running_card(_state()))
        mock_req.return_value = _ok(200, {})
        ok = self.card.edit(build_running_card(_state()))
        self.assertTrue(ok)


# ── 3. Pending stage display ──────────────────────────────────────────────────

class TestPendingStages(unittest.TestCase):

    def test_all_stages_pending_initially(self):
        state = _state()
        block = _lifecycle_block(state)
        self.assertIn("○", block)

    def test_pending_stage_shows_pending_text(self):
        state = _state()
        line = _stage_line(state, "detection")
        self.assertIn("pending", line)
        self.assertIn("○", line)

    def test_recorded_stage_shows_tick(self):
        state = _state()
        state.record_detection("rule-x", "asset-y")
        line = _stage_line(state, "detection")
        self.assertIn("✓", line)
        self.assertNotIn("pending", line)


# ── 4. Final card generation ──────────────────────────────────────────────────

class TestFinalCard(unittest.TestCase):

    def _complete_state(self):
        s = _state()
        s.record_detection("rule-sensitive-file-write", "payment-demo-v17")
        s.record_incident("inc-uuid", "CRITICAL", "100")
        s.record_recommendation("QUARANTINE_ASSET")
        s.record_authorization()
        s.record_execution("exec-uuid")
        s.record_verification("VERIFIED")
        s.end_utc = datetime.datetime.utcnow()
        s.exit_code = 0
        return s

    def test_complete_status_when_all_stages_verified(self):
        s = self._complete_state()
        self.assertEqual(s.final_status(), "COMPLETE")

    def test_complete_color_is_green(self):
        s = self._complete_state()
        embed = build_final_card(s)
        self.assertEqual(embed["color"], COLOR_COMPLETE)

    def test_verification_failed_status(self):
        s = _state()
        s.record_detection("r", "a")
        s.record_incident("i", "HIGH", "80")
        s.record_recommendation("Q")
        s.record_authorization()
        s.record_execution("e")
        s.record_verification("FAILED")
        s.exit_code = 1
        self.assertEqual(s.final_status(), "VERIFICATION FAILED")

    def test_verification_failed_color_is_red(self):
        s = _state()
        s.record_verification("FAILED")
        s.exit_code = 1
        embed = build_final_card(s)
        self.assertEqual(embed["color"], COLOR_FAILED)

    def test_incomplete_when_stages_missing(self):
        s = _state()
        s.record_detection("r", "a")
        s.exit_code = 0
        self.assertEqual(s.final_status(), "INCOMPLETE")

    def test_lifecycle_progress_count(self):
        s = _state()
        s.record_detection("r", "a")
        s.record_incident("i", "CRITICAL", "100")
        self.assertEqual(s.stages_recorded(), 2)

    def test_exit_code_shown_separately(self):
        s = self._complete_state()
        embed = build_final_card(s)
        fields = {f["name"]: f["value"] for f in embed["fields"]}
        self.assertIn("Script Exit Code", fields)
        self.assertEqual(fields["Script Exit Code"], "0")

    def test_recovery_always_not_measured(self):
        s = self._complete_state()
        embed = build_final_card(s)
        fields = {f["name"]: f["value"] for f in embed["fields"]}
        self.assertIn("Recovery", fields)
        self.assertEqual(fields["Recovery"], "NOT MEASURED")

    def test_title_does_not_say_passed_on_exit_zero(self):
        s = _state()
        s.exit_code = 0
        s.end_utc = datetime.datetime.utcnow()
        embed = build_final_card(s)
        self.assertNotIn("PASSED", embed["title"])

    def test_evidence_includes_all_ids(self):
        s = self._complete_state()
        s.incident_id = "abc-123"
        s.execution_id = "def-456"
        s.recommendation_id = "rec-789"
        s.authorization_id = "auth-000"
        embed = build_final_card(s)
        fields = {f["name"]: f["value"] for f in embed["fields"]}
        self.assertIn("Evidence", fields)
        ev = fields["Evidence"]
        self.assertIn("abc-123", ev)
        self.assertIn("def-456", ev)
        self.assertIn("rec-789", ev)
        self.assertIn("auth-000", ev)

    def test_authorization_id_in_stage_line(self):
        s = _state()
        s.record_authorization()
        s.authorization_id = "auth-short-id"
        s.approver = "admin"
        line = _stage_line(s, "authorization")
        self.assertIn("APPROVED", line)
        self.assertIn("auth-sho", line)  # _short() gives first 8 chars
        self.assertIn("admin", line)

    def test_recommendation_id_in_stage_line(self):
        s = _state()
        s.record_recommendation("QUARANTINE_ASSET")
        s.recommendation_id = "rec-uuid-full"
        line = _stage_line(s, "recommendation")
        self.assertIn("QUARANTINE_ASSET", line)
        self.assertIn("rec-uuid", line)  # first 8 chars


# ── 5. Stage failures ─────────────────────────────────────────────────────────

class TestStageFailures(unittest.TestCase):

    def test_failed_verification_shows_cross(self):
        state = _state()
        state.record_verification("FAILED")
        line = _stage_line(state, "verification")
        self.assertIn("✕", line)
        self.assertIn("FAILED", line)

    def test_verified_shows_tick(self):
        state = _state()
        state.record_verification("VERIFIED")
        line = _stage_line(state, "verification")
        self.assertIn("✓", line)


# ── 6. DB metrics — full FK chain ─────────────────────────────────────────────

class TestDBQueryIsolation(unittest.TestCase):

    def test_no_dsn_leaves_unavailable(self):
        state = _state()
        with patch.dict(os.environ, {}, clear=False):
            os.environ.pop("ZERAXIS_PG_DSN", None)
            from relay import _query_db
            _query_db(state)
        self.assertEqual(state.db_findings, "UNAVAILABLE")
        self.assertEqual(state.db_incidents, "UNAVAILABLE")

    def test_db_exception_leaves_unavailable(self):
        state = _state()
        state.incident_id = "some-id"
        with patch.dict(os.environ, {"ZERAXIS_PG_DSN": "postgresql://bad/db"}):
            from relay import _query_db
            _query_db(state)
        self.assertEqual(state.db_findings, "UNAVAILABLE")

    def test_zero_rows_returns_zero_not_unavailable(self):
        """Successful queries returning 0 rows must produce '0', not 'UNAVAILABLE'."""
        state = _state()
        state.incident_id = "inc-zero"
        # fetchone order: findings, incidents, rec SELECT (None=no row), rec count
        cleanup = _inject_pg([(0,), (0,), None, (0,)])
        try:
            with patch.dict(os.environ, {"ZERAXIS_PG_DSN": "postgresql://x/y"}):
                from relay import _query_db
                _query_db(state)
        finally:
            cleanup()
        self.assertEqual(state.db_findings, "0")
        self.assertEqual(state.db_incidents, "0")
        self.assertEqual(state.db_recommendations, "0")

    def test_recommendation_id_captured_from_db(self):
        state = _state()
        state.incident_id = "inc-rec"
        # findings, incidents, rec SELECT, rec count, auth SELECT, auth count, verified, failed
        cleanup = _inject_pg([
            (2,), (1,), ("rec-uuid-1234",), (1,),
            ("auth-exec-uuid", "admin"), (1,), (1,), (0,),
        ])
        try:
            with patch.dict(os.environ, {"ZERAXIS_PG_DSN": "postgresql://x/y"}):
                from relay import _query_db
                _query_db(state)
        finally:
            cleanup()
        self.assertEqual(state.recommendation_id, "rec-uuid-1234")

    def test_authorization_id_and_approver_captured(self):
        state = _state()
        state.incident_id = "inc-auth"
        cleanup = _inject_pg([
            (1,), (1,), ("rec-uuid-abc",), (1,),
            ("exec-auth-uuid", "admin"), (1,), (1,), (0,),
        ])
        try:
            with patch.dict(os.environ, {"ZERAXIS_PG_DSN": "postgresql://x/y"}):
                from relay import _query_db
                _query_db(state)
        finally:
            cleanup()
        self.assertEqual(state.authorization_id, "exec-auth-uuid")
        self.assertEqual(state.approver, "admin")

    def test_all_counts_populated(self):
        state = _state()
        state.incident_id = "inc-all"
        cleanup = _inject_pg([
            (3,), (1,), ("rec-uuid-xyz",), (1,),
            ("exec-auth-xyz", "admin"), (1,), (1,), (0,),
        ])
        try:
            with patch.dict(os.environ, {"ZERAXIS_PG_DSN": "postgresql://x/y"}):
                from relay import _query_db
                _query_db(state)
        finally:
            cleanup()
        self.assertEqual(state.db_findings, "3")
        self.assertEqual(state.db_incidents, "1")
        self.assertEqual(state.db_recommendations, "1")
        self.assertEqual(state.db_executions, "1")
        self.assertEqual(state.db_verifications, "1")
        self.assertEqual(state.db_failed_verifications, "0")

    def test_verification_failure_counted_separately(self):
        state = _state()
        state.incident_id = "inc-fail"
        cleanup = _inject_pg([
            (1,), (1,), ("rec-f",), (1,),
            ("exec-f", "admin"), (1,), (0,), (1,),
        ])
        try:
            with patch.dict(os.environ, {"ZERAXIS_PG_DSN": "postgresql://x/y"}):
                from relay import _query_db
                _query_db(state)
        finally:
            cleanup()
        self.assertEqual(state.db_verifications, "0")
        self.assertEqual(state.db_failed_verifications, "1")


# ── 7. Run isolation ──────────────────────────────────────────────────────────

class TestRunIsolation(unittest.TestCase):

    def setUp(self):
        fd, self.db = tempfile.mkstemp(suffix=".db")
        os.close(fd)
        self.outbox = Outbox(self.db)

    def tearDown(self):
        os.unlink(self.db)

    @patch("relay.requests.request")
    def test_two_runs_have_separate_message_ids(self, mock_req):
        mock_req.side_effect = [
            _ok(200, {"id": "MSG-A"}),
            _ok(200, {"id": "MSG-B"}),
        ]
        card_a = DiscordCard("https://wh.test/x", self.outbox, "run-a")
        card_b = DiscordCard("https://wh.test/x", self.outbox, "run-b")
        card_a.create(build_running_card(_state("run-a")))
        card_b.create(build_running_card(_state("run-b")))
        self.assertEqual(self.outbox.get_message_id("run-a"), "MSG-A")
        self.assertEqual(self.outbox.get_message_id("run-b"), "MSG-B")

    @patch("relay.requests.request")
    def test_restart_recovers_message_id_from_outbox(self, mock_req):
        self.outbox.save_message_id("run-recover", "RECOVERED-ID")
        card = DiscordCard("https://wh.test/x", self.outbox, "run-recover")
        self.assertEqual(card.message_id, "RECOVERED-ID")
        mock_req.return_value = _ok(200, {})
        card.edit(build_running_card(_state("run-recover")))
        self.assertEqual(mock_req.call_args[0][0], "PATCH")


# ── 8. Rate limit ─────────────────────────────────────────────────────────────

class TestRateLimit(unittest.TestCase):

    def setUp(self):
        self.card, self.outbox, self.db = _fresh()

    def tearDown(self):
        os.unlink(self.db)

    @patch("relay.time.sleep", return_value=None)
    @patch("relay.requests.request")
    def test_429_waits_retry_after_then_succeeds(self, mock_req, _sleep):
        rate = _err(429, {"Retry-After": "0.01"})
        mock_req.side_effect = [
            _ok(200, {"id": "A"}),
            rate,
            _ok(200, {}),
        ]
        self.card.create(build_running_card(_state()))
        ok = self.card.edit(build_running_card(_state()))
        self.assertTrue(ok)
        self.assertEqual(mock_req.call_count, 3)


# ── 9. Network retry ─────────────────────────────────────────────────────────

class TestNetworkRetry(unittest.TestCase):

    def setUp(self):
        self.card, self.outbox, self.db = _fresh()

    def tearDown(self):
        os.unlink(self.db)

    @patch("relay.time.sleep", return_value=None)
    @patch("relay.requests.request")
    def test_timeout_retries_up_to_max(self, mock_req, _sleep):
        import requests as req
        mock_req.return_value = _ok(200, {"id": "T1"})
        self.card.create(build_running_card(_state()))
        mock_req.side_effect = req.exceptions.Timeout
        ok = self.card.edit(build_running_card(_state()))
        self.assertFalse(ok)

    @patch("relay.time.sleep", return_value=None)
    @patch("relay.requests.request")
    def test_5xx_retries_then_succeeds(self, mock_req, _sleep):
        mock_req.side_effect = [
            _ok(200, {"id": "R1"}),
            _err(503),
            _err(503),
            _ok(200, {}),
        ]
        self.card.create(build_running_card(_state()))
        ok = self.card.edit(build_running_card(_state()))
        self.assertTrue(ok)


# ── 10. Invalid webhook ───────────────────────────────────────────────────────

class TestInvalidWebhook(unittest.TestCase):

    def setUp(self):
        self.card, self.outbox, self.db = _fresh()

    def tearDown(self):
        os.unlink(self.db)

    @patch("relay.requests.request")
    def test_401_not_retried(self, mock_req):
        mock_req.return_value = _err(401)
        ok = self.card.create(build_running_card(_state()))
        self.assertFalse(ok)
        self.assertEqual(mock_req.call_count, 1)

    @patch("relay.requests.request")
    def test_404_not_retried(self, mock_req):
        mock_req.return_value = _err(404)
        ok = self.card.create(build_running_card(_state()))
        self.assertFalse(ok)
        self.assertEqual(mock_req.call_count, 1)


# ── 11. No duplicate cards ────────────────────────────────────────────────────

class TestNoDuplicateCards(unittest.TestCase):

    def setUp(self):
        self.card, self.outbox, self.db = _fresh()

    def tearDown(self):
        os.unlink(self.db)

    @patch("relay.requests.request")
    def test_create_called_twice_posts_only_once(self, mock_req):
        mock_req.side_effect = [_ok(200, {"id": "ONCE"}), _ok(200, {})]
        self.card.create(build_running_card(_state()))
        self.card.create(build_running_card(_state()))
        posts = [c for c in mock_req.call_args_list if c[0][0] == "POST"]
        self.assertEqual(len(posts), 1)


# ── 12. Embed size ────────────────────────────────────────────────────────────

class TestEmbedSize(unittest.TestCase):

    def _complete_state(self):
        s = _state()
        s.record_detection("rule-sensitive-file-write", "payment-demo-v17")
        s.record_incident("b99d1f59-9ef6-44bc-9da8-212d1da8c13d", "CRITICAL", "100")
        s.record_recommendation("QUARANTINE_ASSET")
        s.record_authorization()
        s.record_execution("bf3f7020-73f2-4d49-a85e-e4d99449ba75")
        s.record_verification("VERIFIED")
        s.incident_id = "b99d1f59-9ef6-44bc-9da8-212d1da8c13d"
        s.execution_id = "bf3f7020-73f2-4d49-a85e-e4d99449ba75"
        s.recommendation_id = "93511867-a35b-460f-9be3-8ba758295146"
        s.authorization_id = "auth-exec-id-0001"
        s.approver = "admin"
        s.end_utc = datetime.datetime.utcnow()
        s.exit_code = 0
        return s

    def _check(self, embed):
        self.assertLessEqual(len(embed.get("title", "")), 256)
        total = len(embed.get("title", "")) + len(embed.get("description", ""))
        for f in embed.get("fields", []):
            self.assertLessEqual(len(f["name"]), 256, f"Field name too long: {f['name']}")
            self.assertLessEqual(len(f["value"]), 1024, f"Field value too long: {f['name']}")
            total += len(f["name"]) + len(f["value"])
        self.assertLessEqual(total, 6000)

    def test_final_embed_within_discord_limits(self):
        self._check(build_final_card(self._complete_state()))

    def test_running_embed_within_discord_limits(self):
        self._check(build_running_card(self._complete_state()))


# ── 13. Exit code preserved ───────────────────────────────────────────────────

class TestExitCode(unittest.TestCase):

    @patch("relay.requests.request")
    def test_exit_code_preserved_on_demo_failure(self, mock_req):
        mock_req.return_value = _ok(200, {"id": "EX1"})
        fd, log_path = tempfile.mkstemp(suffix=".log")
        os.close(fd)
        fd2, db_path = tempfile.mkstemp(suffix=".db")
        os.close(fd2)
        try:
            import relay as relay_mod
            orig = relay_mod.OUTBOX_FILE
            relay_mod.OUTBOX_FILE = db_path
            code = relay_mod.run(["bash", "-c", "exit 42"], log_path)
            self.assertEqual(code, 42)
            relay_mod.OUTBOX_FILE = orig
        finally:
            os.unlink(log_path)
            os.unlink(db_path)


# ── 14. MilestoneParser — full happy path ────────────────────────────────────

class TestMilestoneParser(unittest.TestCase):

    def _make(self):
        state = _state()
        card = MagicMock()
        card.edit = MagicMock(return_value=True)
        parser = MilestoneParser(state, card)
        return state, card, parser

    DEMO_OUTPUT = [
        "\033[31m[02] ⚠ SUSPICIOUS BEHAVIOR DETECTED\033[0m",
        "     Rule: rule-sensitive-file-write",
        "     Asset: payment-demo-v17",
        "\033[33m[03] 🔗 BEHAVIOR CORRELATED\033[0m",
        "     Evidence: Multiple critical system file modifications",
        "\033[35m[04] 🚨 INCIDENT CREATED\033[0m",
        "     Incident: b99d1f59-9ef6-44bc-9da8-212d1da8c13d",
        "     Risk: CRITICAL",
        "     Confidence: 100",
        "\033[34m[05] 🛡 RESPONSE RECOMMENDED\033[0m",
        "     Action: QUARANTINE_ASSET",
        "\033[32m[06] 👤 HUMAN AUTHORIZATION\033[0m",
        "     Status: APPROVED",
        "     Target validation: PASSED",
        "\033[36m[07] ⚙ RESPONSE EXECUTED\033[0m",
        "     Execution: bf3f7020-73f2-4d49-a85e-e4d99449ba75",
        "\033[35m[08] 🔍 POST-EXECUTION VERIFICATION\033[0m",
        "     Postcondition: CONFIRMED",
        "\033[32m[09] ✅ INCIDENT RESOLVED\033[0m",
    ]

    def test_all_six_stages_recorded(self):
        state, card, parser = self._make()
        for line in self.DEMO_OUTPUT:
            parser.feed(line)
        self.assertEqual(state.stages_recorded(), 6)

    def test_incident_id_captured(self):
        state, card, parser = self._make()
        for line in self.DEMO_OUTPUT:
            parser.feed(line)
        self.assertEqual(state.incident_id, "b99d1f59-9ef6-44bc-9da8-212d1da8c13d")

    def test_execution_id_captured(self):
        state, card, parser = self._make()
        for line in self.DEMO_OUTPUT:
            parser.feed(line)
        self.assertEqual(state.execution_id, "bf3f7020-73f2-4d49-a85e-e4d99449ba75")

    def test_card_edited_at_each_stage(self):
        state, card, parser = self._make()
        for line in self.DEMO_OUTPUT:
            parser.feed(line)
        self.assertGreaterEqual(card.edit.call_count, 6)

    def test_ansi_stripped_no_crash(self):
        state, card, parser = self._make()
        parser.feed("\033[31m[02] ⚠ SUSPICIOUS BEHAVIOR DETECTED\033[0m")
        parser.feed("     Rule: rule-test")
        parser.feed("     Asset: demo-asset")

    def test_irrelevant_line_no_edit(self):
        state, card, parser = self._make()
        parser.feed("Some random log output with no keywords")
        card.edit.assert_not_called()

    def test_final_status_complete_after_happy_path(self):
        state, card, parser = self._make()
        for line in self.DEMO_OUTPUT:
            parser.feed(line)
        state.exit_code = 0
        state.end_utc = datetime.datetime.utcnow()
        self.assertEqual(state.final_status(), "COMPLETE")

    def test_running_status_before_exit(self):
        state, _, _ = self._make()
        self.assertEqual(state.final_status(), "RUNNING")

    def test_recovery_not_measured_in_running_card(self):
        state, _, _ = self._make()
        embed = build_running_card(state)
        fields = {f["name"]: f["value"] for f in embed["fields"]}
        self.assertIn("Recovery", fields)
        self.assertEqual(fields["Recovery"], "NOT MEASURED")

    def test_no_fabricated_values(self):
        """A fresh state must not contain any invented IDs."""
        state = _state()
        self.assertEqual(state.recommendation_id, "")
        self.assertEqual(state.authorization_id, "")
        self.assertEqual(state.approver, "")
        self.assertEqual(state.db_findings, "UNAVAILABLE")


# ── 15. Smoke test (real webhook + DB, opt-in) ────────────────────────────────

class TestSmoke(unittest.TestCase):

    @unittest.skipUnless(
        os.environ.get("DISCORD_WEBHOOK_URL") and os.environ.get("ZERAXIS_RUN_SMOKE_TEST") == "1",
        "Set DISCORD_WEBHOOK_URL and ZERAXIS_RUN_SMOKE_TEST=1 to run",
    )
    def test_smoke_create_and_edit(self):
        fd, db_path = tempfile.mkstemp(suffix=".db")
        os.close(fd)
        outbox = Outbox(db_path)
        url = os.environ["DISCORD_WEBHOOK_URL"]
        card = DiscordCard(url, outbox, "smoke-run")
        state = RunState("smoke-run", datetime.datetime.utcnow())

        ok = card.create(build_running_card(state))
        self.assertTrue(ok, "Create failed")
        self.assertIsNotNone(card.message_id)

        state.record_detection("rule-test", "test-asset")
        ok2 = card.edit(build_running_card(state))
        self.assertTrue(ok2, "Edit failed")

        state.end_utc = datetime.datetime.utcnow()
        state.exit_code = 0
        ok3 = card.edit(build_final_card(state))
        self.assertTrue(ok3, "Final edit failed")
        os.unlink(db_path)


if __name__ == "__main__":
    unittest.main(verbosity=2)
