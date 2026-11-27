#!/usr/bin/env python3
"""pprof -traces -> folded stacks (для flamegraph.pl)."""
import re, subprocess, sys
pb, out = sys.argv[1], sys.argv[2]
txt = subprocess.run(["go","tool","pprof","-traces","bin/server",pb],capture_output=True,text=True).stdout
agg = {}
for blk in txt.split("-----------+-------------------------------------------------------\n")[1:]:
    lines = [l for l in blk.splitlines() if l.strip()]
    if not lines: continue
    m = re.match(r"\s*([\d.]+)(ms|s|us)\s+(.*)", lines[0])
    if not m: continue
    v = float(m.group(1)) * {"s":1000,"ms":1,"us":0.001}[m.group(2)]  # у мс
    frames = [m.group(3).strip()] + [l.strip() for l in lines[1:]]
    frames = [re.sub(r"\s*\(inline\)$","",f) for f in frames]
    frames.reverse()  # корінь -> листок
    key = ";".join(frames)
    agg[key] = agg.get(key,0)+v
with open(out,"w") as f:
    for k,v in agg.items(): f.write(f"{k} {round(v)}\n")
