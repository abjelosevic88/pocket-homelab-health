# API

Everything is under `/api/v1`, JSON in and out. Authenticate with a session cookie (the UI), a personal token (`Authorization: Bearer ph_…`, Settings → API & shortcuts), a Pocket Core device/user token, or a Pocket Core link token (`pcx_…`, scopes below). Dates are `YYYY-MM-DD`; times are RFC 3339 with an offset.

## Pushing data in

### `POST /ingest/hae` — Health Auto Export

The body the iOS app *Health Auto Export* sends from a "REST API" automation (`{"data":{"metrics":[…],"workouts":[…]}}`). Every metric it offers is accepted; known ones are mapped to the catalog and converted to canonical units, unknown ones are kept under their own name. `heart_rate` rows with `Avg/Min/Max`, `blood_pressure` with `systolic/diastolic` and `sleep_analysis` (one row per night with the stages) are understood. Workouts carry distance, energy, heart rate, elevation and weather. A window sent twice updates the earlier samples (unique per metric, start time, source and device).

Returns `{"samples": n, "workouts": n, "sleep": n, "skipped": n, "unknown": [...], "days": n}`.

### `POST /ingest` — Pocket Health format

```json
{
  "samples":  [{"metric": "weight", "at": "2025-10-23T07:30:00+02:00", "value": 80.4, "unit": "kg", "device": "Withings", "note": ""}],
  "workouts": [{"kind": "running", "plan_name": "Strides 6×20 s", "plan_id": "5B0E…", "series_step": 0, "start": "2025-10-23T07:00:00+02:00", "end": "2025-10-23T07:35:00+02:00", "distance_m": 5200, "energy_kcal": 310, "avg_hr": 151, "max_hr": 171, "elevation_m": 42,
                "total_kcal": 390, "temperature": 12, "humidity": 70, "route": [[44.7712, 17.1913, 162.5, 0], [44.7716, 17.1918, 163.0, 9]],
                "series": {"heart_rate": [[0, 98], [5, 112]], "speed": [[0, 3.1], [5, 3.4]], "distance": [[0, 0], [5, 16]]},
                "segments": [{"kind": "interval", "purpose": "work", "label": "Work 1", "goal": "400 m", "start_s": 600, "end_s": 690,
                              "target": {"type": "speed", "min": 4.76, "max": 5.26, "metric": "current"}}],
                "effort": 7, "effort_estimated": 6}],
  "symptoms": [{"name": "Headache", "at": "2025-10-23T09:00:00+02:00", "end": "2025-10-23T11:00:00+02:00", "severity": 3, "external_id": "…"}],
  "ecgs": [{"at": "…", "duration_s": 30, "classification": "sinus_rhythm", "avg_hr": 64, "symptoms_status": "none", "sampling_hz": 128, "voltages": [12, 15, …], "external_id": "…"}],
  "audiograms": [{"at": "…", "points": [[1000, 15, 20], [4000, 25, null]], "external_id": "…"}],
  "profile": {"birth_date": "1988-04-12", "sex": "male", "blood_type": "A+", "skin_type": "III", "wheelchair": false},
  "sleep":    [{"start": "2025-10-22T23:10:00+02:00", "end": "2025-10-23T06:40:00+02:00", "asleep_min": 408, "deep_min": 66, "rem_min": 84, "core_min": 258, "awake_min": 42}]
}
```

`metric` is a catalog key (`GET /catalog`), a Health Auto Export name or an `HKQuantityTypeIdentifier…`. `unit` is optional and converted (`lb`, `mi`, `°F`, `mmol/L`, `fl oz`…). `?source=myapp` names the source (default `api`; a link token's app slug when through Pocket Core). Pair metrics (blood pressure) take `value` and `value2`. A sample that stands for a stretch of time (an hour's average or sum) may carry `end`, and an average its `min` and `max`. A night sent again from the same source with a different start replaces the earlier copy. The Pocket Homelab app pushes here with `?source=pocket-homelab`.

