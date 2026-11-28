import glob
import json
import math

R = 6371000


def hav(a, b):
    lon1, lat1 = a
    lon2, lat2 = b
    p1, p2 = math.radians(lat1), math.radians(lat2)
    dp = p2 - p1
    dl = math.radians(lon2 - lon1)
    h = math.sin(dp / 2) ** 2 + math.cos(p1) * math.cos(p2) * math.sin(dl / 2) ** 2
    return 2 * R * math.asin(math.sqrt(h))


for path in sorted(glob.glob("demo/routes/*.json")):
    route = json.load(open(path, encoding="utf-8"))
    geometry = route["geometry"]
    cumulative = [0]
    for index in range(1, len(geometry)):
        cumulative.append(cumulative[-1] + hav(geometry[index - 1], geometry[index]))
    print(route["id"], "length_m", round(cumulative[-1]), "total_s@8m/s", round(cumulative[-1] / 8))
    for stop in route["stops"]:
        index = min(
            range(len(geometry)),
            key=lambda i: hav(geometry[i], (stop["lon"], stop["lat"])),
        )
        print(
            "  ",
            stop["id"],
            stop["name"],
            "idx",
            index,
            "dist",
            round(cumulative[index]),
            "offset_suggest",
            round(cumulative[index] / 8 / 15) * 15,
            "current",
            stop["scheduled_offset_s"],
        )
