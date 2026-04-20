# SDSync — Инструкция по тестированию

## Предварительные требования

- Go 1.22+
- curl, jq (для демо-скриптов)
- macOS / Linux

## 1. Сборка проекта

```bash
go build -o bin/sdsync ./cmd/sdsync
```

Бинарный файл появится в `bin/sdsync`.

## 2. Unit-тесты

Запуск всех unit-тестов:

```bash
go test ./...
```

### Что покрыто unit-тестами

| Пакет                        | Что проверяется                                              |
|------------------------------|--------------------------------------------------------------|
| `internal/chunker`           | Детерминизм CDC, соблюдение min/avg/max, восстановление payload |
| `internal/merkle`            | Детерминизм Merkle root, чётное/нечётное число листьев, ошибка на пустом входе |
| `internal/diff`              | Определение отсутствующих блоков                             |
| `internal/integrity`         | Валидация хешей блоков, детекция corruption (подмена данных), Merkle root mismatch |
| `internal/storage/cas`       | Put/Get/Has, идемпотентность Put, Get для несуществующего блока |
| `internal/storage/sqlite`    | CRUD для files; versions с parents и block refs; blocks; peers; conflicts; sync sessions |
| `internal/versioning`        | Создание версии из чанков; дедупликация (неизменённый контент не создаёт новую версию); разные версии при разном контенте |
| `internal/config`            | Валидация обязательных полей, дефолтный конфиг, загрузка через CLI-флаги |
| `internal/conflict`          | Resolve конфликта стратегией `branch`                        |
| `internal/metrics`           | Потокобезопасные инкременты и snapshot                       |
| `internal/watcher`           | fsnotify: создание файла генерирует событие; debounce сворачивает burst |
| `internal/syncer`            | Coordinator: full push pipeline (announce→diff→batch→finalize) через mock peer; suppression повторных событий; пропуск директорий |
| `internal/transport/httpapi` | blocks/has, blocks/get, sync/diff, blocks/batch+finalize, отклонение блока с невалидным хешем, conflict detect+resolve, список конфликтов, metrics |
| `pkg/blake3hash`             | Детерминизм BLAKE3, длина хеша                               |

### Запуск тестов конкретного пакета

```bash
go test ./internal/chunker -v
go test ./internal/integrity -v
go test ./internal/syncer -v
```

## 3. Локальный стенд (2 узла)

### 3.1 Подготовка

```bash
# Очистить данные предыдущих запусков
rm -rf ./data/node1 ./data/node2
```

### 3.2 Запуск узлов

В двух отдельных терминалах:

**Терминал 1 (node-1):**
```bash
go run ./cmd/sdsync --config ./configs/node1.yaml
```

**Терминал 2 (node-2):**
```bash
go run ./cmd/sdsync --config ./configs/node2.yaml
```

Перед стартом: (1) по файлу `<директория_БД>/sdsync.pid` завершается предыдущий экземпляр узла с тем же `sqlite_path`; (2) дополнительно через `lsof` (macOS/Linux) освобождается TCP-порт из `listen_addr`, если на нём всё ещё кто-то слушает — это нужно, если процесс упал до записи PID или порт занят без нашего pid-файла. Если `listen` всё равно возвращает «address already in use», выполняется до 6 попыток с повторным `portkill` и паузой. После успешного `listen` записывается текущий PID в `sdsync.pid`; при остановке сервера файл удаляется.

**Внимание:** освобождение порта завершает **любой** процесс, слушающий этот порт (не только `sdsync`). Не используйте тот же порт для других сервисов.

### 3.3 Проверка работоспособности

```bash
curl -s http://127.0.0.1:8081/api/v1/health | jq .
curl -s http://127.0.0.1:8082/api/v1/health | jq .
```

Ожидаемый ответ:
```json
{"node_id":"node-1","status":"ok","time":"..."}
```

### 3.4 Тест синхронизации

```bash
# Создать файл в watch-директории node-1
echo "Hello from node-1" > ./data/node1/watch/test.txt

# Подождать 3-5 секунд, затем проверить
cat ./data/node2/watch/test.txt
# Ожидается: "Hello from node-1"
```

Синхронизация между узлами уже идёт **в момент сохранения** на источнике (push по событию watcher): второй узел получает блоки и финализирует версию; файл на диске перезаписывается **атомарно** (временный файл + rename), чтобы ОС и утилиты видели целостное обновление.

