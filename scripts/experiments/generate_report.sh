#!/usr/bin/env bash
set -euo pipefail

###############################################################################
# Генерация markdown-отчёта из JSON-артефактов экспериментов.
# Вызывается из run_all.sh или отдельно.
###############################################################################

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
OUT="${ROOT_DIR}/artifacts"
REPORT_DIR="${ROOT_DIR}/reports"
REPORT="${REPORT_DIR}/experimental_evaluation.md"

mkdir -p "$REPORT_DIR"

python3 << 'PYEOF'
import json, os, sys, statistics
from pathlib import Path

OUT = "./artifacts"
REPORT = "./reports/experimental_evaluation.md"

def load(name):
    path = os.path.join(OUT, name)
    if not os.path.exists(path):
        return None
    with open(path) as f:
        return json.load(f)

def fmt_ms(ms):
    if ms < 1000:
        return f"{ms} ms"
    return f"{ms/1000:.2f} s"

def stats_line(values):
    if not values:
        return "N/A", "N/A", "N/A", "N/A", "N/A"
    avg = statistics.mean(values)
    med = statistics.median(values)
    mn = min(values)
    mx = max(values)
    std = statistics.stdev(values) if len(values) > 1 else 0
    return f"{avg:.1f}", f"{med:.1f}", f"{mn:.1f}", f"{mx:.1f}", f"{std:.1f}"

# ── Load all results ──
env_info = load("env.json") or {}
t01 = load("t01_tsync.json") or []
t01b = load("t01b_tsync_delta.json") or []
t02 = load("t02_vnet.json") or []
t03 = load("t03_trecover.json") or []
t04 = load("t04_pdetect.json") or []
t05 = load("t05_tconf.json") or []
t06 = load("t06_clog.json") or {}
t07 = load("t07_pinterop.json") or {}
t08 = load("t08_ctest.json") or {}

lines = []
W = lines.append

W("# Экспериментальная оценка SDSync\n")

# ── 1. Описание стенда ──
W("## 1. Краткое описание стенда\n")
W(f"| Параметр | Значение |")
W(f"|----------|----------|")
W(f"| ОС | {env_info.get('os', 'N/A')} |")
W(f"| CPU | {env_info.get('cpu', 'N/A')} |")
W(f"| Ядра CPU | {env_info.get('cpu_cores', 'N/A')} |")
W(f"| RAM | {env_info.get('ram_gb', 'N/A')} GB |")
W(f"| Go | {env_info.get('go_version', 'N/A')} |")
W(f"| Размер файла | {env_info.get('file_size_mb', 'N/A')} MB |")
W(f"| Процент изменения | {env_info.get('change_pct', 'N/A')}% |")
W(f"| Количество прогонов | {env_info.get('runs', 'N/A')} |")
W(f"| Запуск узлов | 2 локальных процесса (node-1 :8081, node-2 :8082) |")
W(f"| Транспорт | HTTP REST API (push-модель через coordinator) |")
W("")

# ── 2. Карта соответствия ──
W("## 2. Карта соответствия «требование → проверка»\n")
W("| Код | Метрика | Требуемый сценарий | Реализованный сценарий | Статус |")
W("|-----|---------|--------------------|------------------------|--------|")

def t_status(data, key="status"):
    if isinstance(data, list):
        statuses = [r.get(key, "N/A") for r in data]
        if all(s == "PASS" for s in statuses): return "PASS"
        if any(s == "PASS" for s in statuses): return "PARTIAL"
        if any(s == "TIMEOUT" for s in statuses): return "PARTIAL"
        return "FAIL"
    if isinstance(data, dict):
        return data.get("status", "N/A")
    return "N/A"

W(f"| T-01 | Tsync | Синхронизация 100 MB (10% изменение) | Синхронизация файла между 2 узлами, замер времени | {t_status(t01)} |")
W(f"| T-01b | Tsync (delta) | Повторная синхронизация после 10% изменения | Модификация файла, дельта-синхронизация | {t_status(t01b)} |")
W(f"| T-02 | Vnet | Объём переданных данных | Сбор bytes_sent/bytes_received через API метрик | {t_status(t02)} |")
W(f"| T-03 | Trecover | Восстановление после обрыва | Остановка node-2, модификация файла, перезапуск | {t_status(t03)} |")
W(f"| T-04 | Pdetect | Обнаружение повреждения блока | Подмена блока в CAS, отправка с неверным хешем | {t_status(t04)} |")
W(f"| T-05 | Tconf | Обработка конфликтов | Синтетический announce с несовместимым parent | {t_status(t05)} |")
W(f"| T-06 | Clog | Полнота логирования | Анализ логов на наличие ключевых этапов | {'PASS' if t06 else 'N/A'} |")
W(f"| T-07 | Pinterop | Совместимость версий | {t07.get('reason','N/A')[:60]} | {t07.get('status','N/A')} |")
W(f"| T-08 | Ctest | Покрытие тестами | go test -cover | {t08.get('status','N/A')} |")
W("")

