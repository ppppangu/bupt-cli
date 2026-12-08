#!/usr/bin/env python3
"""Refresh the complete CLI index at the end of the GitBook command reference."""
import argparse
import json
from pathlib import Path
import subprocess

ROOT = Path(__file__).resolve().parents[1]
REFERENCE = ROOT / "docs/guide/reference/commands.md"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bupt", default=str(ROOT / "build/bupt"), help="bupt binary to query")
    args = parser.parse_args()
    help_json = subprocess.check_output([args.bupt, "help", "--all", "--json"], text=True)
    commands = json.loads(help_json)["commands"]
    if not commands or not all(isinstance(c, str) and c.startswith("bupt ") for c in commands):
        raise SystemExit("Expected a nonempty command index from bupt help --all --json")

    original = REFERENCE.read_text(encoding="utf-8")
    heading = "<summary>展开此版本的全部命令路径</summary>"
    prefix, found, details = original.partition(heading)
    if not found or details.count("```text\n") != 1:
        raise SystemExit("Expected one generated text block below the command index heading")
    before, opening, block = details.partition("```text\n")
    _, closing, after = block.partition("```")
    if not closing:
        raise SystemExit("Missing closing fence in command index")
    updated = prefix + heading + before + opening + "\n".join(commands) + "\n" + closing + after
    if updated != original:
        REFERENCE.write_text(updated, encoding="utf-8")


if __name__ == "__main__":
    main()
