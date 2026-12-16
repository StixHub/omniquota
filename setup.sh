#!/usr/bin/env bash
# Interactive Docker Compose setup for one CLIProxyAPI subscription.
set +x
set -euo pipefail
umask 077
cd "$(dirname "$0")"
dir=.omniquota

fail() { printf '%s\n' "$*" >&2; exit 1; }
compose() { docker compose -p omniquota-quick -f "$dir/compose.yaml" "$@"; }

case ${1:-install} in
  key)
    [[ -f $dir/server.env ]] || fail 'Run bash setup.sh first.'
    key=$(sed -n 's/^QUOTA_KEY=//p' "$dir/server.env")
    [[ -n $key ]] || fail 'Use an existing CLIProxyAPI client key.'
    printf '%s\n' "$key"
    exit ;;
  stop|logs)
    [[ -f $dir/compose.yaml ]] || fail 'Run bash setup.sh first.'
    if [[ $1 == stop ]]; then compose down; else compose logs --tail 40 omniquota; fi
    exit ;;
  install) ;;
  *) fail 'Usage: bash setup.sh [key|logs|stop]' ;;
esac

docker compose version >/dev/null || fail 'Install Docker with Compose v2 or later.'
docker info >/dev/null 2>&1 || fail 'Start Docker first.'
command -v curl >/dev/null || fail 'Install curl for the local startup check.'
case ${DOCKER_HOST:-$(docker context inspect --format '{{.Endpoints.docker.Host}}' | head -1)} in
  unix://*|npipe://*) ;;
  *) fail 'Run setup on the Docker host with a local Docker context.' ;;
esac