### `POST /samples` — one reading

`{"metric": "water", "value": 250, "unit": "mL", "at": "…", "note": ""}` → 201 with the sample. `PUT /samples/{id}` (value, value2, at, note), `DELETE /samples/{id}`.

### `POST /workouts`, `POST /sleep`

Same fields as above, one at a time. `PUT/DELETE /workouts/{id}`, `POST /workouts/{id}/habit {"habit_id": n}` ticks a Pocket Habits habit for it, `GET /workouts/{id}/route[?fresh=1]` is the workout's route: the one the phone sent with it (`source: "phone"`, also `track` with altitude and seconds from the start, `heart_rate`, `place`), else the one Pocket Movement recorded between start and end (`source: "movement"`, `points`, `distance_m`, `bounds`; cached a day), `GET /workouts/{id}/track[?unit=km|mi][&step=5|native]` is everything recorded along the workout: `series` (as recorded, at the device's own rate when the phone sent that; `step=N` averages them into N-second buckets, the distance a running total at each bucket's end; `series_step` is the spacing returned, `recorded_step` the one stored, 0 = native) (key → `[[seconds from the start, value], …]`; `heart_rate` bpm, `speed` m/s, `power` W, `cadence` per minute, `distance` m running total, `stride_length` m, `ground_contact` ms, `vertical_oscillation` cm — a reading at t covers the few seconds from t), `segments` (laps, segments, planned intervals with `purpose` warmup/work/recovery/cooldown and `goal`, multisport activities; a planned step with a `target` gets it back with `range_min`/`range_max` (a zone turned into bpm or W from the zones in Settings, `zones_from` settings|estimated), `actual` (the step's average in the target's units, speed in m/s), `status` in|below|above and `in_pct`/`below_pct`/`above_pct` — the share of the step's time inside, under and over the range, from the series — and `covered_s`) and `splits`, each part with `duration_s`, `distance_m`, `pace_s_km`, `speed_ms`, `hr_avg`, `hr_max`, `power_avg`, `cadence_avg` and `climb_m`; `route` too, except for a linked app (`health:read` gets the numbers, not the places). `POST /workouts/{id}/route/apply` copies that distance onto the workout, `DELETE /sleep/{id}`.
Workout extras:

- `plan_name` (or `title`) and `plan_id` — the planned (WorkoutKit custom) workout the session ran. The plan's name becomes the workout's `name` (a copy sent later without it keeps it); `GET /workouts?plan_id=` lists every session of a plan.
- `series` points may come at any spacing, fractions of a second included, up to 28 800 per series. `series_step` says what was sent: `0` = the device's own (native) rate, else seconds; left out it is worked out from the points.
- A segment's `target` is the step's alert target: `type` `heart_rate` (bpm), `heart_rate_zone` (`zone`), `speed` (m/s), `pace` (s/km, stored as speed), `cadence` (per minute), `power` (W) or `power_zone` (`zone`); `min` and `max` for a range, `min` alone for a threshold; `metric` `current` (default) or `average`.

### Imports

- `POST /import/apple` — multipart `file` = Apple Health `export.zip` or `export.xml`, optional `since` (date). Returns `202` with a job; poll `GET /imports/{id}` (`status` running/done/error, `progress`, counts).
- `POST /import/csv?metric=weight&source=scale` — CSV body or multipart `file`; columns `date,value[,unit][,note]` or `date,metric,value[,unit]` (header optional).
- `POST /import` — a JSON export (below) merged into the caller's data. It only adds what is not there yet (a goal you already set stays), so the same file twice adds nothing; the answer counts what was added.
- `GET /sources` — last write per source, devices seen, recent imports. `DELETE /sources/{source}` removes everything a source sent. `POST /rollup` recomputes every day.

## Reading

