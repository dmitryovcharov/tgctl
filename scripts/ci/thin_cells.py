#!/usr/bin/env python3
"""Thin release-install cell seams (feature:release-install-thin-cells).

Prior: predeclared basename + KNOWN_DIGESTS ↔ unique manifest row ↔ archive bytes.
Current: Exact normalized member set (archive + SHA256SUMS) — modes/mtime not SSOT.
"""

from __future__ import annotations

import hashlib
import os
import re
import stat as statmod
import sys
from pathlib import Path

_SUMS_LINE = re.compile(r"^([0-9a-f]{64})[ \t]+(\S+)\s*$")


def refuse(code: str) -> None:
    print(f"refuse: {code}", file=sys.stderr)
    raise SystemExit(2)


# Supported install-smoke host cells (Must: Exact OS/arch — Deny silent linux fallback).
SUPPORTED_HOST_CELLS = frozenset(
    {
        "linux-amd64",
        "linux-arm64",
        "darwin-amd64",
        "darwin-arm64",
        "windows-amd64",
    }
)


def assert_supported_host_cell(*, goos: str, goarch: str) -> str:
    """Refuse unsupported / malformed host-cell selection (no silent rewrite)."""
    key = f"{goos}-{goarch}"
    if key not in SUPPORTED_HOST_CELLS:
        refuse("ritc_unsupported_host_cell")
    return key


def predeclared_archive_basename(*, version: str, goos: str, goarch: str) -> str:
    """Expected archive name for an OS/arch cell — never derived from a manifest."""
    assert_supported_host_cell(goos=goos, goarch=goarch)
    return f"tgctl_{version}_{goos}_{goarch}.tar.gz"


def load_known_digests(path: Path) -> dict[str, str]:
    """Map basename → expected digest. Keys may be bare basenames or …/basename paths."""
    if not path.is_file():
        refuse("ritc_known_digests_missing")
    out: dict[str, str] = {}
    for raw in path.read_text(encoding="utf-8").splitlines():
        ln = raw.strip()
        if not ln or ln.startswith("#"):
            continue
        parts = ln.split()
        if len(parts) != 2:
            refuse("ritc_known_digests_contract")
        digest, rel = parts[0], parts[1]
        if len(digest) != 64 or any(c not in "0123456789abcdef" for c in digest):
            refuse("ritc_known_digests_contract")
        base = Path(rel).name
        if base in out and out[base] != digest:
            refuse("ritc_known_digests_contract")
        out[base] = digest
    return out


def parse_sha256sums_unique(manifest: Path) -> dict[str, str]:
    """Strict SHA256SUMS parse: Exactly one unambiguous row per basename.

    SHA256SUMS has no comment-line syntax — `#…` / other non-rows Must Exact refuse
    (Deny silently skipping ill-formed lines). Blank lines only are ignored.
    """
    if not manifest.is_file():
        refuse("ritc_manifest_missing")
    listed: dict[str, str] = {}
    for raw in manifest.read_text(encoding="utf-8").splitlines():
        if not raw.strip():
            continue
        m = _SUMS_LINE.match(raw)
        if not m:
            refuse("ritc_manifest_ambiguous")
        digest, name = m.group(1), Path(m.group(2)).name
        if name in listed:
            refuse("ritc_manifest_duplicate_basename")
        listed[name] = digest
    if not listed:
        refuse("ritc_manifest_ambiguous")
    return listed


def bind_prior_archive(
    *,
    archive: Path,
    manifest: Path,
    known: dict[str, str],
    expected_basename: str,
) -> str:
    """Must 1: pin ↔ unique manifest row ↔ bytes. Returns hex digest."""
    if archive.name != expected_basename:
        refuse("ritc_prior_basename_mismatch")
    if expected_basename not in known:
        refuse("ritc_known_digest_missing")
    want = known[expected_basename]
    rows = parse_sha256sums_unique(manifest)
    if expected_basename not in rows:
        refuse("ritc_manifest_row_missing")
    if rows[expected_basename] != want:
        refuse("ritc_manifest_pin_mismatch")
    have = hashlib.sha256(archive.read_bytes()).hexdigest()
    if have != rows[expected_basename]:
        refuse("ritc_archive_digest_mismatch")
    return have