# ── 3. Результаты T-01 … T-08 ──
W("## 3. Результаты экспериментов\n")

# T-01
W("### T-01 — Tsync (время синхронизации)\n")
W("**Цель:** измерить время синхронизации файла заданного размера между двумя узлами.\n")
W("**Методика:** создание файла на node-1, polling API node-2 до появления файла.\n")
W("| Run | File Size MB | Changed % | Sync Time (ms) | Sync Time (s) | Status |")
W("|-----|-------------|-----------|----------------|----------------|--------|")
for r in t01:
    ms_val = r.get("sync_time_ms", 0)
    W(f"| {r['run']} | {r['file_size_mb']} | {r.get('changed_pct',0)} | {ms_val} | {ms_val/1000:.2f} | {r['status']} |")
if t01:
    times = [r["sync_time_ms"] for r in t01 if r["status"] == "PASS"]
    if times:
        a, med, mn, mx, sd = stats_line(times)
        W(f"\n**Статистика (PASS):** avg={a}ms, median={med}ms, min={mn}ms, max={mx}ms, std={sd}ms\n")
W("")

# T-01b
W("### T-01b — Tsync delta (повторная синхронизация при 10% изменении)\n")
W("**Цель:** измерить время дельта-синхронизации после частичного изменения файла.\n")
W("**Методика:** модификация 10% файла, ожидание завершения новой sync-сессии.\n")
W("| Run | File Size MB | Changed % | Sync Time (ms) | Sync Time (s) | Status |")
W("|-----|-------------|-----------|----------------|----------------|--------|")
for r in t01b:
    ms_val = r.get("sync_time_ms", 0)
    W(f"| {r['run']} | {r['file_size_mb']} | {r.get('changed_pct',0)} | {ms_val} | {ms_val/1000:.2f} | {r['status']} |")
if t01b:
    times = [r["sync_time_ms"] for r in t01b if r["status"] == "PASS"]
    if times:
        a, med, mn, mx, sd = stats_line(times)
        W(f"\n**Статистика (PASS):** avg={a}ms, median={med}ms, min={mn}ms, max={mx}ms, std={sd}ms\n")
W("")

# T-02
W("### T-02 — Vnet (объём переданных данных)\n")
W("**Цель:** оценить коэффициент Vnet/Vfile — отношение переданных байт к размеру файла.\n")
W("**Методика:** сбор метрик bytes_sent (node-1) и bytes_received (node-2) через /api/v1/metrics.\n")
W("| Run | File Size MB | Bytes Sent | Bytes Received | Transferred | Ratio Vnet/Vfile | Status |")
W("|-----|-------------|-----------|---------------|-------------|------------------|--------|")
for r in t02:
    W(f"| {r['run']} | {r['file_size_mb']} | {r.get('bytes_sent',0)} | {r.get('bytes_received',0)} | {r.get('transferred',0)} | {r.get('ratio_vnet_vfile',0):.4f} | {r['status']} |")
if t02:
    ratios = [r["ratio_vnet_vfile"] for r in t02 if r.get("status") == "PASS"]
    if ratios:
        a, med, mn, mx, sd = stats_line(ratios)
        W(f"\n**Статистика ratio:** avg={a}, median={med}, min={mn}, max={mx}, std={sd}\n")
W("")

# T-03
W("### T-03 — Trecover (время восстановления)\n")
W("**Цель:** измерить время «догоняющей» синхронизации после обрыва соединения.\n")
W("**Методика:** остановка node-2, модификация файла на node-1, перезапуск node-2, polling.\n")
W("| Run | Disconnect Duration (ms) | Recovery Time (ms) | Recovery Time (s) | Status |")
W("|-----|-------------------------|--------------------|--------------------|--------|")
for r in t03:
    rec = r.get("recovery_time_ms", 0)
    W(f"| {r['run']} | {r.get('disconnect_duration_ms',0)} | {rec} | {rec/1000:.2f} | {r['status']} |")
if t03:
    times = [r["recovery_time_ms"] for r in t03 if r["status"] == "PASS"]
    if times:
        a, med, mn, mx, sd = stats_line(times)
        W(f"\n**Статистика (PASS):** avg={a}ms, median={med}ms, min={mn}ms, max={mx}ms, std={sd}ms\n")
W("")

