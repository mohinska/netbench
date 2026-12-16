# Матриця тестових сценаріїв

Кожен рядок починається з **вимоги** з [traffic-profiles.md](traffic-profiles.md) і каже, чи може демо її перевірити
і як. PoC — це демонстрація: він перевіряє лише те, що видно з метрик хостів і віртуального leaf-spine на 1 Gbit/s.
Усе інше перелічене з причиною, щоб було ясно, чого демо не доводить.

Як читати колонки:

- **Видно з хоста**: метрика, яку збирає демо і яка зміниться, якщо вимогу порушено.
  Збираються: throughput і TCP retransmits з iperf3, RTT і loss з ping, лічильники `/proc` кожного хоста (CPU, TCP/IP, інтерфейс), CPU Docker-хоста.
- **Scale-free тест**: форма вимоги, що не залежить від 400 Gbit/s чи заліза рівня µs
  (частка line rate, частка втрат, відношення tail/median, fan-in, slowdown ratio).
- **Демо покриває**: **так** (прогін може це показати), **частково** (лише симптом), **ні** (названо причину).
- **Сценарій**: файл у `scenarios/`. Мережеві умови беруться з `testbed/profiles/`. Результати прогонів — у [results/experiments.md](results/experiments.md); справжні прогони збережені як fixtures у `testdata/runs/`.

## 1. Вимоги → тести

Пріоритети взяті з підсумкової матриці `traffic-profiles.md`. Перелічені лише критичні вимоги та ті, яких демо може торкнутися.

### AI/HPC backend

| Requirement (пріоритет) | Видно з хоста | Scale-free тест | Демо покриває | Чому / обмеження | Сценарій |
|---|---|---|---|---|---|
| Loss and reordering (критична) | TCP retransmits, ping loss | Ріст retransmits і probe loss відносно baseline під внесеними втратами (`lossy.sh`) | частково | Справжня вимога — lossless RoCEv2 fabric (PFC); TCP поверх netem показує чутливість до втрат, а не lossless-поведінку | `demo-loss.yaml` + `lossy.sh 1` (прогнано) |
| Tail latency and jitter (критична) | Середня latency OSU; ping RTT p99 проти baseline | P99/P50 latency collective (орієнтовний діапазон у [traffic-profiles.md](traffic-profiles.md)) | частково | OSU друкує лише середнє, тому p99/p50 collective немає; прогін із delay показує, що середнє росте разом із доданим RTT | `osu-sync.yaml` (прогнано, clean і `delay.sh 5`) |
| Burst / incast (критична) | Ріст RTT, retransmits при N відправниках в одного отримувача | Fan-in до 5 відправників на одного отримувача; частка goodput лінка отримувача | частково | Немає PFC. Прогони показують queueing і, з короткою чергою, retransmits, але не колапс комутатора з малим буфером | `iperf3-incast.yaml`, `smallbuf.sh` (прогнано) |
| Path balance, ECMP (критична) | — (потрібні лічильники по uplinks) | Max-Mean Ratio по двох uplinks до spine, близький до 1 | ні | Агент читає лише лічильники хостів; лічильники leaf і spine не збираються (беклог B2) | — |
| Bandwidth (критична) | Throughput iperf3 проти `capacity` | Throughput як частка line rate | так | 1 Gbit/s замість 400 Gbit/s; перевіряється частка, а не число. Насичений лінк читається як «bandwidth», також під `tbf` 200 Mbit/s | `iperf3-streams.yaml`, `bandwidth-limit.yaml` (прогнано) |
| Link failure (критична) | Throughput і RTT під час відмови uplink | Частка throughput, що лишається після відключення одного з двох uplinks | ні | Жоден profile поки не вимикає лінк (беклог B2); на testbed немає dual-ToR | — |
| Isolation (важлива) | Latency OSU, поки працює bulk iperf3 | Isolation ratio = alone / together (орієнтир [16]: 0.2–1.0) | частково | `netbench compare` дає відношення, але черга росла, а жоден workload не втратив throughput чи MPI latency, чого лінк 1 Gbit/s не пояснює; shaper не тримає 1 Gbit/s строго, тому результат лише орієнтовний | `mixed-ai-storage.yaml` + `mixed-ai-alone.yaml` + `mixed-storage-alone.yaml` (прогнано) |

### Distributed storage

| Requirement (пріоритет) | Видно з хоста | Scale-free тест | Демо покриває | Чому / обмеження | Сценарій |
|---|---|---|---|---|---|
| Loss and reordering (критична для synchronized reads) | TCP retransmits, throughput | Падіння goodput проти повторно переданих байтів (орієнтир у [traffic-profiles.md](traffic-profiles.md)) | частково | iperf3 bulk, без striped read; показує ціну втрат лише на довгих flows | `demo-loss.yaml` + `lossy.sh 1` (прогнано) |
| Burst / incast (критична) | Throughput flows N→1, retransmits | Кількість серверів до колапсу goodput; росте з per-port буфером | частково | Колапсу немає до 5 відправників, навіть із чергою, вкороченою до розміру burst; [6] мав більше серверів, менші буфери та synchronized reads | `iperf3-incast.yaml`, `smallbuf.sh` (прогнано) |
| Tail latency (важлива) | Час передачі фіксованого обсягу | Час передачі / ідеальний час (байти ÷ line rate), target ≈ 1 | ні | iperf3 звітує throughput, а не час кожного блоку | — |
| Bandwidth (важлива) | Throughput iperf3 | Частка line rate з паралельними flows | так | — | `iperf3-streams.yaml` (прогнано) |

