#!/bin/sh
# Deploy Stemma's two packages under the deployer's address namespace.
#
#   scripts/deploy.sh <gnokey-key-name> [onyx|mainnet] [version-suffix]
#
# Source uses the placeholder paths gno.land/p/stemma/... and
# gno.land/r/stemma/...; this rewrites them to gno.land/{p,r}/<address>/stemma/...
# in a staging copy, runs the tests there, then uploads with gnokey.
# gnokey asks for the key's password itself; nothing here reads it.
set -eu

KEY=${1:?usage: deploy.sh <key> [onyx|mainnet] [suffix]}
NET=${2:-onyx}
SUFFIX=${3:-}
case "$NET" in
  onyx)    CHAIN=onyx-1;    REMOTE=https://rpc.onyx.testnets.gno.land:443 ;;
  mainnet) CHAIN=gnoland-1; REMOTE=https://rpc.gno.land:443 ;;
  *) echo "unknown network $NET" >&2; exit 2 ;;
esac

GNOKEY=${GNOKEY:-gnokey}
GNO=${GNO:-gno}
ADDR=$($GNOKEY list | sed -n "s/.*\. $KEY (.*addr: \(g1[0-9a-z]*\).*/\1/p" | head -1)
[ -n "$ADDR" ] || { echo "key $KEY not found in gnokey list" >&2; exit 1; }

ROOT=$(cd "$(dirname "$0")/.." && pwd)
STAGE=$(mktemp -d)
cp -r "$ROOT/gno/." "$STAGE/"
P=gno.land/p/$ADDR/stemma/fingerprint
[ "${ONLY:-}" = r ] || P=$P$SUFFIX
R=gno.land/r/$ADDR/stemma/lineage$SUFFIX
find "$STAGE" -type f \( -name '*.gno' -o -name 'gnomod.toml' \) -exec \
  sed -i "s#gno.land/p/stemma/fingerprint#$P#g; s#gno.land/r/stemma/lineage#$R#g" {} +

echo "deployer $ADDR on $CHAIN"
echo "  $P"
echo "  $R"
(cd "$STAGE" && $GNO test ./...)

# ONLY=r uploads just the realm, importing the fingerprint package already
# deployed at the unsuffixed path.
PAIRS="p/fingerprint:$P r/lineage:$R"
if [ "${ONLY:-}" = r ]; then PAIRS="r/lineage:$R"; fi
for pair in $PAIRS; do
  set -- $(echo "$pair" | tr : " ")
  echo "uploading $2"
  $GNOKEY maketx addpkg \
    -pkgdir "$STAGE/$1" -pkgpath "$2" \
    -gas-fee 1000000ugnot -gas-wanted 100000000 -max-deposit 100000000ugnot \
    -chainid "$CHAIN" -remote "$REMOTE" -broadcast "$KEY"
done
case "$NET" in
  onyx)    WEB=https://onyx.testnets.gno.land ;;
  mainnet) WEB=https://gno.land ;;
esac
echo "done: $WEB/${R#gno.land/}"
