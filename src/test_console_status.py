import unittest

from src.console_status import format_status_badge


# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: gpt-6.1-sol
# Date: 2026-10-06
# Task / Issue: #6
# Objective: Keep the live HUD resolution label tied to decoded video dimensions.
class ConsoleStatusTests(unittest.TestCase):
    def test_live_badge_shows_actual_height(self):
        self.assertEqual(format_status_badge(True, 1080), "● LIVE 1080P")

    def test_live_badge_omits_unknown_height(self):
        self.assertEqual(format_status_badge(True, 0), "● LIVE")

    def test_disconnected_badge_uses_connection_message(self):
        self.assertEqual(format_status_badge(False, 1080, "Connecting to stream..."), "● CONNECTING TO STREAM...")


if __name__ == "__main__":
    unittest.main()
