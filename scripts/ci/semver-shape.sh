#!/usr/bin/env bash
# SemVer 2.0.0 core + optional prerelease (no build metadata).
# Numeric identifiers Must not have leading zeroes; Deny empty identifiers.
# Usage: source this file; semver_shape_ok <version-without-v> → return 0/1.
#
# Explicit field parser — Deny Bash ERE packs, Deny unquoted-split globbing,
# Deny eval of version bytes (command-injection via split helper).

# Numeric id: 0 | [1-9][0-9]*  (no leading zero except Exact 0)
_semver_numeric_id_ok() {
  local id="${1:-}"
  [[ "$id" =~ ^(0|[1-9][0-9]*)$ ]]
}

# Prerelease id: numeric (no leading zero) OR alphanum with at least one non-digit.
_semver_prerelease_id_ok() {
  local id="${1:-}"
  [[ -n "$id" ]] || return 1
  if [[ "$id" =~ ^[0-9]+$ ]]; then
    _semver_numeric_id_ok "$id"
    return $?
  fi
  [[ "$id" =~ ^[0-9A-Za-z-]+$ ]] || return 1
  # Must contain at least one non-digit (SemVer alphanumeric identifier).
  [[ "$id" =~ [A-Za-z-] ]]
}

# Deny empty identifiers that `read -a` would drop (trailing/leading/double dots).
_semver_no_empty_dot_fields() {
  local s="${1:-}"
  [[ -n "$s" ]] || return 1
  [[ "$s" != .* && "$s" != *. && "$s" != *..* ]]
}

semver_shape_ok() {
  local v="${1:-}"
  [[ -n "$v" ]] || return 1
  # Deny whitespace / empty.
  [[ "$v" != *[[:space:]]* ]] || return 1

  local core pre=""
  if [[ "$v" == *-* ]]; then
    core="${v%%-*}"
    pre="${v#*-}"
    # Deny empty prerelease after '-'.
    [[ -n "$pre" ]] || return 1
    # Deny build metadata (+) — not in Release VERSION contract.
    [[ "$pre" != *+* ]] || return 1
  else
    core="$v"
    [[ "$core" != *+* ]] || return 1
  fi

  # wire_repro: 1.2.3. / 1.2.3-a. must refuse (read -a drops trailing empty).
  _semver_no_empty_dot_fields "$core" || return 1

  # Split on '.' without pathname expansion and without eval.
  local -a parts=()
  local _old_ifs="$IFS"
  set -f
  IFS='.' read -r -a parts <<<"$core" || true
  set +f
  IFS="$_old_ifs"

  [[ ${#parts[@]} -eq 3 ]] || return 1
  _semver_numeric_id_ok "${parts[0]}" || return 1
  _semver_numeric_id_ok "${parts[1]}" || return 1
  _semver_numeric_id_ok "${parts[2]}" || return 1

  if [[ -n "$pre" ]]; then
    _semver_no_empty_dot_fields "$pre" || return 1
    local -a ids=()
    _old_ifs="$IFS"
    set -f
    IFS='.' read -r -a ids <<<"$pre" || true
    set +f
    IFS="$_old_ifs"
    [[ ${#ids[@]} -ge 1 ]] || return 1
    local id
    for id in "${ids[@]}"; do
      [[ -n "$id" ]] || return 1
      _semver_prerelease_id_ok "$id" || return 1
    done
  fi
  return 0
}