Если в **редакторе** на втором узле текст не меняется сразу, это обычно не сеть, а буфер IDE: документ уже открыт, и многие редакторы не подставляют на экран внешние изменения с диска, пока вы не нажмёте «перезагрузить» / «revert file» или не закроете и откроете файл. Проверьте актуальность через `cat` того же пути или включите в настройках редактора уведомление и перезагрузку при изменении файла на диске.

### 3.5 Проверка API

```bash
# Список файлов
curl -s http://127.0.0.1:8081/api/v1/files | jq .

# Список peers
curl -s http://127.0.0.1:8081/api/v1/peers | jq .

# Метрики
curl -s http://127.0.0.1:8081/api/v1/metrics | jq .
curl -s http://127.0.0.1:8082/api/v1/metrics | jq .
```

## 4. Демо-скрипты

### 4.1 Быстрая проверка двух узлов

```bash
bash scripts/demo_2nodes.sh
```

### 4.2 Конфликтный сценарий

```bash
bash scripts/demo_conflict.sh
```

### 4.3 Порча блока (Pdetect)

```bash
# Найти хеш любого блока node-2
ls ./data/node2/cas/*/*

# Подставить хеш
HASH=<block_hash> CAS_DIR=./data/node2/cas bash scripts/demo_corruption.sh
```

### 4.4 Сбор метрик

```bash
bash scripts/collect_metrics.sh
# Результат: artifacts/metrics_<timestamp>.json
```

## 5. Полный экспериментальный прогон

Автоматизированный сценарий, измеряющий все пять метрик диплома:

```bash
bash scripts/experiment_full.sh
```

Скрипт:
1. Запускает 2 узла
2. **Tsync** — создаёт файл 256 КБ на node-1, замеряет время появления на node-2
3. **Vnet** — снимает `bytes_sent_total` / `bytes_received_total` с обоих узлов
4. **Trecover** — останавливает node-2, изменяет файл, перезапускает, замеряет время догоняющей синхронизации
5. **Pdetect** — портит блок в CAS node-2
6. **Tconf** — отправляет конфликтный announce, замеряет время обработки
7. Сохраняет всё в `artifacts/`

Результаты:
```
artifacts/
├── tsync.json
├── vnet.json
├── trecover.json
├── pdetect.json
├── tconf.json
├── metrics_node1.json
└── metrics_node2.json
```

## 6. REST API endpoints

| Метод | Путь                                  | Назначение                              |
|-------|---------------------------------------|-----------------------------------------|
| GET   | `/api/v1/health`                      | Состояние узла                          |
| GET   | `/api/v1/peers`                       | Список активных peers                   |
| GET   | `/api/v1/files`                       | Список файлов                           |
| GET   | `/api/v1/files/{fileID}/versions`     | Все версии файла                        |
| GET   | `/api/v1/files/{fileID}/versions/latest` | Последняя версия файла               |
| POST  | `/api/v1/sync/announce`               | Анонс новой версии                      |
| POST  | `/api/v1/sync/diff`                   | Определение недостающих блоков           |
| POST  | `/api/v1/blocks/has`                  | Пакетная проверка наличия блоков        |
| GET   | `/api/v1/blocks/{hash}`               | Получение блока (binary)                |
| POST  | `/api/v1/blocks/batch`                | Пакетная загрузка блоков (base64)       |
| POST  | `/api/v1/sync/finalize`               | Финализация версии (integrity + apply)  |
| GET   | `/api/v1/conflicts`                   | Список открытых конфликтов              |
| POST  | `/api/v1/conflicts/resolve`           | Разрешение конфликта                    |
| GET   | `/api/v1/metrics`                     | Метрики синхронизации                   |

## 7. Конфигурация узла

Пример: `configs/node1.yaml`

```yaml
node:
  id: "node-1"
  listen_addr: ":8081"
  watch_dir: "./data/node1/watch"
  cas_dir: "./data/node1/cas"
  sqlite_path: "./data/node1/sdsync.db"
  peers:
    - "http://127.0.0.1:8082"

log:
  level: "debug"
  format: "text"

cdc:
  min_bytes: 4096
  avg_bytes: 8192
  max_bytes: 16384

sync:
  pull_interval: "10s"
  request_timeout: "5s"
```

Также поддерживаются environment-переменные с префиксом `SDSYNC_` и CLI-флаги:
- `--config` — путь к YAML-файлу
- `--node-id`, `--listen-addr`, `--watch-dir`, `--cas-dir`, `--sqlite-path`
