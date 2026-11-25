### results/idle.jsonl (21 failed opens left out)

| variant / case | N | paint median | paint p90 | min | max | script or attach median |
|---|---|---|---|---|---|---|
| ui / first | 1 | 119 ms | 119 ms | 119 | 119 | 68 ms |
| ui / idle | 11 | 43 ms | 102 ms | 13 | 107 | 14 ms |
| webview / first | 1 | 293 ms | 293 ms | 293 | 293 | 260 ms |
| webview / idle | 8 | 521 ms | 2790 ms | 285 | 2790 | 470 ms |

| variant / case | app open | helpers open | total open | app closed | helpers closed | total closed |
|---|---|---|---|---|---|---|
| ui / first | 105 MB | 0 MB | 105 MB | 104 MB | 0 MB | 104 MB |
| ui / idle | 49 MB | 0 MB | 53 MB | 51 MB | 0 MB | 53 MB |
| webview / first | 90 MB | 78 MB | 168 MB | 90 MB | 22 MB | 112 MB |
| webview / idle | 56 MB | 77 MB | 132 MB | 58 MB | 26 MB | 83 MB |

Raw paint times (ms, in run order):

- ui / first: 119
- ui / idle: 45, 80, 46, 38, 33, 102, 107, 43, 39, 13, 39
- webview / first: 293
- webview / idle: 366, 301, 675, 285, 350, 2790, 806, 831

