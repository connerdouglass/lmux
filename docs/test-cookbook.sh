#!/usr/bin/env bash
# Integration checks for docs/cookbook.md recipes (mock upstreams).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
LMUX="${LMUX:-/tmp/lmux}"
MOCK="${ROOT}/docs/test_cookbook_mocks.py"
BLACKHOLE_IP="${BLACKHOLE_IP:-192.0.2.3}"

if [[ ! -x "$LMUX" ]]; then
  LMUX="${ROOT}/lmux"
  if [[ ! -x "$LMUX" ]]; then
    (cd "$ROOT" && go build -o "$LMUX" ./cmd)
  fi
fi

TMP="${TMPDIR:-/tmp}/lmux-cookbook-test"
mkdir -p "$TMP"
cd "$ROOT"

mock_stats() {
  local port="$1"
  curl -sf "http://127.0.0.1:${port}/mock/stats"
}

chat_elapsed_secs() {
  local model="$1"
  python3 - <<PY
import json, time, urllib.request
model = ${model@Q}
t0 = time.monotonic()
req = urllib.request.Request(
    "http://127.0.0.1:19991/v1/chat/completions",
    data=json.dumps({"model": model, "messages": [{"role": "user", "content": "hello"}]}).encode(),
    headers={"Content-Type": "application/json"},
)
with urllib.request.urlopen(req, timeout=120) as res:
    res.read()
print(f"{time.monotonic() - t0:.3f}")
PY
}

