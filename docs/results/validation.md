# Валідація PoC

Чи дає демо очікуваний verdict для умови, яку ми задали самі? Кожен рядок — справжній прогін на testbed із
containerlab, збережений як fixture у `testdata/runs/<run>` (переаналізувати: `netbench analyze`). Пороги — це
стартові значення з `internal/analyze`, під ці прогони їх **не** підганяли.

## Очікуване проти виміряного

| Умова | Як задана | Очікувано | Виміряно | Прогін |
|---|---|---|---|---|
| Clean | `clean.sh`, `demo-loss.yaml` (один flow, обмежений 300 Mbit/s) | no bottleneck | no bottleneck (RTT p99 0.14 мс, 0 retrans/s, CPU 14 %) | `demo-clean` |
| Packet loss | `lossy.sh 1`, той самий сценарій | network (loss) | **network**: 39 retrans/s проти 0, RTT p99 0.71 мс проти 0.16 мс (×4.5); називає *Loss and reordering* | `demo-loss` |
| Bandwidth limit | `UPLINK_RATE=200mbit oversub.sh`, `bandwidth-limit.yaml` | bandwidth | **bandwidth**: 0.20 Gbit/s = 99 % capacity; RTT p99 30 мс (черга, пояснена насиченням) | `bandwidth-limit` |
| Насичений лінк | `clean.sh`, `iperf3-streams.yaml` (1/2/4/8 streams) | bandwidth | **bandwidth** на всіх чотирьох кроках при 0.99 Gbit/s | `streams-clean` |
| Network delay | `delay.sh 5`, той самий сценарій | network (RTT) | нічого з власним baseline прогону (delay уже в ньому); **network** з baseline чистого прогону (RTT p99 20.3 мс проти 0.17 мс) | `demo-delay` + `demo-clean` |
| CPU saturation | `cpu-saturation.yaml`: `stress-ng --cpu 16` на відправнику, flow обмежений 300 Mbit/s | host cpu | **host cpu** (найзавантаженіше ядро 100 %, throughput 30 % capacity) | `cpu-saturation` |

До правила насичення той самий необмежений сценарій на чистій мережі давав «network» (RTT p99 ×15–37 від queueing на
1 Gbit/s). Правило насичення це виправило.

## Розкид чистого baseline

Три прогони тієї самої чистої умови (`demo-loss.yaml`, `clean.sh`), більше нічого не змінювали:

| Прогін | Baseline RTT p99 | RTT p99 кроку | Крок / baseline | Найзавантаженіше ядро p99 | Retrans/s | Verdict |
|---|---:|---:|---:|---:|---:|---|
| `demo-clean` | 0.169 мс | 0.139 мс | 0.82 | 14 % | 0.0 | no bottleneck |
| `demo-clean-2` | 0.161 мс | 0.148 мс | 0.92 | **92 %** | 0.1 | **host cpu** |
| `demo-clean-3` | 0.194 мс | 0.277 мс | 1.43 | 15 % | 0.4 | no bottleneck |

- **Відношення RTT** гуляло від 0.82 до 1.43 на незмінній мережі. Поріг — 2, тож запас справжній, але невеликий, а при
  RTT менше мілісекунди одна шумна секунда може зрушити p99 на десятки відсотків. В інших прогонах те саме правило
  спрацьовувало на чистих прогонах (`http-clean` крок 2, ×3.5; `mixed-ai-alone`).
- **CPU** один раз дав хибний «host cpu» (92 % проти порогу 90 %) без жодного stress. Хости й маршрутизатори ділять один
  CPU, тож softirq маршрутизатора чи сам агент можуть на секунду заповнити ядро. Verdict правила CPU — це підказка, а не
  знахідка.
- **Throughput** (обмежений) і **retransmits** були стабільні.

Що це означає для демо: умови loss (retransmits ×39), bandwidth (99 % capacity) і delay (×120 проти чистого baseline)
далеко за межами розкиду; правила відношення RTT та відсотка CPU близько до своїх порогів ненадійні. Повтори нижче
перевіряють, як часто verdicts тримаються.

## Повторні прогони

По п'ять повторів кожної умови через `testbed/bench.sh 5`, на другій машині (macOS, VM OrbStack, arm64). Прогони вище
зроблені на Linux; порівнюйте між ними відношення, а не абсолютні значення. Один рядок на крок прогону — у
[repeats.csv](repeats.csv) (`python3 testbed/bench-summary.py results/bench docs/results/repeats.csv`). Значення —
медіана (мін.–макс.).

| Умова | Очікувано | Verdict як очікувано | Числа |
|---|---|---|---|
| Clean, `demo-loss` | no bottleneck | 5 з 5 | RTT p99 0.13 мс (0.11–0.19); retrans 0/s (0–0.2); найзавантаженіше ядро 10 % (5–27) |
| Loss 1 %, `demo-loss` | network | 5 з 5 | retrans 40/s (33–42); RTT p99 1.49 мс (0.23–4.12) |
| Bandwidth 200 Mbit/s | bandwidth | 5 з 5 | 0.199 Gbit/s (0.198–0.199) |
| Delay, baseline з чистого прогону того самого повтору | network | 5 з 5 | RTT p99 27 мс (26–27.4) |
| CPU saturation | host cpu | 5 з 5 | найзавантаженіше ядро 100 % |
| HTTP clean, 3 request rates | no bottleneck | 15 з 15 | при 500 req/s: p99/p50 2.3 (2.1–17.2) |
| HTTP loss 1 %, 3 request rates | network | 15 з 15 | при 500 req/s: p99/p50 149 (98–204) |
| Необмежені flows на чистому лінку 1 Gbit/s (`iperf3-incast`, черга 20 ms, 1–5 відправників, 3 повтори) | bandwidth | **0 з 12: усі прочитані як «network»** | сумарно 0.75–0.86 Gbit/s |

Що додають повтори:

- **Хибний verdict на другій машині.** Обмежений лінк 1 Gbit/s віддає там лише 0.75–0.86 Gbit/s, нижче порогу
  0.9 × capacity, тому правило насичення мовчить, а черга (RTT p99 5–30 мс проти близько 0.2 мс) читається як проблема
  мережі. На Linux той самий одиночний flow досягав 0.99 Gbit/s. Правило насичення працює лише тоді, коли `capacity`
  відповідає тому, що шлях може віддати. Ні `capacity`, ні поріг не міняли, щоб це приховати.
- **Retransmits — стабільний сигнал втрат.** RTT p99 під втратами інколи лишався на рівні baseline.
- **Один чистий HTTP-прогін мав довгий хвіст** (p99 35.7 мс, p99/p50 17.2) і все одно дав «no bottleneck».

## Що не провалідовано

- **Probe loss.** Агент пінгує раз на секунду, тож у baseline на 10 с близько десяти probes; один загублений — це 10 %.
  `demo-loss` мав 5 % загублених probes у baseline під lossy-профілем і 3 % на кроці: втрати було видно лише через
  retransmits.
- **CPU як справжнє обмеження.** `stress-ng` тут не сповільнює iperf3 (fair scheduler, а на 1 Gbit/s потрібно менше
  одного ядра). Прогін показує, що симптом виявляється, а не що CPU обмежує throughput.
- **Isolation і MPI.** Одиничний `osu-sync` та access-link прогони `mixed-*` не повторювались; сценарії під oversubscription (`oversub-*` у `testbed/mixed.py`, включно з OSU all-to-all) прогнано по 3 повтори на умову ([experiments.md](experiments.md#6-mixed-workloads-під-oversubscription-testbedmixedpy)).
