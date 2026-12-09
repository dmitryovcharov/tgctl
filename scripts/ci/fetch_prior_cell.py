#!/usr/bin/env python3
"""Fetch pinned prior Release cell + bind (Must 1). Distinct refuse: ritc_prior_transport."""

from __future__ import annotations

import argparse
import os
import shutil
import subprocess
import sys
from pathlib import Path

# Same directory import when run as scripts/ci/fetch_prior_cell.py
sys.path.insert(0, str(Path(__file__).resolve().parent))
from thin_cells import (  # noqa: E402
    bind_prior_archive,
    load_known_digests,
    predeclared_archive_basename,
    refuse,
)


def _read_prior_meta(fix: Path) -> tuple[str, str]:
    tag_file = fix / "PRIOR_RELEASE"
    if not tag_file.is_file():
        refuse("ritc_prior_release_pin_missing")
    tag = tag_file.read_text(encoding="utf-8").strip()
    if not tag.startswith("v") or "\n" in tag or " " in tag:
        refuse("ritc_prior_release_pin_missing")
    ver = tag[1:]
    return tag, ver


def main() -> None:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--fixtures", type=Path, required=True)
    ap.add_argument("--out", type=Path, required=True)
    ap.add_argument("--os", dest="goos", required=True)
    ap.add_argument("--arch", dest="goarch", required=True)
    ap.add_argument(
        "--repo",
        default=os.environ.get("GITHUB_REPOSITORY", "dmitryovcharov/tgctl"),
        help="owner/repo for gh release download",
    )
    args = ap.parse_args()

    tag, ver = _read_prior_meta(args.fixtures)
    expected = predeclared_archive_basename(version=ver, goos=args.goos, goarch=args.goarch)
    known = load_known_digests(args.fixtures / "KNOWN_DIGESTS")

    args.out.mkdir(parents=True, exist_ok=True)
    # Clear leftovers so Exact set is only what we download.
    for p in args.out.iterdir():
        if p.is_file():
            p.unlink()
        elif p.is_dir():
            shutil.rmtree(p)

    # Transport Distinct from bind/extract (Must 3 Prefer).
    cmd = [
        "gh",
        "release",
        "download",
        tag,
        "--repo",
        args.repo,
        "--dir",
        str(args.out),
        "--pattern",
        expected,
        "--pattern",
        "SHA256SUMS",
        "--clobber",
    ]
    try:
        r = subprocess.run(cmd, capture_output=True, text=True, check=False)
    except FileNotFoundError:
        refuse("ritc_prior_transport")
    if r.returncode != 0:
        print(r.stdout + r.stderr, file=sys.stderr)
        refuse("ritc_prior_transport")

    arc = args.out / expected
    sums = args.out / "SHA256SUMS"
    if not arc.is_file() or not sums.is_file():
        refuse("ritc_prior_transport")

    bind_prior_archive(
        archive=arc,
        manifest=sums,
        known=known,
        expected_basename=expected,
    )
    print(f"ok: prior cell {tag} {expected}")


if __name__ == "__main__":
    main()
