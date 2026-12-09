#!/usr/bin/env python3
"""Safe staged install/upgrade of a published-shaped tgctl release archive.

Must (release-artifact-install):
  verify digest from same-Release SHA256SUMS before unpack · extract into Distinct
  staging · reject absolute/`..`/symlink/hardlink members · switch live pointer
  only after success · prior install untouched on staging failure.

Checksum proves integrity vs the supplied Release set — not publisher authenticity.
"""

from __future__ import annotations

import argparse
import hashlib
import os
import shutil
import sys
import tarfile
import uuid
from pathlib import Path


def refuse(code: str) -> None:
    print(f"refuse: {code}", file=sys.stderr)
    raise SystemExit(2)


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def load_sums(manifest: Path) -> dict[str, str]:
    """Parse SHA256SUMS rows: '<digest>  <name>' (two Exact fields)."""
    if not manifest.is_file() or manifest.name != "SHA256SUMS":
        refuse("sums_missing")
    listed: dict[str, str] = {}
    for ln in manifest.read_text(encoding="utf-8").splitlines():
        if not ln.strip():
            continue
        parts = ln.split()
        if len(parts) != 2:
            refuse("sums_contract")
        digest, name = parts[0], parts[1]
        if name == "SHA256SUMS" or name in listed:
            refuse("sums_contract")
        if len(digest) != 64 or any(c not in "0123456789abcdef" for c in digest.lower()):
            refuse("sums_contract")
        listed[name] = digest.lower()
    if not listed:
        refuse("sums_contract")
    return listed


def verify_archive_digest(archive: Path, manifest: Path) -> None:
    """Must 1a/4: digest Exact-match before any unpack. Deny regenerating sums."""
    if not archive.is_file():
        refuse("archive_missing")
    listed = load_sums(manifest)
    name = archive.name
    if name not in listed:
        refuse("archive_not_in_sums")
    have = sha256_file(archive)
    if have != listed[name]:
        refuse("digest_mismatch")


def _member_dest(staging: Path, member_name: str) -> Path:
    """Resolve member path under staging; refuse escape."""
    if member_name.startswith("/") or member_name.startswith("\\"):
        refuse("path_escape")
    # Windows drive / UNC style
    if len(member_name) >= 2 and member_name[1] == ":":
        refuse("path_escape")
    parts = Path(member_name).parts
    if any(p == ".." for p in parts):
        refuse("path_escape")
    if any(p.startswith("/") for p in parts):
        refuse("path_escape")
    dest = (staging / member_name).resolve()
    staging_res = staging.resolve()
    try:
        dest.relative_to(staging_res)
    except ValueError:
        refuse("path_escape")
    return dest


def safe_extract_tar_gz(archive: Path, staging: Path) -> None:
    """Extract into staging with Prefer reject-all symlink/hardlink members."""
    staging.mkdir(parents=True, exist_ok=True)
    try:
        with tarfile.open(archive, mode="r:gz") as tar:
            for member in tar.getmembers():
                if member.issym() or member.islnk():
                    refuse("symlink_rejected")
                if not (member.isfile() or member.isdir()):
                    refuse("member_type_rejected")
                dest = _member_dest(staging, member.name)
                if member.isdir():
                    dest.mkdir(parents=True, exist_ok=True)
                    continue
                dest.parent.mkdir(parents=True, exist_ok=True)
                src = tar.extractfile(member)
                if src is None:
                    refuse("extract_failed")
                with src, dest.open("wb") as out:
                    shutil.copyfileobj(src, out)
                mode = member.mode & 0o777
                if mode:
                    dest.chmod(mode)
    except SystemExit:
        raise
    except tarfile.TarError:
        refuse("extract_failed")
    except OSError:
        refuse("extract_failed")


def switch_live(install_root: Path, staging: Path) -> Path:
    """Promote staging to current/; keep previous tree under prior/ when present."""
    current = install_root / "current"
    prior = install_root / "prior"
    install_root.mkdir(parents=True, exist_ok=True)
    if current.exists():
        if prior.exists():
            shutil.rmtree(prior)
        os.replace(current, prior)
    os.replace(staging, current)
    return current


def install_archive(
    *,
    archive: Path,
    sums: Path,
    install_root: Path,
) -> Path:
    """Full Must 1 sequence. Returns path to live current/ directory."""
    verify_archive_digest(archive, sums)
    install_root = install_root.resolve()
    staging = install_root / f".staging-{uuid.uuid4().hex}"
    prior_snapshot = None
    current = install_root / "current"
    if current.exists():
        # Snapshot marker for tests: mtime/name preserved until switch.
        prior_snapshot = current.resolve()
    try:
        safe_extract_tar_gz(archive, staging)
        live = switch_live(install_root, staging)
    except SystemExit:
        if staging.exists():
            shutil.rmtree(staging, ignore_errors=True)
        # Deny touching live current on failure before switch.
        if prior_snapshot is not None and not current.exists():
            refuse("prior_lost")
        raise
    return live


def find_binary(current: Path) -> Path:
    for name in ("tgctl", "tgctl.exe"):
        cand = current / name
        if cand.is_file():
            return cand
    refuse("binary_missing")


def main() -> None:
    ap = argparse.ArgumentParser(description=__doc__)
    sub = ap.add_subparsers(dest="cmd", required=True)

    p_install = sub.add_parser("install", help="Verify + staged extract + switch")
    p_install.add_argument("--archive", required=True, type=Path)
    p_install.add_argument("--sums", required=True, type=Path)
    p_install.add_argument("--install-root", required=True, type=Path)

    p_verify = sub.add_parser("verify-digest", help="Digest check only (no unpack)")
    p_verify.add_argument("--archive", required=True, type=Path)
    p_verify.add_argument("--sums", required=True, type=Path)

    args = ap.parse_args()
    if args.cmd == "verify-digest":
        verify_archive_digest(args.archive, args.sums)
        print("ok: digest verified")
        return
    if args.cmd == "install":
        live = install_archive(
            archive=args.archive, sums=args.sums, install_root=args.install_root
        )
        binary = find_binary(live)
        print(f"ok: installed {binary}")
        return
    refuse("unknown_cmd")


if __name__ == "__main__":
    main()
