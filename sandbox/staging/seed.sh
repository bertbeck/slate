#!/usr/bin/env sh
# Restore the sandbox to the seed data (and clear plugin storage and settings).
#   ./sandbox/staging/seed.sh               # http://localhost:8040
#   SANDBOX_URL=http://host:8040 ./seed.sh
set -eu
URL="${SANDBOX_URL:-http://localhost:8040}"
curl -fsS -X POST "$URL/_sandbox/reset"
echo
echo "Sandbox users (use the token as 'Authorization: Bearer <token>'):"
curl -fsS "$URL/_sandbox/users" | sed 's/},{/},\n{/g'
echo
