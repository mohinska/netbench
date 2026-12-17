# Матриця тестових сценаріїв

Кожен рядок пов’язує workload і вимогу з [traffic-profiles.md](traffic-profiles.md) з traffic pattern, інструментом,
метриками та очікуваним результатом. Виміряне — у [results/experiments.md](results/experiments.md).

Як читати колонки:

- **Очікуваний результат**: за яким спостереженням вимога вважається виконаною (або яку поведінку тест має показати).
  Числові пороги без посилання на джерело — наші *(припущення)*.
- **Стан**: **прогнано** (є результат), **частково** (прогін показує лише симптом чи аналог), **план** (тест описаний,
  але на цьому testbed його виконати не можна, з причиною).
- Сценарії `*.yaml` лежать у `scenarios/`, профілі мережі й скрипти — у `testbed/`.

## Покриття категорій тестування

| Категорія | Тести |
|---|---|
| Throughput | `iperf3-streams`, `bandwidth-limit`, `iperf3-incast` |
| Latency | `osu-sync` (+ `delay.sh`), `http-tail` |
| Congestion | `iperf3-incast` + `smallbuf.sh`, `http-tail` + `lossy.sh`; `oversub-*` (прогнано, [mixed-oversub.csv](results/mixed-oversub.csv)) |
| Load balancing | `testbed/ecmp.py` |
| Failure recovery | `testbed/failover.py`; `oversub-all` на одному uplink (прогнано) |
| Mixed workloads | `mixed-*`; `testbed/mixed.py` (`oversub-*`, прогнано) |

## 1. AI/HPC backend

| Requirement | Traffic pattern | Інструмент | Метрики | Очікуваний результат | Стан і сценарій |
|---|---|---|---|---|---|
| Bandwidth | Довгі flows між двома leaf, 1–8 паралельних | iperf3 | Throughput / capacity | ≥ 90 % capacity вузького лінка | прогнано: `iperf3-streams`, `bandwidth-limit` |
| Base latency | Ping-pong малими повідомленнями | OSU `osu_latency` | Latency, µs | Росте на величину доданого RTT, не більше | прогнано: `osu-sync` (+ `delay.sh 5`) |
| Tail latency and jitter | Синхронний all-to-all 64 КіБ | OSU `osu_alltoall` | Середній час collective; потрібен P99/P50 | Близький до idle; один повільний flow не розтягує крок | частково: OSU друкує лише середнє |
| Loss and reordering | Будь-який flow під 1 % втрат | iperf3 + ping | Retransmits/s, probe loss | Retransmits різко ростуть проти baseline; lossless-fabric такого не допускає | частково: `demo-loss` + `lossy.sh 1` (TCP, не RoCEv2) |
| Burst / incast | N→1, N = 1…5, одночасний старт | iperf3 | Goodput, retransmits, RTT | Goodput не колапсує з ростом N | прогнано: `iperf3-incast` + `smallbuf.sh` |
| Path balance (ECMP) | 1–8 довгих flows між leaf | iperf3 -P, лічильники uplinks | Max-Mean Ratio по uplinks | Наближається до 1 з ростом кількості flows; hash лише по IP дає 2,0 | прогнано: `testbed/ecmp.py` |
| Link failure | 8 довгих flows під час відмови uplink | iperf3 -i 0.1, таблиця маршрутів | Час reroute, найдовша пауза flow, throughput | Втрата carrier: < 1 с без пауз. Тиха відмова: обмежена BGP hold time (9 с) плюс TCP backoff | прогнано: `testbed/failover.py` |
| Isolation | All-to-all поряд із bulk | OSU + iperf3 | Isolation ratio = alone / together | ≥ 0,8 *(припущення)*; [16] бачив 0,2–1,0 | прогнано: `mixed-ai-storage`; `oversub-ai-storage`: MPI latency ×5.4, ratio 0.19 — **ціль не досягнута** (на FIFO-черзі без QoS і ECN це очікувано, це знахідка) |

## 2. Frontend / HTTP

