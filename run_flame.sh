#!/usr/bin/env bash

set -u
cd "$(dirname "$0")"
mkdir -p results/prof
run() { # mode kind seconds reps
  local mode=$1 kind=$2 sec=$3 reps=$4
  ./bin/server -mode $mode -file results/counter.dat -addr :8080 >/dev/null 2>&1 &
  local SP=$!
  sleep 0.7
  if [ $kind = cpu ]; then
    curl -s "localhost:8080/debug/pprof/profile?seconds=$sec" -o results/prof/$mode.cpu.pb.gz &
  else
    curl -s "localhost:8080/debug/wallprof?seconds=$sec" -o results/prof/$mode.wall.folded &
  fi
  local P=$!
  sleep 0.5
  for i in $(seq $reps); do echo "[$mode/$kind]" $(./bin/client -clients 10 -n 10000); done
  wait $P
  kill $SP; wait $SP 2>/dev/null
}
# in-memory прогін триває ~2 с, тому для достатньої кількості семплів повторюємо 4 рази поспіль
run mem  cpu  10 4
run mem  wall 10 4
run disk cpu  23 1
run disk wall 23 1
ls -la results/prof
