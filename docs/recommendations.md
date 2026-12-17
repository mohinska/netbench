# Рекомендації: які вимоги перевіряти першими і як

Це те, що проєкт виснував про оцінювання мережі дата-центру для п’яти класів workload. **Факти** посилаються на
джерело з [traffic-profiles.md](traffic-profiles.md) або на прогін у [results/](results/experiments.md); **припущення**
позначені. Для кожної вимоги названо тест із [test-matrix.md](test-matrix.md), який її перевіряє, і те, чого демо
показати не змогло.

## 1. Пріоритетний набір тестів

Один список для всієї мережі. Порядок: спершу те, що критичне для найбільшої кількості класів і відтворюється без
спеціального заліза. Кожен тест описаний у [матриці](test-matrix.md); порядок — наша оцінка *(припущення)*.

| P | Тест | Для кого критично | Як запустити | Мережа проходить, якщо | Що дав testbed |
|---:|---|---|---|---|---|
| 1 | Чистий baseline і tail latency під сталим навантаженням | AI/HPC, frontend, cloud-native, virtualized | `http-tail`, `osu-sync` | p99/p50 малий і повторюється | p99/p50 ≈ 2; розкид між прогонами треба знати заздалегідь |
| 2 | Чутливість до втрат | AI/HPC, frontend, storage | `http-tail` + `lossy.sh 1` | Втрат у fabric немає; хвіст не відривається | 1 % втрат: p99/p50 1.8 → 318 |
| 3 | Mixed під oversubscription: latency-sensitive поряд з bulk | frontend, virtualized | `testbed/mixed.py` | Isolation ratio p99 близький до 1 | Під oversubscription (uplinks 200 Mbit/s): MPI ×5.4 поряд з bulk, HTTP 2000 → 336 req/s, bulk 0.98 |
| 4 | Відмова uplink: з втратою carrier і тиха | AI/HPC | `testbed/failover.py` | Жоден flow не стоїть довше за бюджет workload | Carrier: без пауз. Тиха: паузи 13.8 с при hold 9 с |
| 5 | Incast N→1 | AI/HPC, frontend, storage | `iperf3-incast` + `smallbuf.sh` | Goodput не падає з ростом N | Колапсу немає до 5 відправників |
| 6 | Баланс ECMP | AI/HPC | `testbed/ecmp.py` | Max-Mean Ratio близький до 1 | 8 flows: 1.00 (до 1.50); hash по IP: 2.00 |
| 7 | Throughput і масштабування з flows | AI/HPC | `iperf3-streams`, `bandwidth-limit` | ≥ 90 % capacity вузького лінка | Виконано, крім 1 Gbit/s на VM macOS |
| 8 | Mixed при втраченій половині capacity | усі, хто ділить fabric | `testbed/mixed.py` (`all-one-uplink`) | Жоден workload не зупиняється, деградація пропорційна | Ніхто не зупинився; bulk ×0.47 (пропорційно), MPI latency ×9.7 проти alone |

Далі — тести, яким потрібна інша інфраструктура: noisy neighbor і live migration (гіпервізор), fan-out по call graph
(DeathStarBench), synchronized striped reads (сховище), lossless-поведінка (RDMA, PFC).

## 2. Порядок перевірки за класами

Пріоритет взято з підсумкової матриці `traffic-profiles.md` (критична = порушення ламає мету workload).

### AI/HPC backend (мета: час завершення ітерації)

