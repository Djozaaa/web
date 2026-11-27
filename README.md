# Web-counter (Go)
Збірка: `go build -o bin/server ./server && go build -o bin/client ./client`
Сервер: `bin/server -mode mem|disk [-file counter.dat] [-addr :8080]`
Клієнт: `bin/client -clients 10 -n 10000`
Виміри: `./run_bench.sh` → results/bench.tsv. Профілі: `./run_flame.sh` → results/prof/.
Flame Graph: `python3 tools_fold.py X.cpu.pb.gz X.cpu.folded; flamegraph.pl X.cpu.folded > X.cpu.svg`