def normalize_member_key(path: Path, root: Path) -> str:
    """Normalize artifact member path; collapse aliases that collide after resolve."""
    try:
        rel = path.resolve().relative_to(root.resolve())
    except ValueError:
        refuse("ritc_current_path_escape")
    parts = []
    for p in rel.parts:
        if p in ("", "."):
            continue
        if p == "..":
            refuse("ritc_current_path_escape")
        parts.append(p)
    if not parts:
        refuse("ritc_current_file_set")
    return "/".join(parts)


def assert_current_exact_file_set(
    cell_dir: Path,
    *,
    expected_basename: str,
) -> tuple[Path, Path]:
    """Must 2: Exactly root-level {archive, SHA256SUMS} after path normalization.

    Nested aliases (e.g. cell/archive.tar.gz) Must refuse — compare Exact
    normalized member keys, not basenames alone. Symlinks / non-regular
    members (incl. dangling) Must refuse — Deny silently skipping non-files.
    """
    if not cell_dir.is_dir() or cell_dir.is_symlink():
        refuse("ritc_current_cell_missing")
    keys: dict[str, Path] = {}
    for dirpath, dirnames, filenames in os.walk(cell_dir, followlinks=False):
        base = Path(dirpath)
        # Any nested directory (or symlink-as-dir) is an extra member.
        if base.resolve() != cell_dir.resolve():
            refuse("ritc_current_file_set")
        if dirnames:
            # Subdir or symlink under cell root → not Exact file set.
            refuse("ritc_current_file_set")
        for name in filenames:
            p = base / name
            st = p.lstat()
            if statmod.S_ISLNK(st.st_mode) or not statmod.S_ISREG(st.st_mode):
                refuse("ritc_current_file_set")
            key = normalize_member_key(p, cell_dir)
            if key in keys:
                refuse("ritc_current_file_set")
            keys[key] = p

    # Exact required set = root-level member identities (Deny nested path aliases).
    want = {expected_basename, "SHA256SUMS"}
    if set(keys) != want:
        refuse("ritc_current_file_set")

    arc = keys[expected_basename]
    sums = keys["SHA256SUMS"]
    # Bind archive to its sealed sums (consume, don't reseal).
    rows = parse_sha256sums_unique(sums)
    if expected_basename not in rows or len(rows) != 1:
        refuse("ritc_current_file_set")
    have = hashlib.sha256(arc.read_bytes()).hexdigest()
    if have != rows[expected_basename]:
        refuse("ritc_archive_digest_mismatch")
    return arc, sums


# Must 2 provenance: outside Exact cell member set (archive+SHA256SUMS only).
_PROVENANCE_KEYS = ("run_id", "commit_sha", "pack_job")
# Explicit env names (Deny key.upper() drift: commit_sha → COMMIT_SHA ≠ COMMIT).
_PROVENANCE_ENV = {
    "run_id": "TGCTL_CURRENT_PROVENANCE_RUN_ID",
    "commit_sha": "TGCTL_CURRENT_PROVENANCE_COMMIT",
    "pack_job": "TGCTL_CURRENT_PROVENANCE_PACK_JOB",
}
_ALLOWED_PACK_JOBS = frozenset({"release-install-pack", "prepare_current_cell.sh"})
_COMMIT_SHA_RE = re.compile(r"^[0-9a-f]{7,64}$")


