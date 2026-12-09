#!/usr/bin/env bash
# Nested verify gate for feature:release-artifact-install (one OS cell).
# Install-only smoke: consumes pinned fixtures/release-install/{prior,current,evil}
# (Must 3 Explicit provenance · Must 4 no reseal · Must 5 journal read).
#
# Must 4: Deny pack / cell-sums / dig / printf regenerating manifests here.
# Live shared-builder pack remains verify-release-install-real.sh (Release emit).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

refuse() {
  echo "refuse: $1" >&2
  exit 2
}

INSTALL_PY="${ROOT}/scripts/ci/install_release.py"
PACK_PY="${ROOT}/scripts/ci/pack_release.py"
DOCS="${ROOT}/docs/release-artifact-install.md"
VERSION="$(tr -d '[:space:]' <"${ROOT}/VERSION")"
FIX="${ROOT}/fixtures/release-install"
KNOWN="${FIX}/KNOWN_DIGESTS"

[[ -f "$INSTALL_PY" ]] || refuse "install_tool_missing"
[[ -f "$PACK_PY" ]] || refuse "pack_tool_missing"
[[ -f "$DOCS" ]] || refuse "docs_missing"
[[ -f "$KNOWN" ]] || refuse "fixture_digests_missing"

grep -Fq 'integrity vs the supplied set' "$DOCS" || refuse "integrity_docs_missing"
grep -Fq 'not publisher authenticity' "$DOCS" || refuse "authenticity_docs_missing"
grep -Fq 'not publisher authenticity' "$INSTALL_PY" || refuse "authenticity_docs_missing"
grep -Fq 'staging' "$DOCS" || refuse "staging_docs_missing"
grep -Fq 'platform-compat-policy' "$DOCS" || refuse "compat_docs_missing"
grep -Fq 'cell-sums' "$PACK_PY" || refuse "cell_sums_missing"

# Must 4: install-only — pack/cell-sums belong in Release emit / real smoke, not here.
REAL_SMOKE="$ROOT/scripts/ci/verify-release-install-real.sh"
! grep -E -v '^[[:space:]]*#' "$REAL_SMOKE" \
  | grep -E -q 'cell-sums|printf.*SHA256SUMS|sha256\(|(^|[[:space:];|&`$()])dig([[:space:]]|$)' \
  || refuse "manifest_regenerated_in_real_smoke"

os="$(go env GOOS 2>/dev/null || echo linux)"
arch="$(go env GOARCH 2>/dev/null || echo amd64)"
case "$os-$arch" in
  linux-amd64|linux-arm64|darwin-amd64|darwin-arm64|windows-amd64) ;;
  *) os=linux; arch=amd64 ;;
esac

tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/tgctl-rel-install.XXXXXX")"
trap 'rm -rf "$tmpdir"' EXIT

export TGCTL_VERIFY_GOOS="$os" TGCTL_VERIFY_GOARCH="$arch" TGCTL_VERIFY_VERSION="$VERSION"
bin_name=tgctl
[[ "$os" == windows ]] && bin_name=tgctl.exe

# Pin immutable fixtures (Must 3/4): prior + current + evil (archive AND SHA256SUMS).
python3 - "$FIX" "$KNOWN" <<'PY'
import hashlib, os, sys
from pathlib import Path
fix, known = Path(sys.argv[1]), Path(sys.argv[2])
want: dict[str, str] = {}
for ln in known.read_text(encoding="utf-8").splitlines():
    ln = ln.strip()
    if not ln or ln.startswith("#"):
        continue
    parts = ln.split()
    if len(parts) != 2:
        raise SystemExit(f"refuse: known_digests_contract ({ln!r})")
    digest, rel = parts[0], parts[1]
    want[rel] = digest
