#!/bin/sh
# install.sh --binaries-only and --require-signature, the mode `hive update
# --self` runs the release installer in. No network: fetch reads a local release.
set -eu
ROOT=$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT HUP INT TERM
fails=0
# The installer invokes main only on the final line; source its definitions.
sed '$d' "$ROOT/install.sh" > "$WORK/functions.sh"

mkdir -p "$WORK/release"
printf '#!/bin/sh\necho "Version: v9.9.9"\n' > "$WORK/release/hive-linux-amd64"
printf '#!/bin/sh\necho setup\n' > "$WORK/release/hive-setup-mcp-linux-amd64"
(cd "$WORK/release" && sha256sum hive-linux-amd64 hive-setup-mcp-linux-amd64 > SHA256SUMS)

# run NAME WANT-EXIT SIG-VERDICT -- installer args...
run() {
  name=$1 want=$2 sig=$3; shift 4
  bin="$WORK/bin-$name"; rm -rf "$bin"
  got=0
  (
    . "$WORK/functions.sh"
    detect_platform() { OS=linux ARCH=amd64; }
    fetch() { cp "$WORK/release/$(basename "$1")" "$2" 2>/dev/null; }
    verify_signature() { TIER_SIG=$sig; }
    verify_provenance() { TIER_PROV='unavailable: test fixture'; }
    latest_version() { return 1; }  # offline: the latest release is not known
    have() { case "$1" in claude|gh) return 1 ;; *) command -v "$1" >/dev/null 2>&1 ;; esac; }
    main --bin-dir "$bin" "$@"
  ) > "$WORK/out" 2>&1 || got=$?
  if [ "$got" = "$want" ]; then echo "ok   $name"
  else echo "FAIL $name: exit $got, want $want"; sed 's/^/     /' "$WORK/out"; fails=$((fails + 1)); fi
}

run binaries-only 0 'verified: test fixture' -- --version 9.9.9 --binaries-only --require-signature
[ -x "$WORK/bin-binaries-only/hive" ] && [ -x "$WORK/bin-binaries-only/hive-setup-mcp" ] \
  || { echo "FAIL binaries-only installed no binaries"; fails=$((fails + 1)); }
if grep -q 'Installing the setup skills\|Registering the setup helper\|Next:' "$WORK/out"; then
  echo "FAIL binaries-only still ran the first-install steps"; fails=$((fails + 1))
fi
grep -q 'What was verified' "$WORK/out" || { echo "FAIL binaries-only reports no tiers"; fails=$((fails + 1)); }

run unsigned-refused 1 'unavailable: no openssl that verifies Ed25519' -- --version 9.9.9 --binaries-only --require-signature
grep -q -- '--require-signature' "$WORK/out" || { echo "FAIL the refusal does not name --require-signature"; fails=$((fails + 1)); }
[ ! -e "$WORK/bin-unsigned-refused/hive" ] || { echo "FAIL an unsigned release was installed under --require-signature"; fails=$((fails + 1)); }

run unsigned-allowed 0 'unavailable: no openssl that verifies Ed25519' -- --version 9.9.9 --binaries-only
[ -x "$WORK/bin-unsigned-allowed/hive" ] || { echo "FAIL without --require-signature an unavailable tier still installs"; fails=$((fails + 1)); }

run no-version 1 'verified: test fixture' -- --binaries-only
grep -q 'no release version is known' "$WORK/out" || { echo "FAIL --binaries-only fell back to go install"; fails=$((fails + 1)); }

[ "$fails" -eq 0 ] || { echo "$fails failing"; exit 1; }
echo "all self-update installer cases pass"