echo "==> lmux validate (docs/examples/*.conf)"
for f in docs/examples/*.conf; do
  OPENAI_API_KEY=mock "$LMUX" validate --config "$f" >/dev/null
  echo "  ok $f"
done

PIDS=()
start_mock() {
  local port="$1"
  local name="$2"
  local mode="$3"
  shift 3
  local extra=()
  while [[ $# -gt 0 ]]; do
    extra+=(--loaded-model "$1")
    shift
  done
  python3 "$MOCK" --port "$port" --name "$name" --mode "$mode" "${extra[@]}" >/dev/null &
  PIDS+=("$!")
  sleep 0.15
}

cleanup() {
  for pid in "${PIDS[@]:-}"; do
    kill "$pid" 2>/dev/null || true
  done
  PIDS=()
}
trap cleanup EXIT

chat() {
  local model="$1"
  curl -sf "http://127.0.0.1:19991/v1/chat/completions" \
    -H 'Content-Type: application/json' \
    -d "{\"model\":\"${model}\",\"messages\":[{\"role\":\"user\",\"content\":\"hello\"}]}"
}

run_lmux() {
  local conf="$1"
  OPENAI_API_KEY=mock "$LMUX" serve --config "$conf" --addr :19991 --metrics-addr :19992 >/dev/null 2>&1 &
  local srv=$!
  sleep 0.5
  if ! kill -0 "$srv" 2>/dev/null; then
    echo "lmux failed to start for $conf" >&2
    exit 1
  fi
  echo "$srv"
}

stop_lmux() {
  kill "$1" 2>/dev/null || true
  wait "$1" 2>/dev/null || true
}

assert_content() {
  local body="$1"
  local want="$2"
  if ! echo "$body" | grep -q "$want"; then
    echo "expected content matching $want in: $body" >&2
    exit 1
  fi
}

scenario() {
  cleanup
  PIDS=()
}

scenario
echo "==> recipe 1: unhealthy local skipped -> cloud (invoke error)"
CONF="$TMP/recipe1.conf"
start_mock 18001 ollama fail
start_mock 18002 openai ok
cat >"$CONF" <<EOF
upstream ollama {
    baseurl = "http://127.0.0.1:18001/v1"
    apikey = ""
}
upstream openai {
    baseurl = "http://127.0.0.1:18002/v1"
    apikey = env.OPENAI_API_KEY
}
public model assistant = priority(
    healthy(ollama["qwen2.5:7b"], 10s),
    openai["gpt-4o-mini"],
)
EOF
SRV=$(run_lmux "$CONF")
sleep 1.2
BODY=$(chat assistant)
stop_lmux "$SRV"
assert_content "$BODY" "ok-from-openai"

echo "==> recipe 1: local healthy -> local answers"
scenario
start_mock 18001 ollama ok
start_mock 18002 openai ok
SRV=$(run_lmux "$CONF")
sleep 1.2
BODY=$(chat assistant)
stop_lmux "$SRV"
assert_content "$BODY" "ok-from-ollama"

scenario
echo "==> recipe 1: unreachable local + healthy (fast cloud fallback)"
start_mock 18002 openai ok
cat >"$CONF" <<EOF
upstream ollama {
    baseurl = "http://${BLACKHOLE_IP}:11434/v1"
    apikey = ""
}
upstream openai {
    baseurl = "http://127.0.0.1:18002/v1"
    apikey = env.OPENAI_API_KEY
}
public model assistant = priority(
    healthy(ollama["qwen2.5:7b"], 10s),
    openai["gpt-4o-mini"],
)
EOF
SRV=$(run_lmux "$CONF")
ELAPSED=$(chat_elapsed_secs assistant)
stop_lmux "$SRV"
echo "  chat elapsed with healthy + blackhole local: ${ELAPSED}s"
python3 - <<PY
elapsed = float("${ELAPSED}")
if elapsed > 5.0:
    raise SystemExit(f"expected healthy skip to cloud in under 5s, got {elapsed}s")
PY
if [[ "${RUN_SLOW_TIMING:-}" == "1" ]]; then
  echo "==> recipe 1: unreachable local without healthy (~3s dial timeout)"
  cat >"$CONF" <<EOF
upstream ollama {
    baseurl = "http://${BLACKHOLE_IP}:11434/v1"
    apikey = ""
}
upstream openai {
    baseurl = "http://127.0.0.1:18002/v1"
    apikey = env.OPENAI_API_KEY
}
public model assistant = priority(
    ollama["qwen2.5:7b"],
    openai["gpt-4o-mini"],
)
EOF
  SRV=$(run_lmux "$CONF")
  SLOW=$(chat_elapsed_secs assistant)
  stop_lmux "$SRV"
  echo "  chat elapsed without healthy: ${SLOW}s"
  python3 - <<PY
slow = float("${SLOW}")
if slow < 2.0 or slow > 6.0:
    raise SystemExit(f"expected ~3s dial failover without healthy, got {slow}s")
PY
fi

scenario
echo "==> recipe 2: one GPU invoke fail -> other GPU"
CONF="$TMP/recipe2.conf"
start_mock 18011 gpu-nvidia fail
start_mock 18012 gpu-amd ok
start_mock 18013 openai ok
cat >"$CONF" <<EOF
upstream gpu-nvidia {
    baseurl = "http://127.0.0.1:18011/v1"
    apikey = ""
}
upstream gpu-amd {
    baseurl = "http://127.0.0.1:18012/v1"
    apikey = ""
}
upstream openai {
    baseurl = "http://127.0.0.1:18013/v1"
    apikey = env.OPENAI_API_KEY
}
public model assistant = priority(
    random(
        healthy(gpu-nvidia["qwen2.5:7b"], 10s),
        healthy(gpu-amd["qwen2.5:7b"], 10s),
    ),
    openai["gpt-4o-mini"],
)
EOF
SRV=$(run_lmux "$CONF")
sleep 1.2
BODY=$(chat assistant)
stop_lmux "$SRV"
assert_content "$BODY" "ok-from-gpu-amd"

scenario
echo "==> recipe 2: unreachable GPU skipped via healthy"
start_mock 18012 gpu-amd ok
start_mock 18013 openai ok
cat >"$CONF" <<EOF
upstream gpu-nvidia {
    baseurl = "http://${BLACKHOLE_IP}:11434/v1"
    apikey = ""
}
upstream gpu-amd {
    baseurl = "http://127.0.0.1:18012/v1"
    apikey = ""
}
upstream openai {
    baseurl = "http://127.0.0.1:18013/v1"
    apikey = env.OPENAI_API_KEY
}
public model assistant = priority(
    random(
        healthy(gpu-nvidia["qwen2.5:7b"], 10s),
        healthy(gpu-amd["qwen2.5:7b"], 10s),
    ),
    openai["gpt-4o-mini"],
)
EOF
SRV=$(run_lmux "$CONF")
sleep 1.2
ELAPSED=$(chat_elapsed_secs assistant)
stop_lmux "$SRV"
echo "  chat elapsed (one blackhole GPU): ${ELAPSED}s"
python3 -c "e=float('${ELAPSED}'); assert e<5.0, e"

scenario
echo "==> recipe 3: loaded on nvidia"
CONF="$TMP/recipe3.conf"
start_mock 18021 gpu-nvidia ok qwen2.5:7b
start_mock 18022 gpu-amd ok
start_mock 18023 openai ok
cat >"$CONF" <<EOF
upstream gpu-nvidia {
    baseurl = "http://127.0.0.1:18021/v1"
    apikey = ""
}
upstream gpu-amd {
    baseurl = "http://127.0.0.1:18022/v1"
    apikey = ""
}
upstream openai {
    baseurl = "http://127.0.0.1:18023/v1"
    apikey = env.OPENAI_API_KEY
}
public model assistant = priority(
    loaded(
        gpu-nvidia["qwen2.5:7b"],
        gpu-amd["qwen2.5:7b"],
    ),
    random(
        gpu-nvidia["qwen2.5:7b"],
        gpu-amd["qwen2.5:7b"],
    ),
    openai["gpt-4o-mini"],
)
EOF
SRV=$(run_lmux "$CONF")
BODY=$(chat assistant)
stop_lmux "$SRV"
assert_content "$BODY" "ok-from-gpu-nvidia"

echo "==> recipe 3: nothing loaded -> local cold path (not cloud)"
scenario
start_mock 18021 gpu-nvidia ok
start_mock 18022 gpu-amd ok
start_mock 18023 openai ok
SRV=$(run_lmux "$CONF")
BODY=$(chat assistant)
stop_lmux "$SRV"
if echo "$BODY" | grep -q "ok-from-openai"; then
  echo "expected local GPU, got cloud: $BODY" >&2
  exit 1
fi
assert_content "$BODY" "ok-from-gpu"

echo "==> recipe 3: cloud-when-cold variant -> cloud if unloaded"
scenario
start_mock 18021 gpu-nvidia ok
start_mock 18022 gpu-amd ok
start_mock 18023 openai ok
cat >"$CONF" <<EOF
upstream gpu-nvidia {
    baseurl = "http://127.0.0.1:18021/v1"
    apikey = ""
}
upstream gpu-amd {
    baseurl = "http://127.0.0.1:18022/v1"
    apikey = ""
}
upstream openai {
    baseurl = "http://127.0.0.1:18023/v1"
    apikey = env.OPENAI_API_KEY
}
public model assistant = priority(
    loaded(
        gpu-nvidia["qwen2.5:7b"],
        gpu-amd["qwen2.5:7b"],
    ),
    openai["gpt-4o-mini"],
)
EOF
SRV=$(run_lmux "$CONF")
BODY=$(chat assistant)
stop_lmux "$SRV"
assert_content "$BODY" "ok-from-openai"

scenario
echo "==> recipe 4: overrides on forwarded body"
CONF="$TMP/recipe4.conf"
start_mock 18031 ollama ok
start_mock 18032 openai ok
cat >"$CONF" <<EOF
upstream ollama {
    baseurl = "http://127.0.0.1:18031/v1"
    apikey = ""
}
upstream openai {
    baseurl = "http://127.0.0.1:18032/v1"
    apikey = env.OPENAI_API_KEY
}
model local-chat = override(
    ollama["qwen2.5:7b"],
    {
        "temperature" => 0.7,
        "max_tokens" => 4096,
    },
)
public model assistant = priority(
    healthy(local-chat, 10s),
    openai["gpt-4o-mini"],
)
EOF
SRV=$(run_lmux "$CONF")
sleep 1.2
BODY=$(chat assistant)
stop_lmux "$SRV"
assert_content "$BODY" "ok-from-ollama"
STATS=$(mock_stats 18031)
python3 -c "import json,sys; s=json.load(sys.stdin); assert s['last_body'].get('temperature')==0.7; assert s['last_body'].get('max_tokens')==4096" <<<"$STATS"

scenario
echo "==> recipe 5: classify -> senior"
CONF="$TMP/recipe5.conf"
start_mock 18041 classifier classifier-dev
start_mock 18042 junior ok
start_mock 18043 senior ok
start_mock 18044 architect ok
cat >"$CONF" <<EOF
upstream classifier-up {
    baseurl = "http://127.0.0.1:18041/v1"
    apikey = ""
}
upstream junior-up {
    baseurl = "http://127.0.0.1:18042/v1"
    apikey = ""
}
upstream senior-up {
    baseurl = "http://127.0.0.1:18043/v1"
    apikey = ""
}
upstream openai {
    baseurl = "http://127.0.0.1:18044/v1"
    apikey = env.OPENAI_API_KEY
}
model classifier = classifier-up["classifier-model"]
model junior = junior-up["junior-model"]
model senior = senior-up["senior-model"]
model architect = openai["architect-model"]
public model assistant = classify(
    classifier,
    {
        "routine administrative tasks" => junior,
        "software development" => senior,
        "complex architectural decisions" => architect,
    },
    senior,
)
EOF
SRV=$(run_lmux "$CONF")
BODY=$(chat assistant)
stop_lmux "$SRV"
assert_content "$BODY" "ok-from-senior"

echo "==> recipe 5: classifier failure -> fallback senior"
scenario
start_mock 18041 classifier classifier-fail
start_mock 18042 junior ok
start_mock 18043 senior ok
start_mock 18044 architect ok
SRV=$(run_lmux "$CONF")
BODY=$(chat assistant)
stop_lmux "$SRV"
assert_content "$BODY" "ok-from-senior"

scenario
echo "==> recipe 6: assistant-private does not call cloud"
CONF="$TMP/recipe6.conf"
start_mock 18051 classifier classifier-dev
start_mock 18052 junior ok
start_mock 18053 senior ok
start_mock 18054 openai ok
cat >"$CONF" <<EOF
upstream classifier-up {
    baseurl = "http://127.0.0.1:18051/v1"
    apikey = ""
}
upstream junior-up {
    baseurl = "http://127.0.0.1:18052/v1"
    apikey = ""
}
upstream senior-up {
    baseurl = "http://127.0.0.1:18053/v1"
    apikey = ""
}
upstream openai {
    baseurl = "http://127.0.0.1:18054/v1"
    apikey = env.OPENAI_API_KEY
}
model classifier = classifier-up["classifier-model"]
model junior = junior-up["junior-model"]
model senior = senior-up["senior-model"]
public model assistant-private = classify(
    classifier,
    {
        "routine administrative tasks" => junior,
        "software development" => senior,
    },
    senior,
)
public model assistant-cloud = openai["gpt-4o"]
EOF
SRV=$(run_lmux "$CONF")
BODY=$(chat assistant-private)
stop_lmux "$SRV"
assert_content "$BODY" "ok-from-senior"
CLOUD_CHAT=$(python3 -c "import json,urllib.request; print(json.load(urllib.request.urlopen('http://127.0.0.1:18054/mock/stats'))['requests'])")
if [[ "$CLOUD_CHAT" != "0" ]]; then
  echo "expected cloud upstream 18054 to receive 0 chat completions, got $CLOUD_CHAT" >&2
  exit 1
fi

scenario
echo "==> recipe 1: streaming via healthy local"
start_mock 18061 ollama stream
start_mock 18062 openai ok
cat >"$CONF" <<EOF
upstream ollama {
    baseurl = "http://127.0.0.1:18061/v1"
    apikey = ""
}
upstream openai {
    baseurl = "http://127.0.0.1:18062/v1"
    apikey = env.OPENAI_API_KEY
}
public model assistant = priority(
    healthy(ollama["qwen2.5:7b"], 10s),
    openai["gpt-4o-mini"],
)
EOF
SRV=$(run_lmux "$CONF")
sleep 1.2
STREAM=$(curl -sf "http://127.0.0.1:19991/v1/chat/completions" \
  -H 'Content-Type: application/json' \
  -d '{"model":"assistant","messages":[{"role":"user","content":"hello"}],"stream":true}')
stop_lmux "$SRV"
assert_content "$STREAM" "stream-from-ollama"

echo "All cookbook integration checks passed."