goos = os.environ["TGCTL_VERIFY_GOOS"]
goarch = os.environ["TGCTL_VERIFY_GOARCH"]
ver = os.environ["TGCTL_VERIFY_VERSION"]
need = [
    f"prior/{goos}_{goarch}/tgctl_0.2.2_{goos}_{goarch}.tar.gz",
    f"prior/{goos}_{goarch}/SHA256SUMS",
    f"current/{goos}_{goarch}/tgctl_{ver}_{goos}_{goarch}.tar.gz",
    f"current/{goos}_{goarch}/SHA256SUMS",
    "evil/evil.tar.gz",
    "evil/SHA256SUMS",
]
for rel in need:
    if rel not in want:
        raise SystemExit(f"refuse: known_digest_missing ({rel})")
    path = fix / rel
    if not path.is_file():
        raise SystemExit(f"refuse: fixture_missing ({rel})")
    have = hashlib.sha256(path.read_bytes()).hexdigest()
    if have != want[rel]:
        raise SystemExit(f"refuse: fixture_digest_mismatch ({rel})")
print("ok: fixture digests pinned")
PY

# --- current VERSION: install from supplied pinned fixture (Deny pack here) ---
cur_cell="${FIX}/current/${os}_${arch}"
arc="${cur_cell}/tgctl_${VERSION}_${os}_${arch}.tar.gz"
sums="${cur_cell}/SHA256SUMS"
# Freeze supplied set copies (install inputs Distinct from fixture tree writes).
supplied="${tmpdir}/supplied-current"
mkdir -p "$supplied"
cp -p "$arc" "$sums" "$supplied/"
arc="${supplied}/$(basename "$arc")"
sums="${supplied}/SHA256SUMS"

root="${tmpdir}/install"
python3 "$INSTALL_PY" install --archive "$arc" --sums "$sums" --install-root "$root"
live="${root}/current/${bin_name}"
[[ -x "$live" ]] || refuse "install_binary_missing"
ver_json="$("$live" version --json)"
python3 -c '
import json, sys
d = json.loads(sys.argv[1])
assert d.get("version") == sys.argv[2], (d, sys.argv[2])
' "$ver_json" "$VERSION" || refuse "version_surface_mismatch"

# --- upgrade: pinned prior v0.2.2 creates journal → pinned current reads it ---
PRIOR_VER="0.2.2"
prior_cell="${FIX}/prior/${os}_${arch}"
prior_arc="${prior_cell}/tgctl_${PRIOR_VER}_${os}_${arch}.tar.gz"
prior_sums="${prior_cell}/SHA256SUMS"
prior_supplied="${tmpdir}/supplied-prior"
mkdir -p "$prior_supplied"
cp -p "$prior_arc" "$prior_sums" "$prior_supplied/"
prior_arc="${prior_supplied}/$(basename "$prior_arc")"
prior_sums="${prior_supplied}/SHA256SUMS"

up_root="${tmpdir}/upgrade"
python3 "$INSTALL_PY" install --archive "$prior_arc" --sums "$prior_sums" --install-root "$up_root"
prior_live="${up_root}/current/${bin_name}"
[[ -x "$prior_live" ]] || refuse "prior_install_binary_missing"
prior_ver_json="$("$prior_live" version --json)"
python3 -c '
import json, sys
d = json.loads(sys.argv[1])
assert d.get("version") == "0.2.2", d
assert d.get("version") != sys.argv[2], (d, sys.argv[2])
' "$prior_ver_json" "$VERSION" || refuse "prior_not_distinct_from_current"

