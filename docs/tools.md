# Порівняння інструментів

Які інструменти відтворюють [traffic profiles](traffic-profiles.md), що вони міряють, де не дотягують і чому
деякі поширені інструменти не використані.

## Load generators

| Інструмент | Що відтворює | Метрики | Сильні сторони | Обмеження | Де використано |
|---|---|---|---|---|---|
| [OSU Micro-Benchmarks](https://mvapich.cse.ohio-state.edu/benchmarks/) поверх MPI | AI/HPC: point-to-point і collectives (`osu_latency`, `osu_bw`, `osu_alltoall`) | Latency і bandwidth для кожного розміру повідомлення; середня latency кожного collective | Стандартний набір для порівняння реалізацій MPI та interconnects; sweep по розмірах повідомлень вбудований | Тут працює на CPU через TCP: без GPU та RDMA, тому абсолютні числа не відповідають реальним training-кластерам | Synchronized communication, mixed workloads |
| [wrk2](https://github.com/giltene/wrk2) | Frontend / HTTP: request-response із фіксованою частотою | Request rate, latency p50/p95/p99 (HdrHistogram) | Постійний request rate (`-R`); latency рахується від запланованого часу надсилання, тому немає coordinated omission | Точність latency близько ±1 мс; лише HTTP; проєкт позначений як експериментальний | HTTP load, mixed workloads |
| [iperf3](https://github.com/esnet/iperf) | Bulk TCP: storage-like і фоновий трафік, паралельні flows | Throughput, TCP retransmits, середній RTT; вивід у JSON (`-J`) | Простий, зручний для скриптів, паралельні streams (`-P`) | Лише bulk-передача: без логіки реплікації та striped reads. До 3.16 усі streams ділять один thread і одне ядро | Передача між двома вузлами, паралельні flows, bandwidth limit, storage-like трафік |
| ping | RTT probe поряд із навантаженням | RTT, probe loss | Є всюди; міряє шлях, поки йде інший трафік | ICMP, один probe за інтервал: пропускає сплески коротші за секунду | Кожен сценарій (probe агента) |
| [stress-ng](https://github.com/ColinIanKing/stress-ng) | Навантаження CPU хоста | — (лише навантаження; CPU читає агент) | Контрольоване насичення CPU з відомою відповіддю | Це не мережевий трафік; використано лише щоб створити випадок CPU-limit | Валідація CPU saturation |

## Мережеві умови

| Інструмент | Що робить | Обмеження | Де використано |
|---|---|---|---|
| [tc netem](https://man7.org/linux/man-pages/man8/tc-netem.8.html) | Delay з jitter і correlation, loss (з correlation), duplication, corruption, reordering | Діє лише на egress, тому лінк обмежується з обох кінців (`testbed/profiles/lib.sh`); точність обмежена гранулярністю таймерів ядра | Контрольовані faults, валідація delay і loss |
| `ip link set down`, `netem loss 100%` | Відмова лінка з втратою carrier і «тиха» відмова без неї | Відмовляє віртуальний veth, а не оптика чи порт комутатора | `testbed/failover.py`, `testbed/mixed.py` |
| [tc tbf](https://man7.org/linux/man-pages/man8/tc-tbf.8.html) / [htb](https://man7.org/linux/man-pages/man8/tc-htb.8.html) | Обмеження bandwidth (tbf: одна швидкість на інтерфейс; htb: класи з окремими швидкостями) | Лише egress; розмір burst змінює короткочасну поведінку | Bandwidth limit, швидкості лінків testbed |

## Не використані

| Інструмент | Чому ні |
|---|---|
| [GPCNeT](https://github.com/netbench/GPCNET) | Його congestion test має запускатися щонайменше на 95 % вузлів системи; з 6 хостами результат не має сенсу. Використано лише як метод: спершу baseline, потім той самий тест із congestor-трафіком — так побудовані наші mixed-сценарії. |
| [fio](https://github.com/axboe/fio) по мережевому сховищу | Потребує storage-сервера (NFS, iSCSI чи Ceph) у testbed, а швидкість диска домішалася б до мережевих ефектів. Bulk flows iperf3 наближають мережеву сторону сховища. |
| [netperf](https://github.com/HewlettPackard/netperf) | Перетинається з iperf3 (throughput), а також із ping та OSU (request-response latency). Один інструмент на задачу тримає парсери та звіти малими. |
| [sockperf](https://github.com/Mellanox/sockperf) | Той самий перетин, що й у netperf: socket latency покривають ping та OSU. |

## Як ці workloads бенчмаркають на практиці

Номери джерел — зі списку в [traffic-profiles.md](traffic-profiles.md#джерела); опубліковані результати вимірювань
наведені там у таблицях вимог.

| Клас | Чим міряють | Що саме міряють | Заміна в цьому проєкті | Що заміна втрачає |
|---|---|---|---|---|
| AI/HPC | MLPerf Training, NCCL tests, OSU Micro-Benchmarks | Time to train; bus bandwidth і latency collectives | OSU поверх MPI, TCP | GPU, RDMA, lossless fabric |
| Frontend / HTTP | wrk2 (сталий request rate); production-трейси partition/aggregate [3] | Percentiles latency під заданим навантаженням | wrk2 проти nginx | Fan-out на багато workers |
| Distributed storage | `rados bench` у Ceph (write / seq / rand, за замовчуванням об’єкти 4 МБ і 16 потоків); fio; MLPerf Storage (чи встигає сховище годувати accelerators під час training) | Throughput і latency операцій сховища | iperf3 bulk | Реплікація, striped reads, диски |
| Cloud-native | DeathStarBench, навантаження подає wrk2; [9] | Наскрізний tail latency call graph | wrk2 проти одного сервісу | Fan-out і глибина графа |
| Virtualized apps | netperf між VM [21]; 4-байтні ping поверх TCP [20]; TCP/UDP throughput і Badabing [19]; SPECweb під live migration [22] | Throughput і latency між VM, noisy neighbor, downtime міграції | iperf3 і wrk2 між контейнерами | Гіпервізор, vSwitch, overlay, міграція |

## Наявні бенчмарки та системи діагностики

Інструменти вище лише генерують навантаження. Нижче — наявні способи відповісти на питання «чи достатньо добра
мережа і чи винна саме вона?». Кожна клітинка взята з джерела в першій колонці; джерело, яке ми не змогли
прочитати, у таблиці не вказане.

| Система | На яке питання відповідає | Що їй потрібно | Чого вона не каже |
|---|---|---|---|
| [MLPerf Training](https://arxiv.org/abs/1910.01500) | За скільки вся система натренує модель до цільової якості (time to train) | Повна training-система; у звіті перелічені вузли, accelerators, storage та interconnect | Одне наскрізне число: мережа є частиною опису системи, а не окремим результатом |
| [NCCL tests](https://github.com/NVIDIA/nccl-tests) | Чи коректні collectives NCCL і наскільки швидкі (bus bandwidth) | NVIDIA GPU та CUDA | README не обіцяє способу з'ясувати, чи повільний результат — це мережа чи хост |
| [perftest](https://github.com/linux-rdma/perftest) | Bandwidth і latency RDMA-операцій між двома хостами, для тюнінгу HW/SW | RDMA-пристрої (libibverbs) на клієнті та сервері | «Not designed to emulate any real application traffic» (README §4) |
| [Pingmesh](https://conferences.sigcomm.org/sigcomm/2015/pdf/papers/p139.pdf) (Microsoft, SIGCOMM 2015) | Чи спричинена проблема з latency застосунку мережею; де виникають drops і latency | Агент на **кожному** сервері, плюс контролер і pipeline аналізу даних | Latency і drop rate з probes; навантаження не генерує |
| [007](https://www.usenix.org/system/files/conference/nsdi18/nsdi18-arzani.pdf) (Microsoft, NSDI 2018) | Який лінк загубив пакет конкретного TCP flow | Агент на хості; відповіді traceroute від комутаторів; без змін у мережі | Лише packet drops |
| [NetBouncer](https://www.usenix.org/system/files/nsdi19-tan.pdf) (Microsoft, NSDI 2019) | Який пристрій чи лінк відмовляє, включно з gray failures | Probing-агенти на серверах; комутатори, що пересилають IP-in-IP | Лише non-transient packet loss |
| [RFC 8239](https://www.rfc-editor.org/rfc/rfc8239.html) (IETF, Informational, 2017): методика, за якою працює комерційна валідація мережі | Line rate, buffering, microburst, head-of-line blocking, incast (stateful і stateless) на фізичному обладнанні дата-центру | Ізольована лабораторна установка; DUT має щонайменше 9 портів (§2.3); тестовий трафік не можна пускати в продакшн (§7) | Лише characterization комутатора контрольованим трафіком; реальних traffic patterns і поведінки застосунків не відтворює |

**Комерційні тестери.** Комерційна валідація мережі (Spirent, Keysight та інші) генерує трафік на апаратних портах і міряє фізичний комутатор за методиками на кшталт RFC 8239. Сам RFC ми прочитали повністю. Назви datasheet вендорів у пошуку вказують, що такі пакети під RFC 8239 існують, але самі datasheet прочитати не вдалося (PDF не відкрився, сторінка Spirent перенаправляє на рекламну сторінку), тому тверджень про конкретні продукти тут немає.

**Чому це питання важливе.** Pingmesh повідомляє, що близько 50 % проблем, які виглядають як «мережеві» в
дата-центрах Microsoft, мережею не спричинені (§1).

**Де тут netbench.** Бенчмарки (MLPerf, NCCL tests, perftest) міряють, наскільки щось швидке. Комерційні тестери перевіряють комутатор у лабораторії. Системи діагностики
(Pingmesh, 007, NetBouncer) працюють у продакшні й шукають несправності в мережі. netbench стоїть між ними і набагато
менший за обидва типи: він генерує трафік класу workload, порівнює метрики хостів з idle baseline і каже, яке
обмеження проявляється: bandwidth, CPU хоста чи мережа. Йому не потрібен доступ до комутаторів і спеціальне залізо,
і з тієї самої причини він не може локалізувати fault усередині мережі.

## Підводні камені

- **Версія iperf3:** перевіряйте, що `iperf3 --version` ≥ 3.16. У старіших версіях усі streams ділять одне ядро, тож
  на високих швидкостях вузьким місцем стає сам load generator.
- **Open-loop проти closed-loop:** wrk2 тримає request rate фіксованим. Closed-loop інструмент сповільнюється, коли
  сповільнюється сервер, і ховає tail latency.
- **netem на одному кінці:** обмеження лише на боці відправника лишає зворотний шлях (ACK) чистим. Наші profiles
  обмежують обидва кінці кожного лінка.
- **MPI поверх TCP:** результати OSU показують communication pattern, а не RDMA-продуктивність MPI-бібліотеки.

## Джерела

- DeathStarBench і wrk2: [Social Network README](https://github.com/delimitrou/DeathStarBench/blob/master/socialNetwork/README.md)
- `rados bench`: [Ceph rados(8)](https://docs.ceph.com/en/latest/man/8/rados/)
- fio: [README](https://github.com/axboe/fio/blob/master/README.rst)
- MLPerf Storage: [сторінка MLCommons](https://mlcommons.org/benchmarks/storage/)

- Multi-threading в iperf3 3.16: [ESnet iperf3 FAQ](https://software.es.net/iperf/faq.html),
  [ESnet release news](https://es.net/news-and-publications/esnet-news/2024/esnet-releases-new-version-of-iperf-network-performance-measurement-tool)
- Rate і запис latency у wrk2: [wrk2 README](https://raw.githubusercontent.com/giltene/wrk2/master/README.md)
- Визначення бенчмарків OSU: [LLNL OMB page](https://software.llnl.gov/benchmarks/71_omb/omb.html),
  [MVAPICH benchmarks](https://mvapich.cse.ohio-state.edu/benchmarks/)
- Опції netem і поведінка на egress: [tc-netem(8)](https://man7.org/linux/man-pages/man8/tc-netem.8.html)
- Вимога GPCNeT до масштабу: [GPCNET README](https://github.com/netbench/GPCNET); стаття:
  S. Chunduri et al., *GPCNeT: Designing a Benchmark Suite for Inducing and Measuring Contention in HPC
  Networks*, SC19 ([doi:10.1145/3295500.3356215](https://doi.org/10.1145/3295500.3356215))
