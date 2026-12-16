# Traffic profiles і вимоги навантажень дата-центру до мережі

Цей документ описує чотири класи workload дата-центру: який у них трафік (*profile*) і що їм потрібно від мережі
(*requirements*, у формі SLA). Вимоги є головним результатом проєкту: з них побудовані матриця тестових сценаріїв
та експерименти. PoC-утиліта лише показує, як частину з них можна перевірити за метриками хостів.

Стан: структуру частини з вимогами погоджено, усі чотири класи заповнені за джерелами (прочитані нами напряму,
2026-12). Найслабша частина — cloud-native: для bandwidth, incast, ECMP і link failure жодне прочитане джерело не
міряє мікросервіси напряму, тому в цих рядках наведено суміжні факти та нашу оцінку *(припущення)*. Число, для якого
джерело не називає порогу, лишене як `TODO` або позначене як наше прочитання, а не вгадане. Частина з profiles
спирається на літературу. Виміряні на нашому testbed результати додано після експериментів (T15): див. «Що показав
testbed» перед джерелами.

## Підсумок: що кожному класу потрібно від мережі

Пріоритет: **критична** = порушення ламає мету workload; **важлива** = погіршує досягнення мети;
`—` = не стосується або другорядна; `TODO` = ще не оцінена. Деталі, цільові значення та джерела — у розділах класів.

| Requirement | AI/HPC backend | Frontend / HTTP | Distributed storage | Cloud-native |
|---|---|---|---|---|
| Мета | Час завершення ітерації | p99 latency запиту | Goodput без throughput collapse | Хвіст наскрізного запиту |
| Bandwidth | **критична** | — | важлива | — *(припущення)* |
| Base latency | важлива | важлива | важлива | важлива |
| Tail latency and jitter | **критична** | **критична** | важлива | **критична** |
| Loss and reordering | **критична** | **критична** | **критична** (synchronized reads) | важлива |
| Burst / incast tolerance | **критична** | **критична** | **критична** | важлива *(припущення)* |
| Path balance (ECMP) | **критична** | — | важлива | — *(припущення)* |
| Isolation від іншого трафіку | важлива | **критична** | важлива | важлива |
| Поведінка при link failure | **критична** | важлива *(припущення)* | важлива | важлива *(припущення)* |

## Метод

### Вимоги

Вимога пов'язує мету workload з тим, що має забезпечити мережа:

**мета → механізм (чому мережа на неї впливає) → вимога.**

Вхідними даними є profile (наступний підрозділ): він пояснює, *чому* вимога має саме таке значення. Кожен клас
описаний тими самими вісьмома вимогами:

1. **Bandwidth:** sustained і peak на хост.
2. **Base latency:** без навантаження, малі повідомлення.
3. **Tail latency and jitter:** під навантаженням.
4. **Loss and reordering.**
5. **Burst / incast tolerance:** ступінь fan-in, який мережа має витримати.
6. **Path balance:** поведінка ECMP для кількох великих flows.
7. **Isolation:** наскільки інший трафік може шкодити цьому (пов'язано з експериментами mixed workload).
8. **Поведінка при link failure.**

Вимога, яка не стосується класу, позначається `n/a` з поясненням в один рядок.

Кожен клас має таблицю з такими колонками:

| Колонка | Зміст |
|---|---|
| Requirement | Одна з восьми вище |
| Target | Метрика, статистика, **умова навантаження** і поріг, наприклад «p99 RTT при конкурентному bulk-трафіку на 70 % утилізації ≤ k × idle». Target без умови навантаження не є SLA. Умова також прив'язує рядок до експериментів mixed workload. |
| Пріоритет | критична / важлива / `—` (див. підсумок) |
| Механізм → наслідок | Чому мережа впливає на мету і що стається, коли target порушено. Саме ця колонка робить рядок вимогою, а не просто характеристикою. |
| Джерело / статус | Посилання і одне з: *факт* (виміряно в джерелі), *рекомендація вендора*, *припущення* |

Де можливо, targets записані також у **scale-free формі** (частка line rate, частка втрат, відношення
tail/median, ступінь fan-in). Абсолютні значення (Gbit/s, µs) позначені *у масштабі джерела*: testbed на 1 Gbit/s не
може їх відтворити, але може показати scale-free форму. Як саме вимога перевіряється за метриками хостів, описує
матриця тестових сценаріїв, а не цей документ.

### Profile

Кожен клас також описаний за десятьма вимірами:

| Вимір | На яке питання відповідає | Значення |
|---|---|---|
| Direction | Куди йде трафік | North-South (ззовні / назовні), East-West (між серверами) |
| Communication pattern | Хто з ким спілкується | One-to-one, one-to-many, many-to-one, all-to-all |
| Flow count | Скільки одночасних flows і пар src/dst | Мало, багато |
| Load distribution | Наскільки рівно трафік розподілений по хостах і лінках | Uniform, concentrated, hotspot |
| Time structure | Як інтенсивність змінюється в часі | Constant, bursty, periodic, on-off |
| Transfer size | Обсяг даних на одну передачу | Short, long, mixed |
| Synchronization | Чи діють відправники одночасно | Synchronized, asynchronous |
| Bandwidth demand | Яка частка capacity лінка потрібна | Low, moderate, high, near line-rate |
| Latency sensitivity | Що шкодить workload більше | Latency-sensitive, throughput-oriented |
| Loss sensitivity | Скільки коштує один загублений пакет | Loss-sensitive, loss-tolerant |

Кожне значення посилається на джерело зі [списку в кінці](#джерела). Значення з позначкою *припущення* — це наше
міркування з того, як працює workload; жодне джерело зі списку не стверджує його прямо. Експерименти (T15)
перевіряють такі значення першими.

Загальний контекст для всіх класів: у виміряних дата-центрах більшість flows малі (80 % менші за 10 КБ), більшість
байтів припадає на 10 % найбільших flows, а трафік зі стійки має характер ON/OFF із heavy-tailed періодами [1].

## Зведення profiles

| Вимір | AI/HPC backend | Frontend / HTTP | Distributed storage | Cloud-native |
|---|---|---|---|---|
| Direction | East-West [4] | North-South на вході, East-West до кешів за ним [2] | East-West (реплікація) + клієнтська сторона [7] | Переважно East-West *(припущення)* |
| Pattern | All-to-all; ring / tree [4] | One-to-many fan-out, many-to-one відповіді [3] | One-to-many записи [7], many-to-one читання [6] | Деревоподібні call graphs [10] |
| Flow count | Мало (низька ентропія) [4][5] | Багато: сотні peers одночасно [2] | Мало, великі *(припущення)* | Багато *(припущення)* |
| Distribution | Concentrated, нерівномірно по ECMP-шляхах [4][5] | Uniform, load-balanced [2] | Concentrated усередині кластера сховища [2] | Hotspots [10] |
| Time | Periodic, on-off bursts у масштабі мс [4][5] | Безперервно, без on-off [2] | Bursty *(припущення)* | Bursty *(припущення)* |
| Transfer size | Long: 128–512 КБ на повідомлення NIC [4] | Short: запити 2–20 КБ [3] | Long: фонові flows 1–100 МБ [3] | Короткі RPC, heavy tail [17] |
| Synchronization | Synchronized на кожній ітерації [4] | Async між користувачами, synchronized у межах запиту [3] | Synchronized striped reads [6] | Переважно RPC (76 %), 23 % асинхронно через message queues [10] |
| Bandwidth | Near line-rate під час bursts [4][5] | Low на сервер [2] | High [7] | Low–moderate *(припущення)* |
| Latency | Sensitive: крок чекає найповільнішу передачу [4] | Sensitive, tail latency [3][8] | Throughput-oriented [3] | Sensitive, fan-out підсилює хвіст [8][9] |
| Loss | Sensitive: lossless fabric [4] | Sensitive: таймаути на коротких flows [3] | Tolerant у bulk, колапсує під incast [6] | Sensitive *(припущення)* |
| Наш інструмент | OSU поверх MPI | wrk2 | iperf3 (наближення) | Теорія; wrk2 для ingress-частини |

## AI/HPC backend

Розподілене навчання моделей і HPC-задачі. Навчання повторює ітерації; у кожній GPU кілька разів синхронізують
градієнти чи параметри, передаючи великі обсяги даних за мілісекунди [4]. Meta пускає цей трафік окремою backend-мережею;
frontend-мережа несе data ingestion, checkpointing і логування [4].

**Мета:** час завершення ітерації. Крок collective завершується, коли завершилась його найповільніша передача [4].

### Profile

| Вимір | Значення | Джерело |
|---|---|---|
| Direction | East-West, на виділеній backend fabric | [4] |
| Pattern | Залежить від collective: AlltoAll(v) — full mesh із можливим incast; AllReduce — ring або tree (2-to-1 incast для tree); AllGather і ReduceScatter — ring | [4] |
| Flow count | Мало flows із низькою різноманітністю; низька ентропія 5-tuple порівняно з іншим трафіком ДЦ | [4][5] |
| Distribution | Concentrated: через низьку ентропію ECMP-хешування нерівномірне (hash polarization); ECMP «rendered poor performance» | [4][5] |
| Time | On-off у масштабі мілісекунд; повторювані й передбачувані патерни flows; periodic | [4][5] |
| Transfer size | Long: 1–4 МБ на повідомлення GPU, 128–512 КБ на повідомлення NIC | [4] |
| Synchronization | Synchronized: усі GPU обмінюються даними на тих самих кроках кожної ітерації | [4] |
| Bandwidth | Near line-rate: під час burst кожен flow може досягати line rate NIC | [4][5] |
| Latency | Потрібні «high bandwidth and low, predictable latency»; повільна передача затримує весь collective | [4] |
| Loss | Loss-sensitive: backend забезпечує lossless transport (RoCEv2) | [4] |

**Залежить від:** стратегії паралелізму (DDP → AllReduce, FSDP → AllGather / ReduceScatter, розподіл embeddings
→ AlltoAll(v)) [4]; кількості NIC і collective channels, які задають ентропію flows (log(M·N) для AlltoAll, log(M)
для ring collectives) [4]; розміру повідомлення [4]; розміру задачі, який у продакшні здебільшого кратний 8 GPU
(один хост) [4]; часу ітерації *(припущення)*.

**У цьому проєкті:** OSU Micro-Benchmarks поверх MPI (`osu_latency`, `osu_bw`, `osu_alltoall`) на CPU через TCP.
GPU та RDMA немає, лінки 1 Gbit/s, тому ми відтворюємо communication pattern (synchronized collectives, all-to-all,
мало великих flows), а не його масштаб чи lossless transport.

### Вимоги до мережі

| Requirement | Target | Пріоритет | Механізм → наслідок | Джерело / статус |
|---|---|---|---|---|
| Bandwidth | Один NIC 400 Gbit/s на GPU, non-blocking backend (*у масштабі джерела*). Scale-free: bursts досягають ≈100 % швидкості NIC на секунди й десятки секунд; capacity leaf-to-spine ≥ 1:1, тримають 1:1.125, щоб лишити запас на відмову до двох лінків | критична | Кожен flow може досягати line rate NIC під час burst градієнтів, тому нестача проявляється як persistent congestion. На етапі 1:1 у Meta bandwidth AllReduce був нижчим і нестабільним, причиною назвали колізії static routing; додавання capacity (1:2) виправило це ціною 2× вартості мережі | [4] §2.4, §3.2, §6.2; [5] §2.2, §3. Факт |
| Base latency | Низький стабільний RTT без навантаження відносно baseline. Meta виміряла ≈22 µs без навантаження (*у масштабі джерела*), тоді як дефолти NCCL припускають < 10 µs. Жодне джерело не називає абсолютного порогу, є лише припущення, яке робить NCCL: TODO | важлива | Налаштування NCCL розраховане на low-latency fabric; вищий RTT вимагав більших повідомлень і більше даних in flight. Зменшення latency комутаторів дало до 15 % для малих latency-sensitive collectives. Зміна firmware, що підняла port-to-port latency, погіршила задачі, хоча жодна метрика congestion не змінилась | [4] §6.1, §6.4.1. Факт; поріг TODO |
| Tail latency and jitter | Жодного long-tail flow: найповільніший flow collective ≈ медіанному. Scale-free міра: P99/P50 latency collective. Жодне джерело не називає значення SLA; виміряні орієнтири: 1.5×–4× у великих дата-центрах публічних хмар (наведено в [15] з попередніх робіт; власний вимір [15] — до 3.2× для all-reduce на Gloo з 8 вузлів на хмарних AI-платформах), де крок gradient aggregation тривав приблизно втричі довше в умовах важкого хвоста. Наша ціль — триматись явно нижче цього діапазону на виділеній fabric: числове значення TODO (немає джерела). Meta скоротила P90 очікування rendezvous-повідомлень (CTS/ACK) з 43 µs до 4 µs чергою високого пріоритету (*у масштабі джерела*) | критична | Collective завершується лише тоді, коли завершився найповільніший flow; будь-який long-tail flow затримує всі паралельні групи. Синхронний pretraining «does not care about mean performance, only the tail matters» | [4] §5, §6.1; [5] §2.2; [11] §5.2.6; [15] §1, §2, §5. Факт (виміряний діапазон); числового SLA в джерелах немає |
| Loss and reordering | Lossless fabric: RoCEv2 з DSCP-based PFC і однією lossless-чергою; drops лише через несправні елементи чи помилки конфігурації. Сталі втрати значно нижче 0.1 % *(наше прочитання даних нижче)*. Два виміряні орієнтири відрізняються щонайменше на п'ять порядків: менше 1 загубленого пакета на 25 M (4×10⁻⁸, через MRC, не RoCEv2) на нижньому кінці та нульовий goodput при 1/256 (3.9×10⁻³) на старішому NIC з go-back-0 на верхньому; де між ними проходить межа, залежить від схеми loss recovery, і жодне джерело цього не називає. У ring all-reduce на 64 шляхи RoCE при 1 % втрат був «pretty much unusable», а transport із selective retransmit досягав лише близько третини очікуваного throughput; задача на 75K GPU після прогріву йшла з втратами нижче 1 пакета на 25 мільйонів. Спостереження, а не вимога: в експерименті з flowlet switching [4] reordering був нижче 1 пакета/с при flowlet interval 256–512 µs (≈ половина RTT) | критична | Loss recovery працює за go-back-N; загублений ACK/NACK спричиняє Local ACK Timeout порядку мілісекунд. На старішому NIC з go-back-0 drop rate 1/256 (0.4 %) давав нульовий goodput (livelock, лінк на line rate без прогресу). Alibaba: забезпечити достатній bandwidth для bursts, «to avoid packet loss» | [4] §4.5, §5.1, §6.3; [5] §2.2; [11] §3, §5.2.6 (preprint); [13] §4.1. Факт; числового SLA не названо, поріг — наше прочитання |
| Burst / incast tolerance | Поглинати мікросплески AlltoAll та incast. Meta пускала 16:1 incast на 400G лише з PFC плюс receiver-driven admission у collective library; spine-комутатори мають глибокі буфери; alarm на 80 % заповнення буфера leaf (*у масштабі джерела*) | критична | AlltoAll — це N-to-N із можливим incast, tree AllReduce має 2-to-1 incast. Виміряне заповнення буфера leaf (128 GPU): AlltoAll 65.6 МБ проти 13 МБ в AllReduce. Тюнінг DCQCN дав ≤ 3 % виграшу, але зробив PFC у 2–3× гіршим, тому Meta від нього відмовилась | [4] Table 1, Table 2, §5.2, §6.3.2. Факт |
| Path balance (ECMP) | Кілька великих flows розподілені рівно. Scale-free: Max-Mean Ratio (flows на найзавантаженішому лінку / середнє на лінк) близький до 1. Meta: середній MMR > 1.2 для 1,000 flows на 16 лінках у симуляції, у продакшні гірше; утилізація лінків 40–90 % з E-ECMP проти ≈80 % з traffic engineering | критична | Через низьку ентропію 5-tuple elephant flows зіштовхуються й створюють persistent congestion. E-ECMP з QP scaling дав до 40 % кращий AllReduce. Alibaba: три каскади хешування на тому самому 5-tuple спричиняють hash polarization; 2-tier dual-plane design цього уникає | [4] §2.4, §4.1–§4.4; [5] §2.2, §3. Факт |
| Isolation | Трафік навчання на власній backend fabric; ingestion, checkpointing і логування на окремій frontend-мережі з достатнім ingress bandwidth; CTS/ACK у черзі вищого пріоритету. Scale-free: victim slowdown ratio = час collective без congestion / час із congestion (1.0 = повна ізоляція), вимірюється в експериментах mixed workload. Виміряні орієнтири на HPC fabrics (сталий all-to-all aggressor на половині вузлів): ≈ 0.95–1.05 на Leonardo (HDR InfiniBand) і ≈ 1.0 на LUMI (Slingshot), але до 0.45 на blocking fat-tree (CRESCO8) від 64 вузлів; зі сталим incast aggressor Leonardo падав до 0.2 (> 5× повільніше) на 32–64 вузлах. Жодне джерело не називає прийнятного відношення: TODO | важлива | Дві мережі мають «very different and often conflicting requirements»; фізичне розділення дало ідеальне середовище для latency-sensitive RoCE. Alibaba розділяє їх, щоб frontend-трафік не впливав на навчання. На спільних HPC-мережах congestion від інших задач спричиняв варіативність часу виконання до 100 % для задачі MILC на 512 вузлів | [4] §3.2, §3.4; [5] §3; [12] §1 (з посиланням на раніший вимір); [16] §V. Факт (дизайн і виміряний діапазон); числовий поріг TODO. Власну статтю GPCNeT отримати не вдалося (HTTP 403 у трьох спробах), тому її цифри про вплив congestion не використані |
| Link failure | Жодної single point of failure на access layer (dual-ToR: кожен порт NIC на окремому ToR); запас на відмову до двох лінків. Продакшн Alibaba: щомісяця відмовляє 0.057 % лінків NIC–ToR, падає 0.051 % ToR, 5K–60K link flaps на день | критична | Відмова затримує або валить поточну ітерацію й відкочує задачу до останнього checkpoint (знімається кожні 2–4 год); fault коштує у 20× більше, ніж у звичайних хмарних обчисленнях. Задача мала 1–2 падіння на місяць. Meta: traffic engineering працював гірше за ECMP, коли відмовляло кілька лінків, а це траплялося частіше, ніж очікували | [5] §1, §2.3; [4] §4.4, §6.2. Факт |

## Frontend / HTTP services

Запити користувачів приходять ззовні й потрапляють на вебсервери за load balancers. Щоб скласти відповідь, вебсервер
бере дані з кеш-серверів, а при miss кеш читає з бази [2]. Сервіси на кшталт пошуку розбивають запит на багато
workers і агрегують відповіді (partition/aggregate) [3].

**Мета:** p99 latency запиту. Варіативність кожного компонента підсилюється на рівні сервісу [8].

### Profile

| Вимір | Значення | Джерело |
|---|---|---|
| Direction | North-South для запитів користувачів; East-West за ними: вебсервери спілкуються переважно з кеш-серверами | [2] |
| Pattern | One-to-many fan-out до workers чи кешів, потім many-to-one відповіді агрегатору, що може спричинити incast | [3] |
| Flow count | Багато: сервери одночасно спілкуються із сотнями хостів і стійок | [2] |
| Distribution | Uniform: load balancing розподіляє трафік так рівно, що heavy hitters ненабагато більші за медіанний flow | [2] |
| Time | Безперервні надходження, без on-off поведінки; попит стабільний навіть на інтервалах менше секунди | [2] |
| Transfer size | Short: query-трафік 2–20 КБ; медіанний пакет менший за 200 байтів для не-Hadoop трафіку | [2][3] |
| Synchronization | Асинхронно між користувачами; у межах одного запиту відповіді workers синхронізовані | [3] |
| Bandwidth | Low на сервер: утилізація лінків вебсерверів низька | [2] |
| Latency | Latency-sensitive; варіативність кожного компонента підсилюється на рівні сервісу, тому важить хвіст | [3][8] |
| Loss | Loss-sensitive: загублений пакет у короткому flow часто означає retransmission timeout, набагато довший за сам flow | [3] |

**Залежить від:** частоти запитів; ступеня fan-out (кількості workers чи кешів на запит) [3][8]; розміру відповіді;
cache hit rate [2]; накопичення черги від фонового трафіку на спільних лінках [3].

**У цьому проєкті:** wrk2 із фіксованою частотою запитів проти HTTP-сервера, вимірюємо p50/p95/p99. Це покриває
North-South частину request/response; fan-out до кешів за вебрівнем не відтворений.

### Вимоги до мережі

| Requirement | Target | Пріоритет | Механізм → наслідок | Джерело / статус |
|---|---|---|---|---|
| Bandwidth | Low на хост: у Facebook середня за хвилину утилізація хост-лінка була нижче 1 % на лінках 10 Gbit/s; медіана 10–20 % на лінках RSW–CSW, найзавантаженіші 5 % лінків 23–46 % (*у масштабі джерела*) | — | Load balancing розподіляє трафік так рівно, що попит стабільний на інтервалах менше секунди; SLA вирішує не capacity, а черги | [2] §4.1, §5. Факт |
| Base latency | RTT без навантаження ≈ 100 µs у межах стійки і < 250 µs між стійками (*у масштабі джерела*), мало порівняно з per-task дедлайнами 10–100 мс усередині загального SLA 230–300 мс | важлива | Запит проходить 1–4 ітерації partition/aggregate (до 20), тому затримки на кожному hop додаються, а відставання одного шару затримує наступний | [3] §2.1. Факт |
| Tail latency and jitter | p99.9 відповідей workers у межах task-дедлайну 10–100 мс; queueing delay значно нижче за нього. Scale-free: p99.9 / медіанний час відповіді. Виміряно: з long flows у тій самій черзі 90 % відповідей чекали < 1 мс, 10 % чекали 1–14 мс | критична | Task, що не встиг до дедлайну, випадає з результату (нижча якість або довгий лаг для ≥ 1 з 1000 відповідей). Long flows будують черги в неглибоких спільних буферах, тому короткі flows чекають за ними навіть без втрат. В одному виміряному сервісі при піку ≈ 350 Mbit/s на сервер TCP p99 становив 700 µs зі сплесками в кілька мс, проти 90 µs для RDMA без drops | [3] §2.1–§2.3; [13] §5. Факт |
| Loss and reordering | Жодних втрат пакетів на коротких query flows. RTO_min стека був 300 мс проти дедлайнів 10–100 мс | критична | Відповідь 2 КБ — це два пакети, тому одна втрата майже завжди означає таймаут, і відповідь не встигає до дедлайну агрегатора | [3] §2.3.2. Факт |
| Burst / incast tolerance | Витримати fan-in із десятків workers, що відповідають разом. Випадок із продакшну: 43 workers × 2 КБ = 86 КБ (≈ 1 мс на 1 Gbit/s) уже давали втрати, бо long flows займали чергу | критична | Partition/aggregate синхронізує відповіді. Усі, крім однієї, прийшли за 12.4 мс; загублена повернулась після RTO_min (300 мс). Розробники обмежили відповіді 2 КБ і розкидали запити jitter-ом у вікні 10 мс, щоб уникнути таймаутів; вимкнення jitter зменшило 95-й перцентиль у 10×, але подвоїло 99.9-й | [3] §2.3.2. Факт |
| Path balance (ECMP) | Не є визначальною вимогою: багато малих flows розподіляються рівно; heavy hitters ненабагато більші за медіанний flow | — | Балансування за хешем працює при високій ентропії flows; саме в цьому контраст з AI/HPC | [2] §5. Факт |
| Isolation | Короткі query flows не мають стояти в черзі за фоновими bulk flows. Scale-free: роздування p99 HTTP-workload, коли bulk-трафік ділить шлях, вимірюється в експериментах mixed workload | критична | Накопичення черги від великих flows — друге джерело затримки після incast, і втрати пакетів для цього не потрібні; буфер комутатора спільний для обох видів flows | [3] §2.3. Факт; поріг TODO (жодне прочитане джерело не називає прийнятного роздування p99) |
| Link failure | Резервні шляхи мають справді нести трафік, коли лінк відмовляє: за рік у дата-центрах Microsoft redundancy зменшила медіанний вплив відмов до 40 % (*у масштабі джерела*, 1:1 redundant tree, не leaf-spine). Найчастіше відмовляли load balancers (приблизно 1 з 5 за рік), top-of-rack комутатори — менше 5 %; ці підрахунки включають планове обслуговування, і автори кажуть, що їх не слід читати як вплив на застосунки | важлива *(припущення)* | Загублений пакет у короткому flow означає таймаут [3], тож failover, який скидає чи поглинає трафік, потрапляє прямо в p99 | [18] §1, §4.3, §5.1, §6. Факт (дата-центри загалом); пріоритет — наша оцінка |

## Distributed storage

Кластери сховищ на кшталт Ceph тримають кілька копій даних. Клієнт пише на primary-вузол, а той пересилає запис на
репліки [7]. Ceph розділяє public network (клієнти) і cluster network (реплікація, heartbeats, recovery, backfill) [7].
Читання, розбиті (striped) по кількох серверах, повертають дані одному клієнту в той самий момент [6].

**Мета:** goodput передач без throughput collapse під incast [6].

### Profile

| Вимір | Значення | Джерело |
|---|---|---|
| Direction | East-West між вузлами сховища (реплікація, recovery) плюс трафік клієнт–сховище | [7] |
| Pattern | One-to-many при записі (primary → репліки); many-to-one при striped reads | [6][7] |
| Flow count | Кілька великих flows на передачу | *припущення* |
| Distribution | Concentrated усередині кластера сховища: у Facebook трафік Hadoop лишається в межах Hadoop-хостів (99.8 %) | [2] |
| Time | Bursty: сплески від клієнтів плюс довгі фонові періоди під час recovery чи rebalancing | *припущення* |
| Transfer size | Long: throughput-sensitive фонові flows 1–100 МБ | [3] |
| Synchronization | Synchronized reads з багатьох серверів на одного клієнта | [6] |
| Bandwidth | High: реплікація «imposes additional load on Ceph networks», а мережа несе трафік клієнтів, реплікації та recovery | [7] |
| Latency | Throughput-oriented для bulk-передач | [3] |
| Loss | Tolerant у сталій bulk-передачі; під incast втрати спричиняють retransmission timeouts у сотні мс і throughput collapse | [6] |

**Залежить від:** replication factor (кожен запис клієнта стає кількома копіями в cluster network) [7]; кількості
серверів на striped read і розміру буфера комутатора, які визначають incast [6]; розміру об'єкта чи блоку; подій
recovery та rebalancing *(припущення)*.

**У цьому проєкті:** iperf3 bulk TCP з паралельними flows як storage-like навантаження. Він відтворює довгі flows,
жадібні до bandwidth, і їхню конкуренцію з іншим трафіком. Логіку реплікації, striped reads і поведінку дисків не
відтворює.

### Вимоги до мережі

| Requirement | Target | Пріоритет | Механізм → наслідок | Джерело / статус |
|---|---|---|---|---|
| Bandwidth | Щонайменше 10 Gbit/s між хостами та клієнтами; 25 Gbit/s для значних навантажень; 40 Gbit/s і більше на uplinks стійки (*рекомендація вендора, у масштабі джерела*). 1 Gbit/s — лише для малих кластерів у нормальному режимі | важлива | Мережа несе трафік клієнтів плюс реплікації та recovery. Повторна реплікація 1 ТіБ триває 3 год на 1 Gbit/s і 20 хв на 10 Gbit/s; швидша мережа скорочує вікно, в якому друга відмова може призвести до втрати даних | [7] (сторінки Ceph про hardware та network sizing; Red Hat Ceph Storage 1.3 hardware guide). Рекомендація вендора |
| Base latency | Мережа має додавати лише мікросекунди до storage-шляху, де NVMe SSD відповідають за сотні µs. Azure: RDMA дає кілька µs processing latency; RTT у межах регіону — від кількох µs до 2 мс. Для storage на TCP, як-от Ceph, числового target не названо | важлива | Повільний стек чи повільне відновлення після втрати лягає прямо в latency запиту: першим NIC в Azure потрібні були сотні µs, щоб відновити один загублений пакет, гірше за TCP-стек | [14] §2.1, §2.3. Факт; числовий target TODO |
| Tail latency and jitter | Час читання striped-блоку ≈ час найповільнішого сервера; жодного retransmission timeout усередині читання блоку. Scale-free міра: час читання блоку / ідеальний час (байти ÷ line rate), target ≈ 1. У конфігурації [6] (1 Gbit/s, 256 КБ на сервер) ідеальний час — 2.1 мс для одного сервера і 14.7 мс для 7; один простій 200 мс — це ≈ 95× першого і ≈ 14× другого. Жодне джерело не називає значення SLA: числовий target TODO (похідне прочитання: відношення значно більше 1 означає, що стався таймаут) | важлива | Striped read обмежений часом запиту найповільнішого вузла сховища. Один flow, що завмер під час передачі блоку, лишає лінк простоювати близько 200 мс (RTO_min), на один-два порядки довше за саму передачу | [6] §1, §4.2 (Fig. 5). Факт; арифметика наша; числовий SLA TODO |
| Loss and reordering | Нуль втрат, що спричиняють таймаут, під час synchronized reads; стала bulk-передача втрати терпить. Scale-free: повторно передані байти становили лише ≈2 % переданих, а goodput падав до порядку. Design target Azure для RDMA-сховища: майже нульові втрати пакетів (PFC плюс DCQCN) | критична (synchronized reads) | Ціна втрати — це простій лінка, поки один flow чекає таймауту (RTO_min 200 мс), а не повторно надіслані байти. NewReno/SACK покращують goodput порівняно з Reno, але колапсу не запобігають | [6] §4.2, §5.1, Table 2; [14] §1, §2.3. Факт |
| Burst / incast tolerance | Fan-in, який витримує порт комутатора з боку клієнта: з лінками 1 Gbit/s, RTT ≈100 µs і 256 КБ на сервер goodput колапсував приблизно на порядок після ≈7 серверів на комутаторі з малим буфером. Scale-free: кількість серверів до колапсу росте з per-port буфером (подвоєння буфера подвоїло її в симуляції) | критична | Багато серверів відповідають одному клієнту одночасно; їхній burst переповнює буфер порту, TCP губить пакети й ловить таймаути. Комутатор із великим буфером (≥ 1 МБ на порт) не показав колапсу до 87 серверів, але навіть буфер 1 МБ давав лише ≈65 % line rate при 64 серверах. Зменшення RTO_min до 200 µs дало приблизно 10× goodput у симуляції; Ethernet flow control спрацював лише в найпростішому випадку з одним комутатором | [6] §4.1–§4.3, §5.2, §6, Table 2. Факт (залізо 2008 року; у масштабі джерела) |
| Path balance (ECMP) | Bonded-лінки розподіляють трафік: active/active на два комутатори; перевірити, що hash policy справді розподіляє трафік (LACP layer 2+3 або 3+4) | важлива | Неправильний вибір хешу «can result in imbalanced network link utilization». Bonding на окремі комутатори також прибирає комутатор як єдиний failure domain | [7] (Ceph network config reference, network sizing). Рекомендація вендора |
| Isolation | Опціональна виділена cluster network для реплікації, recovery та heartbeats; варта того, коли клієнтський трафік великий або лінки повільні (1–10 Gbit/s) | важлива | OSD надсилають реплікацію та recovery через cluster network, тому вона «may improve performance»; документація також каже, що часто вона не має помітного ефекту на загальну продуктивність і додає складності | [7] (Ceph network config reference). Рекомендація вендора |
| Link failure | Мають працювати і public, і cluster networks; лінки bonded на резервні комутатори | важлива | Heartbeats ідуть обома мережами: якщо cluster network падає, а public працює, OSD повідомляють одне про одного як про мертвих і можуть flap, що порушує клієнтський I/O. Повільна мережа подовжує recovery | [7] (Ceph network config reference, hardware recommendations, OSD troubleshooting: «Flapping OSDs»). Рекомендація вендора |

## Cloud-native services

Застосунки, побудовані з багатьох малих сервісів, що викликають один одного через RPC чи HTTP [9]. Запит користувача
перетворюється на call graph між сервісами [10].

**Мета:** tail latency наскрізного запиту. Fan-out підсилює tail latency компонентів [8][9].

### Profile

| Вимір | Значення | Джерело |
|---|---|---|
| Direction | Переважно East-West між сервісами; North-South лише на ingress | *припущення* |
| Pattern | Call graphs деревоподібні, з heavy-tailed розміром | [10] |
| Flow count | Багато: один запит торкається багатьох сервісів | *припущення* |
| Distribution | Hotspots: багато мікросервісів є hot-spots у продакшн-трейсах | [10] |
| Time | Bursty, за навантаженням від користувачів | *припущення* |
| Transfer size | Короткі RPC-повідомлення, heavy tail: у половини методів медіанний request менший за 1530 Б, а response — за 315 Б; P99 196 КБ і 563 КБ | [17] §2.5 |
| Synchronization | Змішано: 76 % викликів між stateless-мікросервісами — RPC, 23 % ідуть через message queues (асинхронно), 1 % IPC. Те, що RPC-caller чекає свого callee, — наше припущення | [10] §2 |
| Bandwidth | Low–moderate на сервіс | *припущення* |
| Latency | Latency-sensitive: fan-out підсилює tail latency компонентів, і одна повільна залежність погіршує наскрізний хвіст | [8][9] |
| Loss | Loss-sensitive: таймаут одного RPC додається до хвоста запиту | *припущення* |

**Залежить від:** глибини та ширини call graph (середня глибина 4.27, понад 4 % графів глибші за 10) [10]; кількості
сервісів та їх розміщення *(припущення)*; RPC-фреймворку та розміру повідомлень *(припущення)*; частоти запитів.

**У цьому проєкті:** вивчено лише теоретично. wrk2 наближає ingress HTTP-частину.

### Вимоги до мережі

| Requirement | Target | Пріоритет | Механізм → наслідок | Джерело / статус |
|---|---|---|---|---|
| Bandwidth | Числового target немає: жодне прочитане джерело не називає bandwidth на сервіс (TODO). Розміри повідомлень відомі: у половини RPC-методів медіанний request менший за 1530 Б, а response — за 315 Б, тоді як P99 сягає 196 КБ і 563 КБ (*у масштабі джерела*) | — *(припущення)* | Типові виклики вміщаються в кілька пакетів, а виміряна вартість мережі в мікросервісах — це час обробки [9]. Ризик — у хвості розмірів: малий RPC у черзі за великим чекає на нього | [17] §2.5; [9] §1. Факт (розміри); пріоритет — наша оцінка |
| Base latency | Низька стабільна latency кожного hop: її платить кожен виклик у графі. У DeathStarBench мережева обробка займала 36.3 % часу виконання Social Network (3.8 мс наскрізно) проти 13.6 % у монолітної MongoDB (0.38 мс) | важлива | Мікросервіси витрачають значно більше часу на надсилання та обробку RPC, тому base latency множиться вздовж ланцюжка викликів. Offloading обробки RPC на FPGA покращив мережеву продуктивність у 10–60× | [9] §1, Fig. 3. Факт (бенчмарк, у масштабі джерела) |
| Tail latency and jitter | p99 кожного hop набагато жорсткіший за наскрізну ціль. Відповіді в межах 100 мс користувачі сприймають як плавні | критична | Варіативність кожного компонента підсилюється на рівні сервісу: із серверами з типовими 10 мс і p99 1 с 100 паралельних викликів роблять так, що 63 % запитів перевищують 1 с; при 1 повільному з 10,000 і 2,000 серверів — майже 1 з 5. У реальному сервісі Google p99 одного запиту був 10 мс, а всіх разом — 140 мс. Черги в комутаторах це підсилюють | [8] pp. 74–77. Факт |
| Loss and reordering | Жодного retransmission timeout на RPC (припущення: джерела міряють це на трафіку partition/aggregate, а не на RPC мікросервісів) | важлива | Таймаут 200–300 мс на одному виклику додається прямо до хвоста запиту й підсилюється fan-out і глибиною викликів *(наш висновок з [3] і [8])* | [3], [8]. Припущення |
| Burst / incast tolerance | Витримати відповіді на паралельні виклики одного сервісу, що приходять разом. Call graphs гілкуються як дерево, і понад 10 % містять більше 40 унікальних мікросервісів; жодне прочитане джерело не називає ступеня fan-in і не міряє incast між мікросервісами: числовий target TODO | важлива *(припущення)* | Той самий many-to-one патерн, що й у partition/aggregate, де синхронізовані відповіді переповнюють чергу комутатора [3] | [10] §1, §3.1 (форма графа, факт); [3] §2.3.2; перенесення на RPC — наш висновок |
| Path balance (ECMP) | Не є визначальною вимогою, як і для frontend: багато малих flows розподіляються рівно | — *(припущення)* | Навантаження нерівномірне між *сервісами* (понад 5 % мікросервісів обробляють 95 % викликів [10]), а це розміщення та load balancing, не ECMP-хешування. Відкрите питання: RPC, мультиплексовані в кілька довгоживучих з'єднань, майже не дали б ECMP що розподіляти; жодне прочитане джерело цього не міряє | [10] §3.1; [2] §5. Припущення |
| Isolation | Повільна чи перевантажена залежність не має поширюватись далі. Scale-free: роздування p99 ланцюжка RPC під cross traffic, вимірюється в експериментах mixed workload | важлива | У бенчмарку Social Network неправильне керування однією залежністю підняло tail latency у 10.4×, і на відновлення пішло багато часу. Це ефект залежності в ПЗ; те саме підсилення стосується затримки, спричиненої мережею *(наш висновок)* | [9] §1. Факт (ПЗ); для мережі — висновок |
| Link failure | Резервні шляхи мають справді нести трафік, коли лінк відмовляє. У дата-центрах Microsoft за рік redundancy зменшила медіанний вплив відмов до 40 %: у медіані redundancy group несла 93 % трафіку, який був до відмови, один відмовлений лінк — 65 % (*у масштабі джерела*, 1:1 redundant tree, не leaf-spine) | важлива *(припущення)* | Відмови гублять багато малих пакетів (keep-alives, ACK); загублений пакет RPC коштує таймауту, який додається до хвоста запиту | [18] §1, §5.1. Факт (дата-центри загалом, не специфічно для мікросервісів); пріоритет — наша оцінка |

## Що показав testbed

Демо ([experiments](results/experiments.md), [validation](results/validation.md)) перевірило частину scale-free форм
цих вимог на віртуальному leaf-spine 1 Gbit/s. Це не змінює targets вище; тут сказано, які з них прогін зміг
підтвердити.

| Requirement | Результат прогонів |
|---|---|
| Loss and reordering (frontend) | **Підтверджено:** при 1 % втрат хвіст запитів відривається від медіани (один загублений пакет = retransmission timeout) |
| Bandwidth | **Підтверджено**, де обмежений лінк віддає свою capacity; на одній з двох машин насичений лінк 1 Gbit/s прочитано як «network» |
| Base latency (AI/HPC) | Вимірюється через OSU; як verdict проявляється лише проти чистого baseline |
| Burst / incast (storage, AI/HPC) | **Колапс не відтворено** до 5 відправників, навіть із вкороченою чергою |
| Isolation | **Непереконливо:** спільна черга росла, але жоден workload не втратив throughput чи MPI latency, чого лінк 1 Gbit/s не пояснює; shaper тримає швидкість лише приблизно |
| Tail latency collective, ECMP, link failure | **Не виміряно:** OSU друкує середнє; немає per-link лічильників і профілю відмови |

Числа, повторні прогони та обмеження: [результати одним поглядом](results/experiments.md#1-результати-одним-поглядом).

Прогалини, що лишились у джерелах: немає числового SLA для tail latency, base latency (AI/HPC), isolation та читання
блоків зі сховища, і немає cloud-native джерела, що міряє incast, ECMP чи link failure для мікросервісів.
[Recommendations](recommendations.md) впорядковує вимоги разом із тестами.

## Джерела

1. T. Benson, A. Akella, D. A. Maltz. *Network Traffic Characteristics of Data Centers in the Wild.* IMC 2010.
   [PDF](https://www.cl.cam.ac.uk/teaching/2122/L50/papers/paper7.pdf)
2. A. Roy, H. Zeng, J. Bagga, G. Porter, A. C. Snoeren. *Inside the Social Network's (Datacenter) Network.*
   SIGCOMM 2015. [doi:10.1145/2785956.2787472](https://doi.org/10.1145/2785956.2787472)
3. M. Alizadeh et al. *Data Center TCP (DCTCP).* SIGCOMM 2010.
   [PDF](https://people.csail.mit.edu/alizadeh/papers/dctcp-sigcomm10.pdf)
4. A. Gangidi et al. *RDMA over Ethernet for Distributed AI Training at Meta Scale.* SIGCOMM 2024.
   [PDF](https://engineering.fb.com/wp-content/uploads/2024/08/sigcomm24-final246.pdf)
5. K. Qian et al. *Alibaba HPN: A Data Center Network for Large Language Model Training.* SIGCOMM 2024.
   [doi:10.1145/3651890.3672265](https://doi.org/10.1145/3651890.3672265),
   [PDF](https://ennanzhai.github.io/pub/sigcomm24-hpn.pdf)
6. A. Phanishayee et al. *Measurement and Analysis of TCP Throughput Collapse in Cluster-based Storage
   Systems.* FAST 2008. [PDF](https://www.pdl.cmu.edu/ftp/Storage/FASTIncast.pdf)
7. Документація Ceph: [Network Configuration Reference](https://docs.ceph.com/en/tentacle/_sources/rados/configuration/network-config-ref.rst.txt),
   [Primary log-based replication](https://docs.ceph.com/en/pacific/dev/osd_internals/log_based_pg/),
   [Hardware recommendations](https://docs.ceph.com/en/latest/start/hardware-recommendations/),
   [Network sizing](https://docs.ceph.com/en/latest/start/hardware-networks/) (останні дві — development-версія,
   прочитані 2026-12-07);
   [Troubleshooting OSDs](https://docs.ceph.com/en/latest/rados/troubleshooting/troubleshooting-osd/) (розділ «Flapping OSDs», прочитано 2026-12-16);
   Red Hat Ceph Storage [Networking Recommendations](https://docs.redhat.com/en/documentation/red_hat_ceph_storage/1.3/html/hardware_guide/networking_recommendations).
8. J. Dean, L. A. Barroso. *The Tail at Scale.* Communications of the ACM 56(2), 2013.
   [PDF](https://pdos.csail.mit.edu/6.824/papers/tail-dean.pdf)
9. Y. Gan et al. *An Open-Source Benchmark Suite for Microservices and Their Hardware-Software Implications
   for Cloud & Edge Systems* (DeathStarBench). ASPLOS 2019.
   [PDF](https://www.csl.cornell.edu/~delimitrou/papers/2019.asplos.microservices.pdf)
10. S. Luo et al. *Characterizing Microservice Dependency and Performance: Alibaba Trace Analysis.* SoCC 2021.
    [PDF](https://repository.um.edu.mo/bitstream/10692/110083/1/2021_Characterizing%20microservice.pdf)
11. J. Araujo et al. (OpenAI, Microsoft, AMD, Broadcom та інші). *Resilient AI Supercomputer Networking using MRC and SRv6.*
    arXiv:2605.04333, May 2026 (**preprint**, без peer review). [PDF](https://arxiv.org/pdf/2605.04333)
12. A. Patke et al. *Delay Sensitivity-driven Congestion Mitigation for HPC Systems.* ICS 2021.
    [doi:10.1145/3447818.3460362](https://doi.org/10.1145/3447818.3460362)
13. C. Guo et al. *RDMA over Commodity Ethernet at Scale.* SIGCOMM 2016.
    [PDF](https://www.microsoft.com/en-us/research/wp-content/uploads/2016/11/rdma_sigcomm2016.pdf)
14. W. Bai et al. *Empowering Azure Storage with RDMA.* NSDI 2023.
    [PDF](https://www.usenix.org/system/files/nsdi23-bai.pdf)
15. E. Warraich et al. *OptiReduce: Resilient and Tail-Optimal AllReduce for Distributed Deep Learning in the Cloud.*
    arXiv:2310.06993v2, May 2025 (preprint). [PDF](https://arxiv.org/pdf/2310.06993)
16. L. Piarulli et al. *Characterizing the Impact of Congestion in Modern HPC Interconnects.* arXiv:2604.11432, April 2026
    (**preprint**). [PDF](https://arxiv.org/pdf/2604.11432)
17. K. Seemakhupt et al. *A Cloud-Scale Characterization of Remote Procedure Calls.* SOSP 2023.
    [PDF](https://foci.uw.edu/papers/sosp23-rpc.pdf)
18. P. Gill, N. Jain, N. Nagappan. *Understanding Network Failures in Data Centers: Measurement, Analysis, and
    Implications.* SIGCOMM 2011. [PDF](https://www.microsoft.com/en-us/research/wp-content/uploads/2017/01/sigcomm11netwiser.pdf)