unset TELEGRAM_API_ID TELEGRAM_API_HASH || true
set +e
(
  cd "$up_root" && "$prior_live" bot create \
    --name Alpha --username alpha_bot --sink stdout-json \
    --operation-id op-rai --json >/dev/null
)
prior_rc=$?
set -e
[[ "$prior_rc" -eq 2 ]] || refuse "prior_journal_create_exit"
[[ -f "${up_root}/.tgctl/ops/op-rai/journal.ndjson" ]] || refuse "prior_journal_missing"
python3 - "${up_root}/.tgctl/ops/op-rai/journal.ndjson" <<'PY'
import json, sys
from pathlib import Path
p = Path(sys.argv[1])
lines = p.read_text(encoding="utf-8").splitlines()
d = json.loads(lines[-1])
d["unknown_future_field"] = "keep-me"
lines[-1] = json.dumps(d, separators=(",", ":"))
p.write_text("\n".join(lines) + "\n", encoding="utf-8")
PY
cp -p "${up_root}/.tgctl/ops/op-rai/journal.ndjson" "${tmpdir}/journal.before"

python3 "$INSTALL_PY" install --archive "$arc" --sums "$sums" --install-root "$up_root"
[[ -d "${up_root}/prior" ]] || refuse "upgrade_prior_missing"
up_live="${up_root}/current/${bin_name}"
[[ -x "$up_live" ]] || refuse "upgrade_binary_missing"

set +e
mismatch_json="$(
  cd "$up_root" && "$up_live" bot create \
    --name Other --username alpha_bot --sink stdout-json \
    --operation-id op-rai --json 2>/dev/null
)"
mismatch_rc=$?
set -e
[[ "$mismatch_rc" -eq 2 ]] || refuse "upgrade_resume_mismatch_exit"
echo "$mismatch_json" | python3 -c '
import json, sys
d = json.load(sys.stdin)
assert d.get("code") == "resume_mismatch", d
print("ok: journal_tip_read_via_resume_mismatch")
' || refuse "upgrade_journal_read_not_proven"
cmp -s "${tmpdir}/journal.before" "${up_root}/.tgctl/ops/op-rai/journal.ndjson" \
  || refuse "journal_mutated_on_mismatch_inspect"

set +e
up_json="$(
  cd "$up_root" && "$up_live" bot create \
    --name Alpha --username alpha_bot --sink stdout-json \
    --operation-id op-rai --json 2>/dev/null
)"
up_rc=$?
set -e
[[ "$up_rc" -eq 2 ]] || refuse "upgrade_journal_inspect_exit"
echo "$up_json" | python3 -c '
import json, sys
d = json.load(sys.stdin)
assert d.get("code") == "missing_telegram_creds", d
assert d.get("code") != "operation_id_reuse", d
print("ok: journal_inspect_via_bot_create_resume")
' || refuse "upgrade_data_compat_missing"
ver_json="$("$up_live" version --json)"
python3 -c '
import json, sys
d = json.loads(sys.argv[1])
assert d.get("version") == sys.argv[2], (d, sys.argv[2])
' "$ver_json" "$VERSION" || refuse "upgrade_version_mismatch"
cmp -s "${tmpdir}/journal.before" "${up_root}/.tgctl/ops/op-rai/journal.ndjson" \
  || refuse "journal_mutated_on_inspect"
grep -Fq 'unknown_future_field' "${up_root}/.tgctl/ops/op-rai/journal.ndjson" \
  || refuse "journal_unknown_field_lost"

python3 "$INSTALL_PY" install --archive "$arc" --sums "$sums" --install-root "$up_root"
[[ -d "${up_root}/prior" ]] || refuse "upgrade_rerun_prior_missing"
[[ -x "${up_root}/current/${bin_name}" ]] || refuse "upgrade_rerun_current_missing"
cmp -s "${tmpdir}/journal.before" "${up_root}/.tgctl/ops/op-rai/journal.ndjson" \
  || refuse "journal_mutated_on_rerun"
set +e
rerun_mismatch="$(
  cd "$up_root" && "${up_root}/current/${bin_name}" bot create \
    --name Other --username alpha_bot --sink stdout-json \
    --operation-id op-rai --json 2>/dev/null
)"
rerun_rc=$?
set -e
[[ "$rerun_rc" -eq 2 ]] || refuse "upgrade_rerun_journal_inspect_exit"
echo "$rerun_mismatch" | python3 -c '
import json, sys
d = json.load(sys.stdin)
assert d.get("code") == "resume_mismatch", d
' || refuse "upgrade_rerun_data_compat_missing"
cmp -s "${tmpdir}/journal.before" "${up_root}/.tgctl/ops/op-rai/journal.ndjson" \
  || refuse "journal_mutated_after_rerun_inspect"

