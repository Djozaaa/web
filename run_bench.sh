#!/usr/bin/env bash
# Запуск вимірювань для обох режимів: 1, 2, 5, 10 клієнтів × 10K викликів.
set -u
cd "$(dirname "$0")"
mkdir -p results
OUT=results/bench.tsv
echo -e "mode\tclients\ttotal\tseconds\trps\tfinal\tstatus" > $OUT
for mode in mem disk; do
  ./bin/server -mode $mode -file results/counter.dat -addr :8080 >/dev/null 2>&1 &
  SP=$!
  sleep 0.7
  for c in 1 2 5 10; do
    line=$(./bin/client -clients $c -n 10000)
    echo -e "$mode\t$line" | tee -a $OUT
  done
  kill $SP; wait $SP 2>/dev/null
done
