#!/usr/bin/env bash
# hzapi.sh METHOD PATH [JSON]: one call to a Haznedar daemon's API, signing in once per run.
#   HZ_URL (https://host:8421), HZ_USER, HZ_PASS; the session is kept in $HZ_JAR.
set -euo pipefail
: "${HZ_URL:?}" "${HZ_USER:?}" "${HZ_PASS:?}"
HZ_JAR=${HZ_JAR:-${TMPDIR:-/tmp}/hz-demo.jar}
if [ ! -s "$HZ_JAR.csrf" ]; then
	# The answer is JSON, read as data (never run): the CSRF token is taken out of it.
	login=$(curl -sk -c "$HZ_JAR" -H 'Content-Type: application/json' \
		-d "$(printf '{"user":"%s","password":"%s"}' "$HZ_USER" "$HZ_PASS")" "$HZ_URL/api/v1/auth/login")
	python3 -c 'import json,sys; print(json.loads(sys.argv[1])["csrf"])' "$login" >"$HZ_JAR.csrf"
fi
M=$1 P=$2
if [ $# -ge 3 ]; then
	curl -sk -b "$HZ_JAR" -X "$M" -H "X-CSRF-Token: $(cat "$HZ_JAR.csrf")" -H 'Content-Type: application/json' -d "$3" "$HZ_URL/api/v1$P"
else
	curl -sk -b "$HZ_JAR" -X "$M" -H "X-CSRF-Token: $(cat "$HZ_JAR.csrf")" "$HZ_URL/api/v1$P"
fi