# --- escape refused; prior install Exact-untouched; no staging escape ---
esc_root="${tmpdir}/escape"
mkdir -p "${esc_root}/current/nested" "${esc_root}/data"
# Distinct directory modes so mode-mutation is observable in the snapshot.
chmod 0755 "${esc_root}/current" "${esc_root}/current/nested"
chmod 0700 "${esc_root}/data"
printf 'keep-marker\n' >"${esc_root}/current/marker"
printf 'keep-payload\n' >"${esc_root}/current/payload.bin"
printf 'keep-nested\n' >"${esc_root}/current/nested/leaf.txt"
printf 'keep-data\n' >"${esc_root}/data/state.dat"
chmod 0644 "${esc_root}/current/marker" "${esc_root}/current/payload.bin" \
  "${esc_root}/current/nested/leaf.txt"
chmod 0600 "${esc_root}/data/state.dat"
# Snapshot prior live tree: files + directory dirents + modes (Must untouched).
python3 - "$esc_root" "${tmpdir}/esc.before" <<'PY'
import hashlib, json, os, stat, sys
from pathlib import Path

def snap(root: Path) -> dict[str, dict[str, object]]:
    rows: dict[str, dict[str, object]] = {}
    # Root install dir itself.
    st = root.lstat()
    rows["."] = {
        "kind": "dir",
        "mode": stat.S_IMODE(st.st_mode),
        "nlink": st.st_nlink,
    }
    for dirpath, dirnames, filenames in os.walk(root, followlinks=False):
        dirnames.sort()
        base = Path(dirpath)
        rel_dir = "." if base == root else str(base.relative_to(root))
        if rel_dir != ".":
            st = base.lstat()
            if stat.S_ISLNK(st.st_mode):
                rows[rel_dir] = {
                    "kind": "symlink",
                    "mode": stat.S_IMODE(st.st_mode),
                    "target": os.readlink(base),
                }
            else:
                rows[rel_dir] = {
                    "kind": "dir",
                    "mode": stat.S_IMODE(st.st_mode),
                    "nlink": st.st_nlink,
                }
        for name in sorted(filenames):
            p = base / name
            rel = str(p.relative_to(root))
            st = p.lstat()
            if stat.S_ISLNK(st.st_mode):
                rows[rel] = {
                    "kind": "symlink",
                    "mode": stat.S_IMODE(st.st_mode),
                    "target": os.readlink(p),
                }
            elif stat.S_ISREG(st.st_mode):
                rows[rel] = {
                    "kind": "file",
                    "mode": stat.S_IMODE(st.st_mode),
                    "sha256": hashlib.sha256(p.read_bytes()).hexdigest(),
                    "size": st.st_size,
                }
            else:
                rows[rel] = {
                    "kind": "other",
                    "mode": stat.S_IMODE(st.st_mode),
                    "filemode": st.st_mode,
                }
    return rows

root = Path(sys.argv[1])
out = Path(sys.argv[2])
rows = snap(root)
out.write_text(json.dumps(rows, sort_keys=True, indent=2) + "\n", encoding="utf-8")
print("ok: escape prior snapshot", len(rows), "dirents")
PY
# Parent sentinel: crafted member ../escape-outside Must not appear beside install-root.
[[ ! -e "${tmpdir}/escape-outside" ]] || refuse "escape_preexisting"
set +e
python3 "$INSTALL_PY" install \
  --archive "${FIX}/evil/evil.tar.gz" \
  --sums "${FIX}/evil/SHA256SUMS" \
  --install-root "$esc_root"