| Requirement | Traffic pattern | Інструмент | Метрики | Очікуваний результат | Стан і сценарій |
|---|---|---|---|---|---|
| Base latency | Request/response 2 КБ на чистій мережі, помірний rate | wrk2 | p50 | Близький до idle RTT плюс обробка сервера | прогнано: `http-tail` (clean, 500 req/s) |
| Tail latency and jitter | Request/response 2 КБ, сталий rate, 3 кроки | wrk2 | p50/p95/p99, p99/p50 | p99/p50 ≤ 3 на чистій мережі *(припущення)* | прогнано: `http-tail` |
| Loss and reordering | Те саме під 1 % втрат | wrk2 + `lossy.sh 1` | p99/p50 | Хвіст відривається до retransmission timeout (≥ 200 мс) [3] | прогнано: `http-tail` + `lossy.sh 1` |
| Burst / incast | Fan-out запиту на N серверів, відповіді разом | wrk2 + агрегатор | p99 проти N | p99 не росте стрибком з N | план: потрібен сервіс-агрегатор |
| Isolation | HTTP поряд з bulk і all-to-all на спільних uplinks | wrk2 + iperf3 + OSU | Isolation ratio p99 | ≥ 0,5 без QoS *(припущення)* | прогнано: `mixed-ai-frontend`; `oversub-ai-frontend`: ratio p99 1.00 — **ціль досягнута**; `oversub-frontend-storage`: req/s ×0.17 — **ціль не досягнута** (FIFO-черга без QoS) |
| Link failure | HTTP під час відмови uplink | wrk2 + відмова uplink | p99, помилки | Немає помилок; хвіст не довший за reroute | план: відмову виміряно лише на TCP flows |

## 3. Distributed storage

| Requirement | Traffic pattern | Інструмент | Метрики | Очікуваний результат | Стан і сценарій |
|---|---|---|---|---|---|
| Bandwidth | Паралельні bulk-передачі | iperf3 -P | Throughput / capacity | ≥ 90 % capacity | прогнано: `iperf3-streams` |
| Base latency | Малі read/write операції через storage-мережу | fio / `rados bench` + ping | p50 | Мережа додає лише µs–sub-ms до шляху сховища | план: потрібне сховище |
| Burst / incast | Synchronized striped read: N→1 | iperf3 (наближення) | Goodput проти N, retransmits | Без колапсу; [6] бачив колапс після ≈ 7 серверів | частково: `iperf3-incast` + `smallbuf.sh`, без synchronized reads |
| Loss and reordering | Bulk під 1 % втрат | iperf3 + ping | Retransmits, goodput | Втрати видно як retransmits | частково: `demo-loss` + `lossy.sh 1` |
| Tail latency | Читання блоку з N серверів | fio / `rados bench` | p99 часу операції | Час блоку близький до байти / line rate | план: потрібне сховище |
| Path balance, link failure | Довгі flows між leaf | як в AI/HPC | як в AI/HPC | як в AI/HPC | прогнано: `ecmp.py`, `failover.py` |
| Isolation | Bulk поряд з all-to-all чи HTTP | iperf3 + інші | Throughput alone / together | Зберігає більшість bandwidth: bulk забирає чергу в інших, а не навпаки *(припущення)* | прогнано: `oversub-ai-storage` (bulk 0.98 від alone), `oversub-frontend-storage` (0.98) |

## 4. Cloud-native

| Requirement | Traffic pattern | Інструмент | Метрики | Очікуваний результат | Стан і сценарій |
|---|---|---|---|---|---|
| Base latency (hop) | Один RPC між двома сервісами | wrk2 | p50 | Мережа — менша частина часу hop [9] | частково: `http-tail` (один hop) |
| Tail latency and jitter | Call graph із fan-out і глибиною | DeathStarBench + wrk2 | p99 наскрізь проти fan-out | p99 росте з fan-out [8]; ціль — межа SLA запиту | план: потрібен DeathStarBench, 6 хостів і спільний CPU замалі |
| Loss and reordering | RPC під 1 % втрат | wrk2 + `lossy.sh 1` | p99/p50 | Як у frontend: таймаут додається до хвоста | частково: `http-tail` + `lossy.sh 1` |
| Burst / incast | Паралельні RPC-відповіді (fan-out) до сервісу-агрегатора | DeathStarBench + wrk2 | p99 проти fan-out | Без стрибка таймаутів від черг агрегатора | план: потрібен DeathStarBench |
| Isolation | RPC поряд з bulk | wrk2 + iperf3 | Isolation ratio p99 | ≥ 0,5 *(припущення)* | прогнано: `oversub-frontend-storage`, req/s ×0.17, p99 4 мс → 50 с (поправка wrk2 на coordinated omission) — **ціль не досягнута** (FIFO-черга без QoS) |
| Link failure | Call graph RPC під час відмови uplink | DeathStarBench / wrk2 + відмова uplink | p99, error rate | Немає відмов запитів; хвіст обмежений часом reroute | план: відмову виміряно лише на TCP flows |

## 5. Virtualized applications

Testbed не має гіпервізора: хости — контейнери. Тому прямі тести цього класу — **план**; на testbed перевірено лише
те, що не залежить від віртуалізації.

