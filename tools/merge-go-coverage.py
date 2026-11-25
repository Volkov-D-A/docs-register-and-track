#!/usr/bin/env python3
"""Merge Go statement coverage profiles produced with mode=set."""

import hashlib
import json
import sys
from pathlib import Path


def metadata_path(profile: Path) -> Path:
    return profile.with_name(profile.name + ".provenance")


def metadata(run_id: str, identity: str, content: bytes) -> dict[str, str]:
    return {"run": run_id, "source": identity, "sha256": hashlib.sha256(content).hexdigest()}


def stamp(run_id: str, identity: str, profile: Path) -> None:
    metadata_path(profile).write_text(json.dumps(metadata(run_id, identity, profile.read_bytes())) + "\n")


def merge(paths: list[Path], run_id: str, identity: str) -> list[str]:
    blocks: dict[str, tuple[int, int]] = {}
    for path in paths:
        content = path.read_bytes()
        if json.loads(metadata_path(path).read_text()) != metadata(run_id, identity, content):
            raise ValueError(f"{path}: coverage does not match the current run and source snapshot")
        lines = content.decode().splitlines()
        if not lines or lines[0] != "mode: set":
            raise ValueError(f"{path}: expected mode: set coverage profile")
        for line in lines[1:]:
            location, statements, count = line.split()
            statements, count = int(statements), int(count)
            previous = blocks.get(location)
            if previous is not None and previous[0] != statements:
                raise ValueError(f"{path}: statement count differs for {location}")
            blocks[location] = (statements, max(previous[1] if previous else 0, count))
    return ["mode: set", *(f"{loc} {stmts} {count}" for loc, (stmts, count) in sorted(blocks.items()))]


if __name__ == "__main__":
    args = sys.argv[1:]
    try:
        if len(args) == 4 and args[0] == "stamp":
            _, run_id, identity, profile = args
            stamp(run_id, identity, Path(profile))
        elif len(args) >= 6 and args[0] == "merge":
            _, run_id, identity, output, *profiles = args
            output_path = Path(output)
            lines = merge([Path(profile) for profile in profiles], run_id, identity)
            output_path.write_text("\n".join(lines) + "\n")
            stamp(run_id, identity, output_path)
        else:
            raise SystemExit("usage: merge-go-coverage.py stamp RUN SOURCE INPUT | merge RUN SOURCE OUTPUT INPUT INPUT...")
    except (OSError, ValueError) as exc:
        raise SystemExit(str(exc)) from exc