def write_current_cell_provenance(
    path: Path,
    *,
    run_id: str,
    commit_sha: str,
    pack_job: str,
) -> None:
    """Emit sibling provenance for a Distinct pack step (not a cell member)."""
    if pack_job not in _ALLOWED_PACK_JOBS:
        refuse("ritc_current_provenance_pack_job")
    if not run_id.strip() or not _COMMIT_SHA_RE.match(commit_sha):
        refuse("ritc_current_provenance_missing")
    if path.is_symlink():
        refuse("ritc_current_provenance_missing")
    path.parent.mkdir(parents=True, exist_ok=True)
    body = (
        "v=1\n"
        f"run_id={run_id.strip()}\n"
        f"commit_sha={commit_sha.strip()}\n"
        f"pack_job={pack_job.strip()}\n"
    )
    path.write_text(body, encoding="utf-8")


def load_current_cell_provenance(path: Path) -> dict[str, str]:
    """Load pack-supplied sibling provenance; optional env Exact-agrees (cross-check).

    Env alone is never sufficient — Must consume the file the pack step wrote.
    """
    if not path.is_file() or path.is_symlink():
        refuse("ritc_current_provenance_missing")
    out: dict[str, str] = {}
    for raw in path.read_text(encoding="utf-8").splitlines():
        ln = raw.strip()
        if not ln or ln.startswith("v="):
            continue
        if "=" not in ln:
            refuse("ritc_current_provenance_missing")
        k, _, v = ln.partition("=")
        k, v = k.strip(), v.strip()
        if k in _PROVENANCE_KEYS:
            out[k] = v
    for key in _PROVENANCE_KEYS:
        env = os.environ.get(_PROVENANCE_ENV[key], "").strip()
        if not env:
            continue
        if key not in out:
            # Env cannot invent fields absent from pack-supplied file.
            refuse("ritc_current_provenance_env_only")
        if out[key] != env:
            refuse("ritc_current_provenance_mismatch")
    return out


def bind_current_cell_provenance(
    *,
    provenance_path: Path | None = None,
    github_actions: bool | None = None,
    github_run_id: str | None = None,
    github_sha: str | None = None,
) -> dict[str, str]:
    """Must 2: Explicit same-run · commit · pack-job identity (consume, don’t rebuild).

    Provenance Must be the pack-supplied sibling file — Deny env-only self-attestation.
    Under Actions, run_id/commit Must match the live workflow identity and pack_job
    Must be the expected pack job (Deny older-run / unbound / local remint-as-Close).
    """
    if provenance_path is None:
        refuse("ritc_current_provenance_missing")
    fields = load_current_cell_provenance(provenance_path)
    for key in _PROVENANCE_KEYS:
        if not fields.get(key):
            refuse("ritc_current_provenance_missing")
    run_id = fields["run_id"]
    commit_sha = fields["commit_sha"]
    pack_job = fields["pack_job"]
    if pack_job not in _ALLOWED_PACK_JOBS:
        refuse("ritc_current_provenance_pack_job")
    if not _COMMIT_SHA_RE.match(commit_sha):
        refuse("ritc_current_provenance_commit")

    if github_actions is None:
        github_actions = os.environ.get("GITHUB_ACTIONS", "").lower() == "true"
    if github_run_id is None:
        github_run_id = os.environ.get("GITHUB_RUN_ID", "").strip() or None
    if github_sha is None:
        github_sha = os.environ.get("GITHUB_SHA", "").strip() or None

    if github_actions:
        if pack_job != "release-install-pack":
            refuse("ritc_current_provenance_pack_job")
        if not github_run_id or run_id != github_run_id:
            refuse("ritc_current_provenance_run_mismatch")
        if not github_sha or commit_sha != github_sha:
            refuse("ritc_current_provenance_commit_mismatch")
    return fields


def assert_no_fat_release_archives(fixtures_root: Path) -> None:
    """Must 4: tracked prior/current multi-OS archive matrix Must not remain."""
    for sub in ("prior", "current"):
        d = fixtures_root / sub
        if not d.is_dir():
            continue
        for p in d.rglob("*.tar.gz"):
            if p.is_file():
                refuse("ritc_fat_archive_tracked")
