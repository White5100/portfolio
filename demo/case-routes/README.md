# Маршрут №2 из материалов кейса

Два направления, собранные из файлов кейсодателя:

- `geometry_forward (LINESTRING).json` → `case-2-forward.json`
- `geometry_reverse (LINESTRING).json` → `case-2-reverse.json`
- остановки и плановые времена — из `op_coordinates.csv` и `Расписание.xls`

Геометрия — OSM, WGS84, порядок `[lon, lat]`. Остановки проверены: все в
пределах 100 м от линии. Координаты в исходном `op_coordinates.csv` были
перепутаны (в колонке `latitude` лежала долгота); конвертер определяет
ориентацию по близости к геометрии.

Загрузить в запущенный стек:

```bash
BASE_URL=http://127.0.0.1:8080 sh scripts/load-case-routes.sh
```

Проверить на реальной телеметрии:

```bash
curl -X POST "$BASE_URL/api/import/csv" -H 'Content-Type: application/json' \
  -d "$(jq -Rs '{name:"case1",route_id:"case-2-forward",csv:.}' case1.csv)"
```

Ожидаемый результат для `case1.csv`: один рейс, сход 714 м (порог 100 м) →
незачёт. Для `case2.csv` на обратном направлении: серия выбросов
отфильтрована, максимальное отклонение ~479 м, а не «сход на 24 км».

Пересобрать файлы из исходников:

```bash
python scripts/import-case.py --dir /path/to/case --out demo/case-routes
```
