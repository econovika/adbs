# Лабораторный проект

[![labs](https://github.com/{your_username}/{your_repo}/actions/workflows/energosbyt.energosbyt.lab.yml/badge.svg)](https://github.com/{your_username}/{your_repo}/actions/workflows/energosbyt.energosbyt.lab.yml)

Backend-сервис вымышленной ЖКХ-компании для практики по курсу «Архитектура систем обработки больших данных».

## С чего начать

1. **‼️ Настройте репозиторий** — проведите обязательную настройку контрибьюторов и защиты ветки (см. ниже)
2. **[Лабораторные работы](https://github.com/sitnikovik/abds/tree/master/lab)** — технические задания для каждой лабораторной работы
3. **[CONTRIBUTING.md](CONTRIBUTING.md)** — требования к структуре проекта, процесс разработки и проверки
4. **[Документация курса](https://github.com/sitnikovik/abds)** — методические материалы и дополнительные ресурсы

> [!IMPORTANT]
> Поменяйте `{your_username}` и `{your_repo}` в badge на ваши имя пользователя и название репозитория.

---

## Лабораторная работа №1. SCD в ClickHouse

### Запуск и проверка

```bash
# 1. Поднять ClickHouse и HTTP-сервис
make run

# 2. Создать схему, сгенерировать и загрузить датасеты
make setup

# 3. Проверить доступность сервиса
curl http://localhost:8080/ping

# 4. Очистить данные и остановить контейнеры
make teardown
make stop
```

### Обоснование ключей сортировки и партиционирования

#### Ключи сортировки (`ORDER BY`)

Ключи сортировки выбраны исходя из паттернов чтения/записи HTTP-сервиса и требований к дедупликации строк в движках семейства `MergeTree`:

- **`dim_realty` (`ORDER BY id`)** и **`dim_gauges` (`ORDER BY id`)**: точечный поиск объектов недвижимости и счётчиков по первичному идентификатору (`GET /realty/{id}` и валидация при привязке счётчика / передаче показаний).
- **`dim_tariffs` (`ORDER BY (id, valid_from)`)**: движок `ReplacingMergeTree(updated_at)`. Тарифы версионируются по интервалам (SCD 2). Составной ключ `(id, valid_from)` гарантирует, что разные исторические версии одного тарифа не схлопнутся при фоновом слиянии, а перезаписываться будет только конкретная версия при её обновлении.
- **`dim_users` (`ORDER BY id`)**: движок `ReplacingMergeTree(updated_at)`. Обеспечивает быстрый поиск собственника (`GET /users/{id}`) и схлопывание старых версий записи при обновлении ФИО (SCD 1) или телефона (SCD 3) с сохранением строки с максимальным `updated_at`.
- **`fact_gauge_bindings` (`ORDER BY (realty_id, gauge_id, version)`)**: движок `VersionedCollapsingMergeTree(sign, version)`. Все операции установки и замены счётчика выполняются в разрезе объекта недвижимости (`POST /realty/{id}/gauges`). Включение `version` в ключ сортировки необходимо для корректного схлопывания пар строк со `sign = 1` и `sign = -1` одной версии.
- **`fact_meter_readings` (`ORDER BY (realty_id, reading_date)`)**: движок `ReplacingMergeTree(created_at)`. Основной запрос сервиса (`GET /realty/{id}/readings?date_from=...&date_to=...`) фильтрует показания по объекту недвижимости и диапазону дат. Ключ `(realty_id, reading_date)` также задаёт гранулярность дедупликации: при повторной подаче показаний за ту же дату по объекту побеждает запись с более поздним `created_at`.
- **`fact_invoice` (`ORDER BY (realty_id, deadline)`)**: счета запрашиваются по объекту недвижимости (`GET /realty/{id}/invoices`). Наличие `realty_id` на первом месте в ключе локализует все счета конкретной квартиры в одном диапазоне гранул.

#### Партиционирование (`PARTITION BY`)README

Явное партиционирование (`PARTITION BY`) в таблицах **не задавалось** по следующим причинам:

1. **Небольшой объём данных**: согласно ТЗ, размер самой крупной таблицы `fact_meter_readings` составляет ~1,1 млн строк за 3 года, а `fact_invoice` — 36 000 строк. Для ClickHouse такой объём легко помещается в несколько кусков (parts) без необходимости дробления на партиции.
2. **Защита от `Too many parts`**: при поступлении единичных `INSERT`-запросов через HTTP API (корректировки показаний, обновление пользователей, привязка счётчиков) партиционирование (например, по дням) создавало бы множество мелких партов и лишнюю нагрузку на фоновые слияния (merges).
3. **Эффективность первичного индекса**: фильтр по `realty_id` в начале `ORDER BY` уже отсекает >99% лишних гранул при выборках по конкретному объекту.

### Проверка SCD-сценариев

Ниже приведены сценарии проверки работы медленно меняющихся измерений и движков ClickHouse через HTTP API и SQL-запросы.

#### 1. Собственник сменил фамилию (SCD 1)

При обновлении `fio` старое значение перезаписывается без сохранения истории.

```bash
curl -X PATCH http://localhost:8080/users/1   -H "Content-Type: application/json"   -d '{"fio": "Петрова Анна Сергеевна"}'

curl http://localhost:8080/users/1
```

**SQL-проверка:**

```sql
SELECT id, fio, phone, phone_prev, updated_at
FROM energosbyt.dim_users_dist FINAL
WHERE id = 1;
```

**Что показывает:** возвращает одну актуальную строку с новым значением `fio = 'Петрова Анна Сергеевна'`. Старое ФИО в актуальном срезе `FINAL` отсутствует.

#### 2. Собственник сменил телефон дважды (SCD 3)

При изменении номера телефона текущий номер переносится в `phone_prev`, а новый записывается в `phone`.

```json
{"id":1,"fio":"Петрова Анна Сергеевна","phone":"+79000000001","phone_prev":""}
```

```bash
# Первая смена телефона
curl -X PATCH http://localhost:8080/users/1   -H "Content-Type: application/json"   -d '{"phone": "+79111111111"}'

# Вторая смена телефона
curl -X PATCH http://localhost:8080/users/1   -H "Content-Type: application/json"   -d '{"phone": "+79222222222"}'

curl http://localhost:8080/users/1
```

**SQL-проверка:**

```sql
SELECT id, fio, phone, phone_prev, updated_at
FROM energosbyt.dim_users_dist FINAL
WHERE id = 1;
```

**Что показывает:** `phone` содержит `+79222222222`, `phone_prev` хранит предыдущий номер `+79111111111`, а самый первый исходный телефон больше не хранится (ограничение глубины истории SCD 3 одним предыдущим значением).

```json
{"id":1,"fio":"Петрова Анна Сергеевна","phone":"+79222222222","phone_prev":"+79111111111"}
```

#### 3. Изменился тариф с 1 ноября (SCD 2)

Для одного тарифа в `dim_tariffs` хранятся несколько строк с непересекающимися интервалами `[valid_from, valid_to)`.

```json
{"id":1,"name":"День-Ночь v1","price_day_kwph":550,"price_night_kwph":275,"valid_from":"2023-01-01 00:00:00","valid_to":"2024-07-01 00:00:00"}
{"id":1,"name":"День-Ночь v2","price_day_kwph":620,"price_night_kwph":310,"valid_from":"2024-07-01 00:00:00","valid_to":"2099-01-01 00:00:00"}
```

```bash
# Тариф до 1 июля
curl "http://localhost:8080/tariffs?date=2023-05-01"

# Тариф после 1 июля
curl "http://localhost:8080/tariffs?date=2024-08-01"
```

**SQL-проверка:**

```sql
SELECT id, name, price_day_kwph, price_night_kwph, valid_from, valid_to
FROM energosbyt.dim_tariffs_dist FINAL
ORDER BY id, valid_from;
```

**Что показывает:** в таблице присутствуют две (или более) версии тарифа с разными ставками `price_day_kwph` / `price_night_kwph`: старая версия закрыта датой окончания (`valid_to`), а новая действует с `valid_from` до `2099-01-01 00:00:00`. Запросы на разные даты возвращают соответствующую моменту времени версию.

#### 4. Пересчёт счёта за старый месяц (SCD 2)

При пересчёте суммы счёта за прошлый период цена берётся по версии тарифа, действовавшей на дату выставления счёта (`fact_invoice.created_at`), а не по текущему тарифу.

**SQL-проверка:**

```sql
SELECT
    i.realty_id,
    i.deadline,
    i.created_at AS invoice_date,
    i.day_kw,
    i.night_kw,
    i.price AS stored_price,
    (i.day_kw * t.price_day_kwph + i.night_kw * t.price_night_kwph) AS recalculated_price,
    t.valid_from,
    t.valid_to
FROM energosbyt.fact_invoice_dist AS i
    GLOBAL INNER JOIN (
    SELECT * FROM energosbyt.dim_tariffs_dist FINAL
) AS t
ON i.tariff_id = t.id
WHERE i.realty_id = 1
  AND i.created_at >= t.valid_from
  AND i.created_at < t.valid_to
ORDER BY i.deadline;
```

**Что показывает:** `recalculated_price` совпадает со `stored_price` во всех исторических периодах, так как условие `i.created_at >= t.valid_from AND i.created_at < t.valid_to` выбирает версию тарифа, актуальную на дату выставления конкретного счёта.

#### 5. Корректировка показания (`ReplacingMergeTree`)

Повторная отправка показаний за ту же дату добавляет новую строку с более поздним `created_at`, не удаляя старую.

```bash
# Первичная подача показаний за 2026-10-01
curl -X POST http://localhost:8080/realty/1/readings   -H "Content-Type: application/json"   -d '{"user_id": 1, "gauge_id": 1, "tariff_id": 1, "reading_date": "2026-10-01", "day_kw": 1200, "night_kw": 300}'

# Корректировка за ту же дату
curl -X POST http://localhost:8080/realty/1/readings   -H "Content-Type: application/json"   -d '{"user_id": 1, "gauge_id": 1, "tariff_id": 1, "reading_date": "2026-10-01", "day_kw": 1250, "night_kw": 310}'

curl "http://localhost:8080/realty/1/readings?date_from=2026-10-01&date_to=2026-10-01"
```

**SQL-проверка:**

```sql
-- 1. Физически в таблице до фонового слияния видны обе версии:
SELECT realty_id, reading_date, day_kw, night_kw, created_at
FROM energosbyt.fact_meter_readings_dist
WHERE realty_id = 1 AND reading_date = '2026-10-01'
ORDER BY created_at;

-- 2. С модификатором FINAL возвращается только последняя корректировка:
SELECT realty_id, reading_date, day_kw, night_kw, created_at
FROM energosbyt.fact_meter_readings FINAL
WHERE realty_id = 1 AND reading_date = '2026-10-01';
```

**Что показывает:** без `FINAL` видны обе записи (старая `1200/300` и новая `1250/310`), а запрос с `FINAL` (и HTTP-ручка) возвращает строго одну итоговую строку со значениями `1250` и `310`.

#### 6. Замена счётчика (`VersionedCollapsingMergeTree`)

При установке нового счётчика на объект старая активная привязка аннулируется строкой со `sign = -1` и тем же `version`, после чего добавляется новая привязка со `sign = 1` и `version + 1`.

```bash
curl -X POST http://localhost:8080/realty/1/gauges   -H "Content-Type: application/json"   -d '{"gauge_id": 1003}'
```

**SQL-проверка:**

```sql
-- 1. Сырые события (установка v=2, аннулирование v=2, новая установка v=3):
SELECT realty_id, gauge_id, sign, version, created_at
FROM energosbyt.fact_gauge_bindings_dist
WHERE realty_id = 1
ORDER BY version, sign DESC;

-- 2. Актуальное состояние после схлопывания пар (+1 / -1):
SELECT realty_id, gauge_id, sign, version, created_at
FROM energosbyt.fact_gauge_bindings_dist FINAL
WHERE realty_id = 1;
```

**Что показывает:** в необработанной таблице видны три записи: установка старого счётчика (`sign = 1, version = 2`), его отмена (`sign = -1, version = 2`) и новая установка (`sign = 1, version = 3`). Запрос с `FINAL` схлопывает пару `version = 1` и возвращает единственную активную привязку счётчика `gauge_id = 2` с `version = 3`.

#### 7. Ошибочная строка с лишним нулём (`DELETE`)

Для удаления ошибочно внесённой записи используется легковесное удаление `DELETE FROM`.

```bash
# Ошибочная передача 12500 кВт·ч вместо 1250
curl -X POST http://localhost:8080/realty/1/readings   -H "Content-Type: application/json"   -d '{"user_id": 1, "gauge_id": 1, "tariff_id": 1, "reading_date": "2026-10-02", "day_kw": 12500, "night_kw": 300}'
```

**SQL-проверка:**

```sql
-- 1. Убеждаемся, что ошибочная строка попала в таблицу
SELECT realty_id, reading_date, day_kw, night_kw, created_at
FROM energosbyt.fact_meter_readings FINAL
WHERE realty_id = 1 AND reading_date = '2026-10-02' AND day_kw = 12500;

-- 2. Удаляем ошибочную строку
DELETE FROM energosbyt.fact_meter_readings
WHERE realty_id = 1 AND reading_date = '2026-10-02' AND day_kw = 12500;

-- 3. Проверяем, что строка больше не возвращается
SELECT count()
FROM energosbyt.fact_meter_readings FINAL
WHERE realty_id = 1 AND reading_date = '2026-10-02' AND day_kw = 12500;

-- 0
```

**Что показывает:** после выполнения `DELETE` последний запрос возвращает `0` — ошибочная запись удалена и больше не участвует ни в выборках `FINAL`, ни в ответах HTTP-сервиса.

---

## Настройка репозитория

### Защита основной ветки

После создания репозитория из шаблона **обязательно настройте правила защиты для ветки `main`**:

1. Откройте **Settings** → **Branches** → **Add classic branch protection rule**
2. В поле **Branch name pattern** укажите: `main`
3. Включите следующие опции:
   - **Require a pull request before merging**
     - Require approvals: **1**: требует минимум одного одобрения перед слиянием
   - ***Require status checks to pass before merging***
     - Выберите *"autograder"*: проверит все лабораторные работы автоматически
     - ***Require branches to be up to date before merging*** (рекомендуется):
     требует, чтобы ветка PR была синхронизирована с последними изменениями из основной ветки перед слиянием
   - ***Do not allow bypassing the above settings***: запрещает обход настроек защиты ветки
4. Нажмите **Create** или **Save changes**

> ⚠️ **Важно:** Без этих настроек автоматические проверки не будут блокировать PR с ошибками.

### Добавление коллабораторов

Чтобы преподаватели могли проводить код-ревью:

1. Откройте **Settings** → **Collaborators**
2. Нажмите **Add people**
3. Добавьте всех кто есть в списке ревьюеров в файле [CODEOWNERS](CODEOWNERS)
4. Выберите роль: **Write** (или выше), иначе ревьюер не сможет одобрить PR

## Помощь

Возникли вопросы? → [@sitnikovik](https://t.me/sitnikovik)