| Requirement | Traffic pattern | Інструмент | Метрики | Очікуваний результат | Стан і сценарій |
|---|---|---|---|---|---|
| Bandwidth | Одне TCP-з’єднання VM → VM | iperf3 -P 1 / netperf | Throughput / NIC | ≥ 90 % NIC; у [20] без offload лише близько 5 Gbit/s | план: дві VM на двох хостах |
| Base і tail latency | Request/response VM → VM | netperf TCP_RR / sockperf | p50, p99, p99.9 | p99.9 не на порядок більше за p50 *(припущення)* | план |
| Isolation (noisy neighbor) | Друга VM на тому ж хості шле малі пакети з високим rate | iperf3 -u -l 64 + request/response | p99 і loss жертви | Жертва не втрачає пакетів [21] | план |
| Path balance (overlay) | Багато flows між двома хостами через VXLAN | iperf3, лічильники uplinks | Max-Mean Ratio | Як без overlay, якщо UDP source port залежить від внутрішнього flow [23] | частково: `ecmp.py` з hash лише по IP показує, що буде без цього |
| Loss (MTU) | Великі пакети крізь overlay | `ping -M do` | Втрати великих кадрів | Немає: underlay MTU вміщує encapsulation [23] | план |
| Live migration | Migration VM під навантаженням | hypervisor + ping 10 мс | Downtime, throughput сервісу | Downtime десятки–сотні мс [22] | план |

## 6. Mixed workloads

Uplinks — вузьке місце: `UPLINK_RATE=200mbit` (два uplinks, разом ≈ 400 Mbit/s), три джерела на трьох різних хостах із
трьома різними отримувачами. Запуск і порівняння: `testbed/mixed.py`.

| Комбінація | Що перевіряється | Інструмент | Метрики | Очікуваний результат | Стан і сценарій |
|---|---|---|---|---|---|
| AI/HPC + storage | Performance isolation, поділ bandwidth | OSU + iperf3 | MPI latency, Gbit/s | MPI latency росте в рази, bulk майже не втрачає | прогнано: `oversub-ai-storage`, MPI ×5.4, bulk 0.98 ✓ |
| AI/HPC + frontend | Два latency-sensitive класи | OSU + wrk2 | MPI latency, p99 | Обидва близькі до alone: разом не заповнюють uplinks | прогнано: `oversub-ai-frontend`, p99 1.00, MPI не гірше ✓ |
| Frontend + storage | Short flows проти bulk у спільній черзі | wrk2 + iperf3 | p50/p99, Gbit/s | p99 росте, bulk майже не втрачає | прогнано: `oversub-frontend-storage`, req/s 2000 → 336, p99 4 мс → 50 с (поправка wrk2 на coordinated omission) |
| Усі три | Поведінка під сумарним навантаженням | усі | усі вище | Latency-sensitive деградують найбільше | прогнано: `oversub-all`, MPI ×6.3, req/s ×0.18, bulk 0.96 ✓ |
| Усі три на одному uplink | Resilience: половина capacity | усі + `ip link set down` | усі вище | Bulk ≈ половина, latency ще гірша; жоден workload не зупиняється | прогнано: `mixed.py` (`all-one-uplink`), bulk 0.47, MPI ×9.7 ✓ |

## 7. Умови валідації самого PoC

Вони не перевіряють вимогу; вони перевіряють, що verdict демо відповідає умові, яку задали ми самі. Результати:
[results/validation.md](results/validation.md).

| Умова | Як задана | Очікуваний verdict | Прогін |
|---|---|---|---|
| Clean | `clean.sh` з `demo-loss.yaml` (обмежено 300 Mbit/s; необмежений flow насичує лінк) | no bottleneck | `demo-clean`, `-2`, `-3` |
| Packet loss | `lossy.sh 1` з `demo-loss.yaml` | network (loss / retransmits) | `demo-loss` |
| Bandwidth limit | `UPLINK_RATE=200mbit oversub.sh` з `bandwidth-limit.yaml` | bandwidth | `bandwidth-limit` |
| Network delay | `delay.sh 5` з `demo-loss.yaml`, baseline з чистого прогону | network (RTT) | `demo-delay` |
| CPU saturation | `cpu-saturation.yaml` (stress-ng поряд з обмеженим flow) | host cpu | `cpu-saturation` |

## 8. Чого demo не перевіряє

- **Lossless transport (PFC, RoCEv2)** та його режими відмов: на testbed немає RDMA.
- **Абсолютні значення** (400 Gbit/s на GPU, latency рівня µs): лінки 1 Gbit/s, хости й маршрутизатори ділять один CPU.
- **Поведінка на боці комутатора** (заповнення буферів, лічильники ECN/PFC): крім байтів по uplinks, збираються лише
  метрики хостів.
- **Dual-homing**: хости підключені одним лінком.
- **Віртуалізація, справжнє сховище та call graphs мікросервісів**: тести описані вище як **план**.
- **QoS**: черги за класами не налаштовувались, тому isolation показує поведінку однієї спільної FIFO-черги.