- `GET /catalog` — metrics (key, name, unit, imperial unit, aggregation, category, icon, colour), categories, workout kinds, the manual ones.
- `GET /metrics[?all=1]` — the person's metrics with data: days, first/last, latest value, 7-day sparkline, change vs last week, goal.
- `GET /metrics/{key}?range=w|m|3m|6m|y|all[&to=date]` — daily points, weekly averages, stats (avg/min/max/sum, change vs the previous period, trend per week for last-value metrics), goal + days met + streaks, latest, recent samples, weekday pattern.
- `GET /metrics/{key}/samples?from&to&limit` — raw samples.
- `GET /home?date=` — the Today page. `GET /dashboard` — a few numbers for a Homepage widget (`steps`, `active_kcal`, `exercise_min`, `sleep_text`, `resting_hr`, `weight_text`, `workouts_week`, `goals_text`, `meds_due`).
- `GET /day/{date}` (also `/summary/{date}`) — one day: every metric's number, workouts, nights, goals met, a one-line summary; medications and symptoms only for the person themselves (never for a link).
- `GET /overlay?from&to` — workouts (timed) and nights (all-day) as items for Pocket Calendar.
- `GET /workouts?from&to&kind&plan_id&limit&offset`, `GET /workouts/{id}`, `GET /workouts/stats?range=`, `GET /workouts/kinds`.
- `GET /sleep?range=|from&to&limit`.
- `GET /goals` — with today's value, percent, met, streaks, days met of the last 30. `PUT /goals/{metric} {"target", "direction": "at_least"|"at_most", "active"}`, `DELETE /goals/{metric}`.
- `GET /medications[?all=1]`, `POST /medications`, `PUT/DELETE /medications/{id}`, `GET /medications/day/{date}` (slots with status), `POST /medications/{id}/log {"date","slot","status":"taken"|"skipped","taken_at","note"}` (`slot` empty = an extra dose), `DELETE /medications/log/{id}`, `GET /medications/log?from&to`.
- `GET /ecgs` (newest first, without traces), `GET /ecgs/{id}` (with `voltages` in µV at `sampling_hz`), `GET /audiograms` (`points`: `[Hz, left dB HL, right dB HL]`). Owner only, like symptoms.
- `GET /symptoms?range|from&to&limit`, `POST /symptoms {"name","severity":1-5,"at","duration_min","note","tags"}`, `PUT/DELETE /symptoms/{id}`, `GET /symptoms/names`.
- `GET /rules`, `POST /rules {"trigger":"workout"|"goal","match":"any"|kind|metric,"habit_id","habit_name"}`, `PUT/DELETE /rules/{id}`, `GET /habits/list` (habits from Pocket Habits through the connection in effect), `POST /habits/mark-now`.
- `GET /insights?range=` — trends, weekday patterns, workouts, sleep regularity, correlations, weather split, goals.
- `GET /weather?from&to`, `POST /weather/refresh`, `GET /weather/geocode?q=`.
- `POST /ai/recap {"range"}`, `POST /ai/ask {"question","range"}`, `GET /ai/status`, `GET /ai/models`.
- `GET /export.json`, `GET /export.csv` (one row per day, one column per metric), `GET /backup` (admin).
- `GET /pocket/portable` — Pocket Move can copy your health data out and bring it in (the exports above, `POST /import` and `POST /import/apple`), under the link scopes `move:export` and `move:import`.
- `GET /pocket/records` — the listed fields only (`docs/records.md` in Pocket Core), for a reader that analyses such as Pocket Insights, under the link scope `pocket:records` (that route only): your daily number per measurement (`measurement`, id `<metric>:<date>`: metric, name, category, date, value, value2, min, max, n, unit), workouts (kind, name, times, duration, distance, energy, heart rate, climb, steps, the town it started in, source, device, effort, plan name, habit id), nights (times and stages in seconds, source, device) and goals. Never notes, routes or series, raw samples, medications, symptoms, ECGs, hearing tests or cycle tracking.

## Pocket Search, Pocket Day and Pocket Hub