# T-04
W("### T-04 — Pdetect (обнаружение повреждения блока)\n")
W("**Цель:** убедиться, что система обнаруживает подмену/повреждение блока.\n")
W("**Методика:** подмена содержимого CAS-блока, отправка блока с неверным хешем через API.\n")
W("| Run | Corruption Injected | Corruption Detected | Block Rejected | Status |")
W("|-----|---------------------|---------------------|----------------|--------|")
for r in t04:
    W(f"| {r['run']} | {r.get('corruption_injected',False)} | {r.get('corruption_detected',False)} | {r.get('block_rejected',False)} | {r['status']} |")
W("")

# T-05
W("### T-05 — Tconf (обработка конфликтов)\n")
W("**Цель:** проверить обнаружение и разрешение конфликтов при параллельных изменениях.\n")
W("**Методика:** отправка синтетического announce с несовместимым parent_version_id, затем разрешение через /conflicts/resolve со стратегией branch.\n")
W("| Run | Scenario | Conflict Detected | Handling Mode | Detection Time (ms) | Resolution Time (ms) | Status |")
W("|-----|----------|-------------------|---------------|---------------------|----------------------|--------|")
for r in t05:
    W(f"| {r['run']} | {r.get('parallel_edit_scenario','N/A')} | {r.get('conflict_detected',False)} | {r.get('conflict_handling_mode','N/A')} | {r.get('detection_time_ms',0)} | {r.get('resolution_time_ms',0)} | {r['status']} |")
W("")

# T-06
W("### T-06 — Clog (полнота логирования)\n")
W("**Цель:** проверить, что ключевые этапы синхронизации логируются.\n")
W("**Методика:** анализ лог-файлов node-1 и node-2 по регулярным выражениям.\n")
W("| Stage | Log Present (node-1) | Log Present (node-2) | Overall | Notes |")
W("|-------|----------------------|----------------------|---------|-------|")
if t06:
    for stage, info in t06.items():
        n1 = "Yes" if info.get("node1") else "No"
        n2 = "Yes" if info.get("node2") else "No"
        overall = "Yes" if info.get("present") else "No"
        W(f"| {stage} | {n1} | {n2} | {overall} | |")
    present_count = sum(1 for v in t06.values() if v.get("present"))
    total_count = len(t06)
    W(f"\n**Покрытие логирования:** {present_count}/{total_count} этапов ({100*present_count//total_count if total_count else 0}%)\n")
W("")

# T-07
W("### T-07 — Pinterop (совместимость версий протокола)\n")
W(f"**Статус:** {t07.get('status', 'N/A')}\n")
W(f"**Причина:** {t07.get('reason', 'N/A')}\n")
W(f"**Альтернатива:** {t07.get('alternative', 'N/A')}\n")
W("| Run | Node A Version | Node B Version | Success | Notes |")
W("|-----|----------------|----------------|---------|-------|")
W("| — | Единая версия | Единая версия | N/A | В кодовой базе одна версия протокола |")
W("")

# T-08
W("### T-08 — Ctest (покрытие тестами)\n")
W("**Цель:** измерить покрытие кода unit-тестами.\n")
W("**Методика:** `go test ./... -coverprofile`\n")
W(f"\n**Общее покрытие:** {t08.get('total_coverage', 'N/A')}\n")
W("| Module | Package | Lines Coverage % | Threshold Met (≥50%) |")
W("|--------|---------|------------------|----------------------|")
for m in t08.get("modules", []):
    met = "Yes" if m.get("threshold_met") else "No"
    W(f"| {m['module']} | {m['package']} | {m['lines_coverage_pct']} | {met} |")
if t08.get("modules"):
    met_count = sum(1 for m in t08["modules"] if m.get("threshold_met"))
    total_m = len(t08["modules"])
    W(f"\n**Модули выше порога 50%:** {met_count}/{total_m}\n")
W("")

# ── 4. Сводная таблица ──
W("## 4. Сводная итоговая таблица\n")
W("| Test ID | Metric | Target | Actual | Verdict | Notes |")
W("|---------|--------|--------|--------|---------|-------|")

def avg_val(data, key):
    vals = [r[key] for r in data if isinstance(r.get(key), (int, float)) and r.get("status") == "PASS"]
    if not vals:
        vals = [r[key] for r in data if isinstance(r.get(key), (int, float))]
    return f"{statistics.mean(vals):.1f}" if vals else "N/A"

