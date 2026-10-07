# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: gpt-6.1-sol
# Date: 2026-10-06
# Task / Issue: #6
# Objective: Format the live HUD badge with the decoded stream resolution.
def format_status_badge(is_connected, height=0, message=""):
    """Format the connection badge using the actual decoded video height."""
    if is_connected:
        return f"● LIVE {height}P" if height > 0 else "● LIVE"
    return f"● {message.upper()}" if message else "● DISCONNECTED"
