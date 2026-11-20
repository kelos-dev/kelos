#!/usr/bin/env bash
# Renders overlays/aws/*.yaml from the *.tmpl files. Args: SA ROLE_ARN REGION ECR_IMAGE MAX_CONCURRENCY GIT_NAME GIT_EMAIL
set -euo pipefail
cd "$(dirname "$0")/../overlays/aws"
sa="$1"; role="$2"; region="$3"; image="$4"; maxc="$5"; gname="$6"; gemail="$7"
for f in serviceaccount patch-spawner patch-workspace; do
  sed -e "s|@SERVICE_ACCOUNT@|${sa}|" \
      -e "s|@ROLE_ARN@|${role}|" \
      -e "s|@AWS_REGION@|${region}|" \
      -e "s|@ECR_IMAGE@|${image}|" \
      -e "s|@MAX_CONCURRENCY@|${maxc}|" \
      -e "s|@GIT_USER_NAME@|${gname}|" \
      -e "s|@GIT_USER_EMAIL@|${gemail}|" \
      "${f}.yaml.tmpl" > "${f}.yaml"
done
echo "rendered overlays/aws for ${image}"