| # | Requirement | Чому першою | Тест | Стан доказів |
|---|---|---|---|---|
| 1 | Loss and reordering | Collective чекає найповільнішу передачу, а loss recovery в RoCE достатньо дорогий, щоб її зупинити [11][13] | `demo-loss.yaml` + `lossy.sh` (лише чутливість до втрат) | Факт (джерела). Демо не може перевірити lossless fabric. Жодне джерело не дає значення SLA; межі втрат — наше прочитання орієнтирів |
| 2 | Tail latency collective | Найповільніший flow задає тривалість кроку [4]; у публічних хмарах хвіст далеко від медіани [15] | `osu-sync.yaml`; для P99/P50 потрібні дані по ітераціях, яких OSU не друкує | Факт щодо механізму; **числового target у прочитаних джерелах немає** |
| 3 | Burst / incast і path balance | Мікросплески AlltoAll і кілька великих flows, що хешуються на той самий лінк [4][5] | `iperf3-incast.yaml`, `testbed/ecmp.py` | Факт (джерела). Колапсу не показано; перекіс ECMP **відтворено** |
| 4 | Bandwidth і link failure | Near line rate під час bursts; access-лінки в продакшні відмовляють щомісяця [5] | `iperf3-streams.yaml`, `bandwidth-limit.yaml`, `testbed/failover.py` | Факт (джерела); bandwidth перевірено на 1 Gbit/s, відмову виміряно |
| 5 | Isolation | Трафік навчання має йти власною fabric [4][5]; інші задачі на спільній HPC-мережі сильно змінюють час виконання [12] | `mixed-ai-storage.yaml`, `netbench compare`; `testbed/mixed.py` (`oversub-ai-storage`) | Факт щодо дизайну; прогін на access-лінку (`mixed-ai-storage`) непереконливий, але під oversubscription (`oversub-ai-storage`, 3 повтори) у спільній FIFO-черзі MPI latency зросла ×5.4 (ratio 0.19) поряд із bulk (0.98) |

### Frontend / HTTP (мета: p99 latency запиту)