rc=$?
set -e
[[ "$rc" -eq 2 ]] || refuse "escape_not_refused"
# No crafted escape path outside staging / install-root.
[[ ! -e "${tmpdir}/escape-outside" ]] || refuse "escape_wrote_outside_staging"
[[ ! -e "${esc_root}/escape-outside" ]] || refuse "escape_wrote_under_install_root"
# No leftover staging dir after refuse.
! find "$esc_root" -maxdepth 1 -type d -name '.staging-*' | grep -q . \
  || refuse "staging_left_after_escape_refuse"
# Prior install Exact-untouched: file bytes + directory dirents + modes.
python3 - "$esc_root" "${tmpdir}/esc.before" <<'PY'
import hashlib, json, os, stat, sys
from pathlib import Path

def snap(root: Path) -> dict[str, dict[str, object]]:
    rows: dict[str, dict[str, object]] = {}
    st = root.lstat()
    rows["."] = {
        "kind": "dir",
        "mode": stat.S_IMODE(st.st_mode),
        "nlink": st.st_nlink,
    }
    for dirpath, dirnames, filenames in os.walk(root, followlinks=False):
        dirnames.sort()
        base = Path(dirpath)
        rel_dir = "." if base == root else str(base.relative_to(root))
        if rel_dir != ".":
            st = base.lstat()
            if stat.S_ISLNK(st.st_mode):
                rows[rel_dir] = {
                    "kind": "symlink",
                    "mode": stat.S_IMODE(st.st_mode),
                    "target": os.readlink(base),
                }
            else:
                rows[rel_dir] = {
                    "kind": "dir",
                    "mode": stat.S_IMODE(st.st_mode),
                    "nlink": st.st_nlink,
                }
        for name in sorted(filenames):
            p = base / name
            rel = str(p.relative_to(root))
            st = p.lstat()
            if stat.S_ISLNK(st.st_mode):
                rows[rel] = {
                    "kind": "symlink",
                    "mode": stat.S_IMODE(st.st_mode),
                    "target": os.readlink(p),
                }
            elif stat.S_ISREG(st.st_mode):
                rows[rel] = {
                    "kind": "file",
                    "mode": stat.S_IMODE(st.st_mode),
                    "sha256": hashlib.sha256(p.read_bytes()).hexdigest(),
                    "size": st.st_size,
                }
            else:
                rows[rel] = {
                    "kind": "other",
                    "mode": stat.S_IMODE(st.st_mode),
                    "filemode": st.st_mode,
                }
    return rows

root = Path(sys.argv[1])
before = json.loads(Path(sys.argv[2]).read_text(encoding="utf-8"))
after = snap(root)
if after != before:
    raise SystemExit(f"refuse: prior_touched_on_escape before={before!r} after={after!r}")
# Explicit mode pins for seeded dirs (Deny silent chmod of live prior).
assert after["current"]["kind"] == "dir" and after["current"]["mode"] == 0o755, after["current"]
assert after["current/nested"]["kind"] == "dir" and after["current/nested"]["mode"] == 0o755, after["current/nested"]
assert after["data"]["kind"] == "dir" and after["data"]["mode"] == 0o700, after["data"]
want = {
    "current/marker": ("keep-marker\n", 0o644),
    "current/payload.bin": ("keep-payload\n", 0o644),
    "current/nested/leaf.txt": ("keep-nested\n", 0o644),
    "data/state.dat": ("keep-data\n", 0o600),
}
for rel, (body, mode) in want.items():
    text = (root / rel).read_text(encoding="utf-8")
    if text != body:
        raise SystemExit(f"refuse: prior_content_mutated ({rel})")
    if after[rel]["mode"] != mode:
        raise SystemExit(f"refuse: prior_mode_mutated ({rel})")
print("ok: prior install Exact-untouched after escape refuse (files+dirents+modes)")
PY

echo "verify-release-install: ok"
