<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/img/logo-dark.svg">
    <img src="docs/img/logo-light.svg" alt="netbench" width="420">
  </picture>
</h1>

<p align="center">
  <b>Data Center Network Traffic Profiles and Testing.</b><br>
  Що навантаженням дата-центру потрібно від мережі і скільки з цього можна перевірити з кінцевих хостів.
</p>

<p align="center">
  <a href="docs/proposal.md"><img src="https://img.shields.io/badge/Есе-читати-2962FF?logo=readdotcv&logoColor=white" alt="Есе"></a>
  <a href="https://docs.google.com/presentation/d/1izi_l7UTY0jyZlwaZx6capNtuTNxQqoQkeKX__L-kFE/edit?usp=sharing"><img src="https://img.shields.io/badge/Презентація-Google_Slides-FBBC04?logo=googleslides&logoColor=white" alt="Презентація"></a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26%2B-00add8?logo=go&logoColor=white" alt="Go 1.26+">
  <img src="https://img.shields.io/badge/platform-Linux-333333?logo=linux&logoColor=white" alt="Linux">
  <img src="https://img.shields.io/badge/testbed-containerlab_+_FRR-5c4ee5" alt="containerlab and FRR">
  <img src="https://img.shields.io/badge/status-proof_of_concept-orange" alt="Proof of concept">
</p>

<p align="center">
  <b>Документи</b>: <a href="docs/traffic-profiles.md">Вимоги</a> · <a href="docs/tools.md">Інструменти</a> · <a href="docs/test-matrix.md">Матриця тестів</a> · <a href="testbed/README.md">Testbed</a>
  &nbsp;|&nbsp; <b>Результати</b>: <a href="docs/results/validation.md">Валідація</a> · <a href="docs/results/experiments.md">Експерименти</a>
  &nbsp;|&nbsp; <a href="docs/recommendations.md">Рекомендації</a>
</p>

Дослідження того, що типовим workloads дата-центру потрібно від мережі: їхні traffic profiles і вимоги до мережі
(SLA), що з них випливають, інструменти, які їх відтворюють, та демо-утиліта `netbench`, яка показує, як частину цих
вимог і вузьких місць мережі можна перевірити за метриками хостів.

## Команда

| | Ім'я | GitHub | Відповідає за |
|:-:|---|---|---|
| <img src="https://github.com/mohinska.png?size=80" width="48" alt="mohinska"/> | Maryna Ohinska | [@mohinska](https://github.com/mohinska) | Traffic profiles і вимоги до мережі (frontend, cloud-native) · аналіз генераторів трафіку · тестові сценарії · документація · модуль аналізу PoC · тестування MPI |
| <img src="https://github.com/partum55.png?size=80" width="48" alt="partum55"/> | Nazar Mykhailyshchuk | [@partum55](https://github.com/partum55) | Вимоги до мережі (AI/HPC, storage) · testbed · інтеграція генераторів трафіку · збір метрик · виявлення bottleneck · дослідження profiles · експерименти |
| | Разом | | Методологія · mixed workloads · калібрування PoC · експерименти · аналіз результатів |

## Результати

Головний результат — вимоги п’яти класів workload (AI/HPC, frontend, distributed storage, cloud-native,
virtualized applications):
[матриця клас × вимога з джерелами](docs/traffic-profiles.md). Що змогло перевірити демо:

| Твердження | Підсумок |
|---|---|
| 1 % втрат відриває HTTP-хвіст від медіани | підтверджено, повторено на двох машинах |
| Loss, bandwidth limit, delay і зайнятий CPU дають очікуваний verdict | підтверджено в 5 повторах |
| Насичений лінк 1 Gbit/s розпізнається | **не на кожній машині**: на одній із двох прочитано як «network» |
| Incast валить goodput на малому буфері | не відтворено з до 5 відправниками |
| Isolation між workloads | access-лінк: непереконливо; під oversubscription: MPI ×5.4 і HTTP 2000 → 336 req/s поряд з bulk, bulk майже не втрачає |
| ECMP ділить лише між flows | hash по IP — усе одним uplink; 5-tuple вирівнює лише з кількома flows |
| Тиха відмова лінка відновлюється повільно | reroute 6.8–8.4 с, flows стоять до 13.8 с; при втраті carrier — 0.03 с |
| Хвіст collective | не виміряно |

Деталі: [результати одним поглядом](docs/results/experiments.md#1-результати-одним-поглядом) · [валідація](docs/results/validation.md) · [рекомендації](docs/recommendations.md).

## netbench

Демо, а не продукт. Запускає сценарій по SSH, записує baseline без навантаження, покроково піднімає навантаження, знімає
метрики хостів і називає перше обмеження, що проявилося: bandwidth, CPU хоста чи мережа. Verdict — це симптом, а не
першопричина.

![netbench run: сім етапів](docs/img/pipeline.png)

Етап preflight зі схеми не реалізований: `make testbed-push` копіює бінарник на хости.
Команди: `netbench run`, `analyze [--baseline <run>]`, `compare`, `agent` (його запускає `run`).

## Швидкий старт

```sh
make testbed-up testbed-push                      # leaf-spine з 10 контейнерів (Linux)
testbed/profiles/clean.sh                         # усі лінки 1 Gbit/s
bin/netbench run scenarios/demo-loss.yaml         # чиста мережа: no bottleneck
testbed/profiles/lossy.sh 1                       # додати 1 % втрат на uplinks
bin/netbench run scenarios/demo-loss.yaml         # тепер verdict: network
```

Потрібні Linux, Go 1.26+, Docker і containerlab; на macOS запускайте в Linux VM ([testbed/README.md](testbed/README.md)).
Тести: `make test`. Переаналізувати збережений прогін без testbed: скопіюйте його з `testdata/runs/` і виконайте
`go run ./cmd/netbench analyze <копія>`.

## Обмеження

Віртуальна мережа 1 Gbit/s на одному CPU: на справжнє залізо переносяться лише scale-free результати. Немає GPU та RDMA,
немає метрик комутаторів (крім байтів по uplinks), cloud-native та virtualized — лише в теорії.

## Deliverables

- [x] Вимоги до мережі (SLA) з джерелами: [traffic-profiles.md](docs/traffic-profiles.md)
- [x] Таксономія traffic profiles: [traffic-profiles.md](docs/traffic-profiles.md)
- [x] Матриця порівняння інструментів: [tools.md](docs/tools.md)
- [x] Матриця тестових сценаріїв: [test-matrix.md](docs/test-matrix.md)
- [x] PoC-утиліта (демо): `cmd/`, `internal/`, `scenarios/`, [testbed](testbed/README.md)
- [x] Експериментальні звіти та валідація: [experiments.md](docs/results/experiments.md), [validation.md](docs/results/validation.md)
- [x] Рекомендації: [recommendations.md](docs/recommendations.md)

Також: [proposal](docs/proposal.md) · [список задач](tasks/todo.md).