### Frontend / HTTP

| Requirement (пріоритет) | Видно з хоста | Scale-free тест | Демо покриває | Чому / обмеження | Сценарій |
|---|---|---|---|---|---|
| Tail latency (критична) | wrk2 p50/p95/p99 | p99/p50 на кожному кроці request rate | так | Немає fan-out масштабу Facebook | `http-tail.yaml` (прогнано) |
| Loss and reordering (критична) | p99 запиту і TCP retransmits | Роздування p99 під внесеними втратами | так | Відтворено: при 1 % втрат хвіст відривається від медіани ([results](results/experiments.md)), як і каже [3] | `http-tail.yaml` + `lossy.sh 1` (прогнано) |
| Burst / incast (критична) | p99 під fan-in | p99 проти кількості паралельних клієнтів | ні | Один клієнт wrk2; connections і request rate змінюються по кроках, але multi-client fan-in немає | — |
| Isolation (критична) | HTTP p99 з AI/HPC-трафіком на того самого отримувача | Isolation ratio для HTTP p99 | частково | Поряд з all-to-all черга росла, але жоден workload не втратив throughput (див. isolation для AI/HPC) | `mixed-ai-frontend.yaml` + `mixed-ai-alone.yaml` + `mixed-frontend-alone.yaml` (прогнано) |

### Cloud-native

Вивчено теоретично (proposal). Демо нічого з цього прямо не покриває; wrk2 проти одного сервісу — лише наближення одного hop.
Tail latency критична [8]; base latency та isolation важливі [9]; решта п'ять рядків (loss, bandwidth, incast, ECMP, link failure) — наша оцінка у вихідному документі.

## 2. Сценарії з proposal → вимоги

| Сценарій | Інструменти | Які вимоги зачіпає | Файл сценарію |
|---|---|---|---|
| Передача між двома вузлами | iperf3 + ping | Bandwidth, base latency; baseline для всього | `iperf3-streams.yaml` (перший крок) |
| Паралельні flows | iperf3 + ping | Bandwidth, масштабування з кількістю flows | `iperf3-streams.yaml`, `iperf3-incast.yaml` |
| Synchronous communication | OSU поверх MPI | Latency, bandwidth, all-to-all для AI/HPC | `osu-sync.yaml` |
| HTTP load | wrk2 | Tail latency і loss для frontend | `http-tail.yaml` |
| Controlled faults | tc netem + ping | Loss and reordering (`lossy.sh`), base latency (`delay.sh`) | `demo-loss.yaml`, `osu-sync.yaml` |
| Bandwidth limit | tc tbf + iperf3 | Bandwidth | `bandwidth-limit.yaml` (`UPLINK_RATE=200mbit oversub.sh`) |
| AI/HPC + frontend (mixed) | OSU + wrk2 | Isolation | `mixed-ai-frontend.yaml` |
| AI/HPC + storage-like (mixed) | OSU + iperf3 | Isolation, поділ bandwidth | `mixed-ai-storage.yaml` |

## 3. Умови валідації (чи працює сам PoC)

Вони не перевіряють вимогу; вони перевіряють, що verdict демо відповідає умові, яку задали ми самі.
Очікувані та виміряні результати: [results/validation.md](results/validation.md).

| Умова | Як задана | Очікуваний verdict | Прогін |
|---|---|---|---|
| Clean | `clean.sh` з `demo-loss.yaml` (обмежено 300 Mbit/s; необмежений flow насичує лінк) | no bottleneck | `demo-clean`, `-2`, `-3` |
| Packet loss | `lossy.sh 1` з `demo-loss.yaml` | network (loss / retransmits) | `demo-loss` |
| Bandwidth limit | `UPLINK_RATE=200mbit oversub.sh` з `bandwidth-limit.yaml` | bandwidth | `bandwidth-limit` |
| Network delay | `delay.sh 5` з `demo-loss.yaml`, baseline з чистого прогону | network (RTT) | `demo-delay` |
| CPU saturation | `cpu-saturation.yaml` (stress-ng поряд з обмеженим flow) | host cpu | `cpu-saturation` |

## 4. Чого демо не перевіряє (підсумок)

- **Lossless transport (PFC, RoCEv2)** та його режими відмов: на testbed немає RDMA.
- **Абсолютні значення** (400 Gbit/s на GPU, latency рівня µs): лінки 1 Gbit/s, хости й маршрутизатори ділять один CPU.
- **Поведінка на боці комутатора** (заповнення буферів, баланс по лінках, лічильники ECN/PFC): збираються лише метрики хостів.
- **Link failure і dual-homing**: жоден profile поки не вимикає лінк.
- **Справжнє сховище та call graphs мікросервісів**: iperf3 лише замінник bulk flow; cloud-native — теорія.
- **Строго дотримана швидкість лінка**: у ручній перевірці shaper `tbf` пропустив mixed-пару понад 1 Gbit/s, тому результати конкуренції орієнтовні.
