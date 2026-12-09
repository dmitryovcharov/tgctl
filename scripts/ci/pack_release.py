#!/usr/bin/env python3
"""Deterministic release archive + SHA256SUMS (portable; Deny host tar/gzip timestamp drift)."""

from __future__ import annotations

import argparse
import gzip
import hashlib
import io
import sys
import tarfile
from pathlib import Path

# Prefer matrix: linux/darwin × amd64/arm64 + windows/amd64 (native runners).
RELEASE_MATRIX: tuple[tuple[str, str], ...] = (
    ("linux", "amd64"),
    ("linux", "arm64"),
    ("darwin", "amd64"),
    ("darwin", "arm64"),
    ("windows", "amd64"),
)


def refuse(code: str) -> None:
    print(f"refuse: {code}", file=sys.stderr)
    raise SystemExit(2)


def archive_name(version: str, goos: str, goarch: str) -> str:
    return f"tgctl_{version}_{goos}_{goarch}.tar.gz"


def expected_archive_names(version: str) -> set[str]:
    return {archive_name(version, o, a) for o, a in RELEASE_MATRIX}


def deterministic_targz(src: Path, arcname: str, dest: Path) -> None:
    """Single-file tar.gz: fixed mtime · uid/gid 0 · deterministic name · gzip -n (mtime 0)."""
    if not src.is_file():
        refuse("missing_binary")
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w") as tar:
        info = tarfile.TarInfo(name=arcname)
        data = src.read_bytes()
        info.size = len(data)
        info.mtime = 0
        info.uid = 0
        info.gid = 0
        info.uname = ""
        info.gname = ""
        info.mode = 0o755
        tar.addfile(info, io.BytesIO(data))
    dest.parent.mkdir(parents=True, exist_ok=True)
    with gzip.GzipFile(filename="", mode="wb", fileobj=open(dest, "wb"), mtime=0) as gz:
        gz.write(buf.getvalue())


def write_sha256sums(archives: list[Path], out: Path, *, version: str) -> None:
    """Checksums after archives exist. Exact expected matrix names only."""
    if out.name != "SHA256SUMS":
        refuse("checksum_contract")
    want = expected_archive_names(version)
    have = {p.name for p in archives}
    if have != want:
        refuse("checksum_contract")
    lines: list[str] = []
    for path in sorted(archives, key=lambda p: p.name):
        digest = hashlib.sha256(path.read_bytes()).hexdigest()
        lines.append(f"{digest}  {path.name}")
    out.write_text("\n".join(lines) + "\n", encoding="utf-8")


def write_cell_sha256sums(directory: Path) -> Path:
    """Seal SHA256SUMS for .tar.gz files already in directory (one-OS / fixture cell).

    This is the Release-side sums writer for a supplied artifact set. Install
    consumers Must only verify against the sealed file — Deny re-hashing the
    archive under test inside install/smoke scripts (Must 4).
    """
    archives = sorted(
        [p for p in directory.iterdir() if p.is_file() and p.name.endswith(".tar.gz")],
        key=lambda p: p.name,
    )
    if not archives:
        refuse("checksum_contract")
    out = directory / "SHA256SUMS"
    lines: list[str] = []
    for path in archives:
        digest = hashlib.sha256(path.read_bytes()).hexdigest()
        lines.append(f"{digest}  {path.name}")
    out.write_text("\n".join(lines) + "\n", encoding="utf-8")
    return out


def verify_sha256sums(manifest: Path, directory: Path, *, version: str) -> None:
    """Rows Exact-match expected matrix names AND digests Exact-match archive bytes."""
    if not manifest.is_file():
        refuse("checksum_contract")
    want = expected_archive_names(version)
    listed: dict[str, str] = {}
    for ln in manifest.read_text(encoding="utf-8").splitlines():
        if not ln.strip():
            continue
        parts = ln.split()
        if len(parts) != 2:
            refuse("checksum_contract")
        digest, name = parts[0], parts[1]
        if name == "SHA256SUMS":
            refuse("checksum_contract")
        if name in listed:
            refuse("checksum_contract")
        listed[name] = digest
    if set(listed) != want:
        refuse("checksum_contract")
    # Deny unexpected .tar.gz sitting beside the manifest.
    on_disk = {p.name for p in directory.iterdir() if p.is_file() and p.name.endswith(".tar.gz")}
    if on_disk != want:
        refuse("checksum_contract")
    for name, digest in listed.items():
        path = directory / name
        if not path.is_file():
            refuse("checksum_contract")
        have = hashlib.sha256(path.read_bytes()).hexdigest()
        if have != digest:
            refuse("checksum_contract")


def main() -> None:
    ap = argparse.ArgumentParser()
    sub = ap.add_subparsers(dest="cmd", required=True)

    p_pack = sub.add_parser("pack")
    p_pack.add_argument("--binary", required=True, type=Path)
    p_pack.add_argument("--version", required=True)
    p_pack.add_argument("--os", required=True)
    p_pack.add_argument("--arch", required=True)
    p_pack.add_argument("--out-dir", required=True, type=Path)

    p_sums = sub.add_parser("sha256sums")
    p_sums.add_argument("--dir", required=True, type=Path)
    p_sums.add_argument("--version", required=True)

    p_verify = sub.add_parser("verify-sums")
    p_verify.add_argument("--dir", required=True, type=Path)
    p_verify.add_argument("--version", required=True)

    p_cell = sub.add_parser(
        "cell-sums",
        help="Seal SHA256SUMS for .tar.gz already in --dir (one-OS cell / fixture set)",
    )
    p_cell.add_argument("--dir", required=True, type=Path)

    args = ap.parse_args()
    if args.cmd == "pack":
        if (args.os, args.arch) not in RELEASE_MATRIX:
            refuse("checksum_contract")
        name = archive_name(args.version, args.os, args.arch)
        dest = args.out_dir / name
        member = "tgctl.exe" if args.os == "windows" else "tgctl"
        deterministic_targz(args.binary, member, dest)
        # Release-side one-OS cell seal: pack emits the supplied SHA256SUMS.
        # Install/smoke consumers Must only verify — Deny re-hashing there (Must 4).
        sealed = write_cell_sha256sums(args.out_dir)
        print(f"ok: packed {dest}")
        print(f"ok: sealed {sealed}")

    elif args.cmd == "sha256sums":
        archives = sorted(
            [p for p in args.dir.iterdir() if p.is_file() and p.name.endswith(".tar.gz")],
            key=lambda p: p.name,
        )
        if not archives:
            refuse("checksum_contract")
        write_sha256sums(archives, args.dir / "SHA256SUMS", version=args.version)
        print("ok: SHA256SUMS")
    elif args.cmd == "verify-sums":
        verify_sha256sums(args.dir / "SHA256SUMS", args.dir, version=args.version)
        print("ok: SHA256SUMS verified")
    elif args.cmd == "cell-sums":
        out = write_cell_sha256sums(args.dir)
        print(f"ok: sealed {out}")


if __name__ == "__main__":
    main()
