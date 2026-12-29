#!/usr/bin/env bash
# Two computers paired for real: two Linux containers with a network between
# them, each running the program as an ordinary user. The main computer sends
# a file, runs a command on the helper, fetches the result, is asked before a
# download, and cuts the pairing. A third one that does not know the code is
# turned away. Needs Docker; used by the job pair in test.yml.
set -euo pipefail
cd "$(dirname "$0")/../.."
out=$(mktemp -d)
CGO_ENABLED=0 go build -o "$out/axonport" .
chmod 755 "$out" "$out/axonport"
net=pairtry-$$
docker network create "$net" >/dev/null
cleanup() {
  code=$?
  if [ $code -ne 0 ]; then
    for n in helper main stranger; do echo "== log of $n"; docker exec "$n" sh -c 'cat /home/u/run.log; ls -la /home/u/.config/axonport 2>&1' || true; done
  fi
  docker rm -f helper main stranger >/dev/null 2>&1 || true
  docker network rm "$net" >/dev/null 2>&1 || true
}
trap cleanup EXIT
for n in helper main stranger; do
  extra=()
  [ "$n" = main ] && extra=(-p 127.0.0.1:19192:9192)
  docker run -d --name "$n" --hostname "$n" --network "$net" -v "$out:/opt/ax:ro" "${extra[@]}" ubuntu:24.04 sleep infinity >/dev/null
  docker exec "$n" useradd -m u
done
as() { local n=$1; shift; docker exec -u u -e HOME=/home/u -w /home/u "$n" "$@"; }
ax() { local n=$1; shift; docker exec -u u -e HOME=/home/u -w /home/u "$n" /opt/ax/axonport "$@"; }

# up waits until the program on that computer has started.
up() { for i in $(seq 60); do as "$1" test -s /home/u/.config/axonport/window.key && return; sleep 0.5; done; echo "$1 did not start"; return 1; }
as helper sh -c 'mkdir -p /home/u/work && AXONPORT_NAME=helper-box nohup /opt/ax/axonport --headless > /home/u/run.log 2>&1 &'
up helper
ax helper helper on /home/u/work
code=$(ax helper helper code | grep -o '[0-9]\{3\} [0-9]\{3\}' | tr -d ' ')
hip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' helper)
fp=$(as helper cat /home/u/.config/axonport/pair/self.pem | openssl x509 -outform der | sha256sum | cut -c1-10)
id=other-$fp
token=$(head -c 64 /dev/urandom | base64 | tr -dc A-Za-z0-9 | head -c 40)
var=AXONPORT_TOKEN_OTHER_$(echo "$fp" | tr a-z A-Z)
docker exec -u u -e HOME=/home/u -w /home/u -e AXONPORT_NAME=main-box -e "$var=$token" -e AXONPORT_MCP_LISTEN=0.0.0.0:9192 main sh -c 'mkdir -p /home/u/here && echo "from main" > /home/u/here/in.txt && nohup /opt/ax/axonport --headless > /home/u/run.log 2>&1 &'
docker exec -u u -e HOME=/home/u -w /home/u stranger sh -c 'nohup /opt/ax/axonport --headless > /home/u/run.log 2>&1 &'
up main
up stranger

echo "== a computer with a wrong code is turned away"
wrong=$([ "$code" = 111111 ] && echo 222222 || echo 111111)
if as stranger mkdir -p /home/u/x && ax stranger helper pair "$hip" "$wrong" /home/u/x; then echo "paired with a wrong code"; exit 1; fi

echo "== pairing, with yes on the helper"
as main sh -c "/opt/ax/axonport helper pair $hip $code /home/u/here > /home/u/pair.log 2>&1 &"
for i in $(seq 20); do ax helper helper status | grep -q main-box && break; sleep 0.5; done
ax helper helper yes
for i in $(seq 20); do as main grep -q "$id" /home/u/pair.log && break; sleep 0.5; done
as main cat /home/u/pair.log

mcp() {
  curl -sS --noproxy 127.0.0.1 --max-time "${2:-30}" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
    -d "$1" "http://127.0.0.1:19192/$id/mcp" || true
}
call() { mcp "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"$1\",\"arguments\":$2}}" "${3:-30}"; }
for i in $(seq 40); do mcp '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | grep -q run_command && break; sleep 0.5; done

echo "== about the helper"
call about_computer '{}' | tee /dev/stderr | grep -q helper-box
echo "== send, run, fetch"
call send_files '{"paths":["in.txt"]}' | grep -q '\\"files\\": 1'
call run_command '{"command":"cat in.txt > out.txt; echo escaped > /home/u/escape.txt; ls /home/u > list.txt; echo done"}' | tee /dev/stderr | grep -q '\\"done\\"'
if as helper test -e /home/u/escape.txt; then echo "a job wrote outside its folder"; exit 1; fi
call fetch_files '{"paths":["out.txt"]}' | grep -q '\\"files\\": 1'
[ "$(as main cat /home/u/here/out.txt)" = "from main" ]
echo "== a download is asked about on the main computer, and nobody answers"
call run_command '{"command":"pip install requests"}' 4 >/dev/null || true
if ax helper helper status | grep -q 'pip install'; then echo "the download ran without a yes"; exit 1; fi
echo "== stop a long job from the helper's terminal"
call run_command '{"command":"sleep 300","wait_seconds":1}' >/dev/null
ax helper helper stop
ax helper helper status | grep -q 'stopped'
echo "== cut off from the main computer"
ax main helper forget "$fp"
if ax helper helper status | grep -q 'main-box'; then echo "the helper still knows the main computer"; exit 1; fi
echo "all good"