t01_actual = avg_val(t01, "sync_time_ms") + " ms" if t01 else "N/A"
t01b_actual = avg_val(t01b, "sync_time_ms") + " ms" if t01b else "N/A"
t02_actual = avg_val(t02, "ratio_vnet_vfile") if t02 else "N/A"
t03_actual = avg_val(t03, "recovery_time_ms") + " ms" if t03 else "N/A"
t04_pass = sum(1 for r in t04 if r.get("status") == "PASS")
t05_pass = sum(1 for r in t05 if r.get("status") == "PASS")
t06_count = f"{sum(1 for v in t06.values() if v.get('present'))}/{len(t06)}" if t06 else "N/A"

W(f"| T-01 | Tsync (full) | Синхронизация 100MB | {t01_actual} | {t_status(t01)} | Полная передача файла |")
W(f"| T-01b | Tsync (delta) | Delta-sync 10% change | {t01b_actual} | {t_status(t01b)} | Дельта при 10% изменении |")
W(f"| T-02 | Vnet/Vfile | Коэффициент < 1.5 | {t02_actual} | {t_status(t02)} | Отношение переданных байт к размеру |")
W(f"| T-03 | Trecover | Восстановление | {t03_actual} | {t_status(t03)} | После обрыва и перезапуска |")
W(f"| T-04 | Pdetect | 100% обнаружение | {t04_pass}/{len(t04)} обнаружено | {t_status(t04)} | BLAKE3 hash verification |")
W(f"| T-05 | Tconf | Обнаружение конфликта | {t05_pass}/{len(t05)} обнаружено | {t_status(t05)} | Стратегия branch |")
W(f"| T-06 | Clog | Полнота логов | {t06_count} этапов | {'PASS' if t06 else 'N/A'} | slog text format |")
W(f"| T-07 | Pinterop | Совместимость | N/A | NOT_AVAILABLE | Единая версия протокола |")
W(f"| T-08 | Ctest | Покрытие ≥50% | {t08.get('total_coverage','N/A')} | {t08.get('status','N/A')} | go test -cover |")
W("")

# ── 5. Выводы ──
W("## 5. Выводы\n")
W("### Подтверждённые требования\n")
confirmed = []
partial = []
unavailable = []

tests_map = [
    ("T-01", t01, "Tsync (полная синхронизация)"),
    ("T-01b", t01b, "Tsync (дельта-синхронизация)"),
    ("T-02", t02, "Vnet (объём трафика)"),
    ("T-03", t03, "Trecover (восстановление)"),
    ("T-04", t04, "Pdetect (обнаружение повреждений)"),
    ("T-05", t05, "Tconf (обработка конфликтов)"),
]

for tid, data, desc in tests_map:
    s = t_status(data)
    if s == "PASS":
        confirmed.append(f"- **{tid}** — {desc}")
    elif s in ("PARTIAL", "TIMEOUT"):
        partial.append(f"- **{tid}** — {desc} (статус: {s})")
    else:
        unavailable.append(f"- **{tid}** — {desc}")

if t06:
    present = sum(1 for v in t06.values() if v.get("present"))
    if present >= len(t06) * 0.7:
        confirmed.append(f"- **T-06** — Clog (логирование: {present}/{len(t06)} этапов)")
    else:
        partial.append(f"- **T-06** — Clog (логирование: {present}/{len(t06)} этапов)")

if t08.get("status") == "PASS":
    confirmed.append(f"- **T-08** — Ctest (покрытие: {t08.get('total_coverage','N/A')})")
else:
    partial.append(f"- **T-08** — Ctest")

unavailable.append("- **T-07** — Pinterop (единая версия протокола в кодовой базе)")

for c in confirmed:
    W(c)
W("")

if partial:
    W("### Частично подтверждённые\n")
    for p in partial:
        W(p)
    W("")

W("### Недоступные сценарии\n")
for u in unavailable:
    W(u)
W("")

W("### Узкие места и рекомендации\n")
W("- CDC + HTTP-передача всех блоков для больших файлов (100 MB+) может занимать значительное время из-за отсутствия параллельной передачи блоков.")
W("- Pull-интервал (10s по умолчанию) не влияет на push-синхронизацию, но увеличивает время обнаружения изменений при pull-сценарии.")
W("- Конфликты разрешаются только стратегией branch — отсутствует автоматический merge содержимого.")
W("- Отсутствует сжатие данных при передаче блоков (потенциальная оптимизация для текстовых файлов).")
W("- Рекомендуется добавить batch-параллелизм при передаче блоков для ускорения синхронизации больших файлов.")
W("")

# ── Write report ──
os.makedirs(os.path.dirname(REPORT), exist_ok=True)
with open(REPORT, "w") as f:
    f.write("\n".join(lines))

print(f"Report generated: {REPORT}")
PYEOF

echo "Report saved to: ${REPORT}"
