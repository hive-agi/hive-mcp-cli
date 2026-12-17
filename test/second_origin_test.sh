#!/bin/sh
# bin/check-second-origin against a file:// origin: no network.
set -eu
ROOT=$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)
CHECK="$ROOT/bin/check-second-origin"
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT HUP INT TERM
fails=0

sha() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi; }

printf '#!/bin/sh\nHIVE_SIGNING_KEY="KEY-A"\necho hi\n' > "$WORK/install.sh"
mkdir -p "$WORK/origin"
good_digest() { printf '%s  install.sh\n' "$(sha "$WORK/install.sh")" > "$WORK/origin/install.sh.sha256"; }
key() { printf '# comment line\n#\n%s\n' "$1" > "$WORK/origin/hive-signing-key.pub"; }

expect() { # name want-exit
  name=$1 want=$2
  got=0; "$CHECK" "$WORK/install.sh" "file://$WORK/origin" >"$WORK/out" 2>&1 || got=$?
  if [ "$got" = "$want" ]; then echo "ok   $name"
  else echo "FAIL $name: exit $got, want $want"; sed 's/^/     /' "$WORK/out"; fails=$((fails + 1)); fi
}

good_digest; key KEY-A
expect "digest and key match" 0

printf 'deadbeef  install.sh\n' > "$WORK/origin/install.sh.sha256"
expect "stale digest fails the release" 1
grep -q 'sync-installer-digest.sh' "$WORK/out" || { echo "FAIL stale digest names the fix"; fails=$((fails + 1)); }

printf '%s  other.sh\n' "$(sha "$WORK/install.sh")" > "$WORK/origin/install.sh.sha256"
expect "a digest for another file is no digest" 1

good_digest; key KEY-B
expect "served key differs from the pinned key" 1

good_digest; rm "$WORK/origin/hive-signing-key.pub"
expect "unreadable key file fails closed" 2

rm "$WORK/origin/install.sh.sha256"; key KEY-A
expect "unreadable digest fails closed" 2

printf '#!/bin/sh\necho unsigned\n' > "$WORK/install.sh"
good_digest; printf '# both empty until the key ceremony\n' > "$WORK/origin/hive-signing-key.pub"
expect "unsigned installer and empty key file agree" 0

[ "$fails" -eq 0 ] || { echo "$fails failing"; exit 1; }
echo "all second-origin cases pass"