| # | Requirement | Чому першою | Тест | Стан доказів |
|---|---|---|---|---|
| 1 | Loss and reordering | Коротка відповідь — це кілька пакетів, тому одна втрата означає таймаут, набагато довший за дедлайн [3] | `http-tail.yaml` + `lossy.sh 1` | **Факт, відтворено** на двох машинах ([results](results/experiments.md#1-результати-одним-поглядом)) |
| 2 | Tail latency | Жорсткі task-дедлайни всередині SLA запиту [3]; fan-out перетворює рідкісний повільний сервер на частий повільний запит [8] | `http-tail.yaml` (p99/p50 на кожному rate) | Факт (джерела); виміряти можна, значення SLA для порівняння немає |
| 3 | Burst / incast | Навіть малі відповіді від багатьох workers губляться, коли long flows тримають чергу [3] | не тестувалось (один клієнт wrk2) | Факт (джерела) |
| 4 | Isolation | Короткі flows не мають стояти в черзі за bulk flows [3] | `mixed-ai-frontend.yaml`; `testbed/mixed.py` (`oversub-frontend-storage`, `oversub-ai-frontend`) | Факт щодо механізму; на access-лінку (`mixed-*`) прогони непереконливі, під oversubscription `oversub-ai-frontend` зберіг ratio p99 1.00, а `oversub-frontend-storage` на спільній FIFO-черзі впав з 2000 до 336 req/s (ratio 0.17, p99 4 мс → 50 с із поправкою wrk2 на coordinated omission) |

### Distributed storage (мета: goodput без колапсу)

| # | Requirement | Чому першою | Тест | Стан доказів |
|---|---|---|---|---|
| 1 | Burst / incast і втрати на synchronized reads | Throughput колапсує вже після кількох серверів на комутаторі з малим буфером [6] | `iperf3-incast.yaml` | Факт (джерела); **не відтворено** з до 5 відправниками bulk TCP |
| 2 | Bandwidth | Реплікація і recovery ділять мережу, а час recovery визначає ризик втрати даних [7] | `iperf3-streams.yaml` | Рекомендація вендора |
| 3 | Хвіст читання блоку | Читання блоку таке повільне, як його найповільніший сервер, і один таймаут домінує в ньому [6] | тесту немає (iperf3 дає throughput) | Факт; лише арифметика; **значення SLA немає** |

### Cloud-native (мета: хвіст наскрізного запиту)

Tail latency критична [8]; base latency та isolation важливі [9]; решта п'ять рядків (loss, bandwidth, incast, ECMP, link failure) — наша оцінка *(припущення)*.
Нативних прогонів мікросервісів (call graphs) немає: клас вивчено теоретично, а на testbed один HTTP-сервіс (`http-tail`, `oversub-frontend-storage`) служить наближенням для одного RPC hop, втрат і конкуренції з bulk. *Припущення:* те, що справджується для loss і queueing у frontend, діє на кожному hop.

### Virtualized applications (мета: передбачувана performance кожної VM)

| # | Requirement | Чому першою | Тест | Стан доказів |
|---|---|---|---|---|
| 1 | Isolation (noisy neighbor) | VM з високим packet rate переповнює спільну чергу NIC і губить пакети сусідів [21] | друга VM з малими пакетами (план) | Факт (джерела); потрібен гіпервізор |
| 2 | Tail latency | Затримка виникає на хості (CPU, virtual switch), а не в мережі [19][20] | request/response VM → VM, p99.9 (план) | Факт (джерела) |
| 3 | Path balance (overlay) і MTU | Без entropy в UDP source port увесь трафік пари хостів іде одним шляхом [23] | `testbed/ecmp.py` (аналог), `ping -M do` | Факт (специфікація); аналог відтворено |

## 3. Що робити, оцінюючи мережу

1. **Спершу формулюйте вимоги в scale-free формі** (частка line rate, частка втрат, p99/p50, fan-in, isolation ratio).
   Абсолютні числа з джерел (400 Gbit/s на GPU, RTT у µs) на іншу мережу не переносяться. *Факт:* ми змогли відтворити
   лише відношення.
2. **Зніміть чистий baseline до того, як вносити будь-яку умову, і збережіть його.** Постійний fault (delay) невидимий
   для baseline, знятого після його внесення: наш прогін із delay давав «no bottleneck», поки не взяли baseline чистого
   прогону.
3. **Не читайте ріст RTT як проблему мережі, коли лінк насичений.** Повний лінк сам будує чергу, тому перевірка
   насичення має йти першою. Вона працює лише тоді, коли вказана capacity — це те, що шлях справді віддає: на нашій
   другій машині shaper 1 Gbit/s давав менше, і чергу списали на мережу.
4. **Не довіряйте поодиноким значенням біля порогу.** На незмінній чистій мережі один прогін випадково перетнув поріг
   CPU. Вимагайте, щоб умова трималася в повторах.
5. **Перевіряйте, яким інтерфейсом іде навантаження.** MPI на UCX розкидав трафік і на management-мережу та подвоїв
   заявлений bandwidth, доки його не прив'язали до data-інтерфейсу.
6. **Для втрат дивіться на хвіст, а не на середнє.** При 1 % втрат медіанна latency запиту змінилася менш ніж удвічі, а
   p99 виріс приблизно у сто разів чи більше.
7. **Відмову оцінюйте по кожному flow.** Сумарний throughput майже не змінився, хоча 5–7 з 8 flows стояли понад 13 с.
8. **Перевіряйте і тиху відмову, не лише вимкнення інтерфейсу.** Вимкнення маршрутизатор бачить одразу (0.03 с), а
   лінк, що мовчки губить пакети, — лише по BGP hold timer (6.8–8.4 с). Щоб було швидше, потрібен BFD чи коротші
   таймери *(припущення: не перевірялось)*.
9. **Перевіряйте ECMP hash і entropy flows.** Hash лише по IP або overlay зі сталим зовнішнім port кладуть увесь трафік
   пари хостів на один шлях.

## 4. На що цей проєкт відповісти не може

- Чи виконує мережа вимогу lossless transport для RoCE-навчання (тут немає RDMA, PFC чи 400G).
- Як поводяться ECMP і відмова на апаратних комутаторах: тут hashing і reroute виконує ядро Linux та FRR.
- Будь-який числовий SLA для tail latency, base latency та isolation: джерела дають виміряні діапазони, а не пороги.
- Cloud-native на реальному call graph (DeathStarBench) і virtualized (гіпервізор, noisy neighbor, live migration): ці тести описані, але не виконані; для cloud-native прогнано лише ingress-частину (`http-tail`, `oversub-frontend-storage`).