if [[ ! -e $dir ]]; then
  [[ -z $(docker ps -aq --filter label=com.docker.compose.project=omniquota-quick) ]] ||
    fail 'An OmniQuota quick installation already exists. Manage it from its original directory.'
  if curl --noproxy '*' -s -o /dev/null --max-time 2 http://127.0.0.1:28417/v1/quota; then
    fail 'Port 28417 is already in use. Stop the other service or use manual configuration.'
  fi
  printf 'OmniQuota for CLIProxyAPI v8\nUse the private base URL, without /v1 or /v8/management.\n'
  read -r -p 'CLIProxyAPI URL [http://127.0.0.1:8317]: ' source
  source=${source:-http://127.0.0.1:8317}
  source=${source%/}
  [[ $source =~ ^https?://[a-zA-Z0-9._-]+(:[0-9]+)?(/[a-zA-Z0-9._~/-]+)?$ ]] ||
    fail 'Use a hostname or IPv4 address and an optional port and path.'
  case "$source" in
    */v1|*/v8/management) fail 'Enter the base URL without the API suffix.' ;;
  esac
  if [[ $source =~ ^https?://(localhost|127\.0\.0\.1)(:|/|$) ]]; then
    networking='    network_mode: host'
    listen=127.0.0.1:28417
    printf 'Using host networking. Docker Desktop requires host networking to be enabled.\n'
  else
    [[ $source == https://* ]] || fail 'Use HTTPS for a non-loopback source.'
    networking='    ports: ["127.0.0.1:28417:28417"]'
    listen=0.0.0.0:28417
  fi
  read -r -s -p 'CLIProxyAPI management key (hidden): ' management
  printf '\n'
  [[ $management =~ ^[a-zA-Z0-9._~+/-]+=*$ ]] || fail 'Enter a valid management key.'
  tmp=$(mktemp -d .omniquota.setup.XXXXXX)
  trap 'rm -rf "$tmp"' EXIT
  dir=$tmp
  image='build: ..'
  if [[ ${OMNIQUOTA_IMAGE_DIGEST:-} =~ ^sha256:[a-f0-9]{64}$ ]]; then
    ref="ghcr.io/stixhub/omniquota@$OMNIQUOTA_IMAGE_DIGEST"
    if docker pull --quiet "$ref" </dev/null; then
      image="image: $ref"
    else
      printf 'Release image unavailable. Building the checked-out source.\n'
    fi
  fi
  cat > "$dir/compose.yaml" <<YAML
name: omniquota-quick
services:
  omniquota:
    $image
$networking
    env_file: ./server.env
    volumes:
      - ./config.yaml:/config.yaml:ro
    restart: unless-stopped
    read_only: true
    cap_drop: [ALL]
    security_opt: [no-new-privileges:true]
YAML
  printf 'OMNI_MANAGEMENT=%s\n' "$management" > "$dir/server.env"
  unset management
  cat > "$dir/config.yaml" <<YAML
listen: $listen
source_type: cliproxyapi
source: $source
panel_key_env: OMNI_MANAGEMENT
YAML
  # The unprivileged container reads only the YAML. Secrets stay in server.env.
  chmod 644 "$dir/config.yaml"
  if [[ $image == 'build: ..' ]]; then compose build --quiet omniquota </dev/null; fi
  printf 'Finding subscriptions...\n'
  inventory=$(compose run --rm -T --no-deps omniquota -config /config.yaml -discover </dev/null) ||
    fail 'Discovery failed. Check the base URL, management key and Docker networking. For localhost on Docker Desktop, enable host networking or use the Go setup. No configuration was saved.'
  count=0
  while IFS= read -r line; do
    if [[ $line =~ ^[[:space:]]*#[[:space:]]OMNIQUOTA_([A-Z]+)_[A-F0-9]+=\"([a-f0-9]{64})\"$ ]]; then
      count=$((count+1))
      providers[$count]=$(printf '%s' "${BASH_REMATCH[1]}" | tr '[:upper:]' '[:lower:]')
      selectors[$count]=${BASH_REMATCH[2]}
      printf '  %d. %s  %s\n' "$count" "${providers[$count]}" "${selectors[$count]:0:12}"
    fi
  done <<< "$inventory"
  ((count > 0)) || fail 'No supported OAuth accounts found.'
  number=1
  if ((count > 1)); then
    printf 'Each code is the beginning of a private account selector. Cancel if unsure.\n'
    read -r -p 'Which account should readers see? Enter its number: ' number
    [[ $number =~ ^[1-9][0-9]{0,7}$ ]] && ((number <= count)) || fail 'Invalid account number.'
  fi
  printf '1. Use existing CLIProxyAPI keys (default). EVERY valid proxy client can see this quota and reset time.\n2. Generate a dedicated quota key for selected readers only.\n'
  read -r -p 'Access [1]: ' access
  printf 'PRIMARY_ID=%s\n' "${selectors[$number]}" >> "$dir/server.env"
  cat >> "$dir/config.yaml" <<YAML
accounts:
  primary: {provider: ${providers[$number]}, selector_env: PRIMARY_ID}
profiles:
  shared: {mode: aggregate, accounts: [primary], fields: [reset_at]}
YAML
  case ${access:-1} in
    1) printf 'cliproxyapi_client_profile: shared\n' >> "$dir/config.yaml" ;;
    2)
      key=$(od -An -N32 -tx1 /dev/urandom | tr -d '[:space:]')
      [[ ${#key} == 64 ]] || fail 'Could not generate the quota key.'
      printf 'QUOTA_KEY=%s\n' "$key" >> "$dir/server.env"
      printf 'clients:\n  - {key_env: QUOTA_KEY, profile: shared}\n' >> "$dir/config.yaml" ;;
    *) fail 'Choose 1 or 2.' ;;
  esac
  [[ ! -e .omniquota ]] || fail 'Another setup already exists.'
  mv "$tmp" .omniquota
  trap - EXIT
  dir=.omniquota
else
  [[ -f $dir/compose.yaml && -f $dir/config.yaml && -f $dir/server.env ]] ||
    fail 'Incomplete .omniquota directory. Check it before continuing.'
  printf 'Reusing your saved account and access settings.\n'
fi

compose up -d --wait --wait-timeout 30
url=http://127.0.0.1:28417
key=$(sed -n 's/^QUOTA_KEY=//p' "$dir/server.env")
for i in {1..25}; do
  if ! curl --noproxy '*' -s --max-time 2 -o /dev/null -w '%{http_code}' "$url/v1/quota" | grep -q '^401$'; then
    sleep 1
    continue
  fi
  if [[ -n $key ]]; then
    if result=$(printf 'Authorization: Bearer %s\n' "$key" |
      curl --noproxy '*' -fs --max-time 2 -H @- "$url/v1/quota"); then
      [[ $result == *'"state":"fresh"'* ]] || fail 'Connected, but no fresh quota is available yet. Check the selected subscription.'
      printf 'Fresh quota received. In Orca use %s and the key from bash setup.sh key.\n' "$url"
      exit 0
    fi
  else
    printf 'Quota endpoint is listening at %s. Verify access in Orca with your proxy client key.\n' "$url"
    exit 0
  fi
  sleep 1
done
fail 'Cannot reach the quota API on host port 28417. Run bash setup.sh logs. For localhost on Docker Desktop, check host networking.'
