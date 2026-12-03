#!/usr/bin/env python3
"""Materialize one ordinary-task fixture in a new, disposable directory."""
import argparse
import json
from pathlib import Path


def main():
    fixtures = json.loads(Path(__file__).with_name("fixtures.json").read_text(encoding="utf-8"))
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("case", choices=sorted(fixtures))
    parser.add_argument("destination", type=Path, help="new directory outside the source checkout")
    args = parser.parse_args()
    fixture = fixtures[args.case]
    root = args.destination.resolve()
    source = Path(__file__).resolve().parents[2]
    if root == source or source in root.parents:
        parser.error("destination must be outside the source checkout")
    root.mkdir(parents=True, exist_ok=False)
    workspace = root / "workspace"
    workspace.mkdir()
    for name, content in fixture["files"].items():
        path = Path(name)
        if path.is_absolute() or ".." in path.parts:
            raise ValueError(f"invalid fixture path: {name}")
        target = workspace / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(content, encoding="utf-8")
    (root / "task.txt").write_text(fixture["prompt"] + "\n", encoding="utf-8")
    print(workspace)


if __name__ == "__main__":
    main()