Health answers three of the routes every Pocket app can offer (`docs/capabilities.md` in Pocket Core), so Pocket Search, Pocket Day and Pocket Hub find it on their own. Each has its own link scope that opens that one route and nothing else; a signed-in person or a personal token can call them too. They only read, from what is already stored. Medications, symptoms, ECGs, hearing tests and cycle tracking never come out of them, not even for the person themselves. Numbers are in your units (Settings → units), addresses (`url`) are paths in the app. There is no `POST /pocket/capture`: Health has no one-line log to put a quick line through.

| Route | Scope | What |
|---|---|---|
| `GET /pocket/search?q&limit` | `pocket:search` | `{items}`: a measurement by its name (`kind` measurement, at most five, only those you have numbers for: "Weight", snippet "Latest 82.4 kg · today", opens `/metrics/weight`), goals by their measurement's name ("goals" lists them all: "Steps goal", "At least 8,000 steps a day · 6,240 today", opens `/goals`), the planned workouts you ran by their name ("Planned workout · 4 sessions · last 24 Nov 2026", opens `/workouts?plan=…`) and workouts by kind, name, place or notes, newest first ("today, 07:00 · 35 min · 5.20 km · 310 kcal", opens `/workouts/{id}`). Ids are `measurement:weight`, `goal:3`, `plan:…`, `workout:12`. Daily numbers are not searched one by one. Words without a letter or a digit find nothing |
| `GET /pocket/day/{date}[?tz]` | `pocket:day` | `{date, summary, items, metrics}`: what `/day/{date}` reads. Items: the workouts (`time` and `end` in `tz`, `minutes`, `qty` = kilometres with one decimal when there is a distance, `sub` "35 min · 5.20 km · 310 kcal"), the night ("Slept 7h 20m", `sub` "23:10 to 06:40") and the goals met that day (`done`). `summary` is the day's line as `/day` writes it ("9123 steps · slept 7h 20m · running 35 min · resting HR 52 · 82.4 kg"). `metrics` are the first four numbers of the Today page's tiles that have a value that day, sleep left out |
| `GET /pocket/widget` | `pocket:widget` | `{line, metrics, items, url}`: today so far. `line` is your steps against your steps goal ("6,240 of 8,000 steps"), `metrics` last night's sleep and the Today page's next tiles, `items` today's workouts and your daily goals that have a number today ("6,240 of 8,000", `done` once met). Empty before anything came in today |

## Webhook (no Pocket Core needed)

Settings → Notifications → Webhook: the events picked (`webhook_events`, any of the bus topics) are POSTed to `webhook_url` as `{"event", "subject", "sent_at", "source": "pocket-health", "url", "data"}` with `X-Pocket-Event`; with `webhook_secret` set, `X-Pocket-Signature: sha256=<hex HMAC-SHA256 of the raw body>`. Three tries. `health.workout_recorded` data: `workout_id`, `kind`, `name`, `plan_id`, `plan_name`, `date`, `start_at`, `end_at`, `duration_s`, `distance_m`, `energy_kcal`, `avg_hr`, `max_hr`, `source`, `device`, `external_id`, and with `webhook_track` the whole `track` (as `GET /workouts/{id}/track`, without the route). Workouts that started in the last 7 days only. `POST /integrations/test {"which": "webhook"}` sends `health.test`. `notify_workouts` also pushes each new workout through the notifier (ntfy, Apprise, JSON).

## Pocket Core links

Health offers `health:read` (metrics, summaries, workouts, nights, goals, the day and overlay endpoints) and `health:write` (`POST /ingest`, `POST /samples`, `POST /workouts`; a linked app may change only what it wrote). It also offers `pocket:search`, `pocket:day` and `pocket:widget` for the routes above, each opening only its own route. Health uses Pocket Habits (`habits:read`, `entries:write`), Pocket Movement (`movement:points`) and Pocket AI (`inference:write`).
