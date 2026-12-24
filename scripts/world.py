"""Convert Natural Earth 1:50m GeoJSON to compact offline map assets."""
import json
import sys
from pathlib import Path

def features(filename):
    return json.loads(Path(filename).read_text())["features"]

countries = []
for item in features(sys.argv[1]):
    geom, prop = item["geometry"], item["properties"]
    polygons = geom["coordinates"] if geom["type"]=="MultiPolygon" else [geom["coordinates"]]
    path = "".join("M"+" ".join(f"{x:.3f},{-y:.3f}" for x,y in ring)+"Z"
                   for polygon in polygons for ring in polygon)
    countries.append([prop["NAME"],prop["LABEL_X"],prop["LABEL_Y"],prop["LABELRANK"],path])

places = []
for item in features(sys.argv[2]):
    prop = item["properties"]
    x,y = item["geometry"]["coordinates"]
    places.append([prop["name"],prop["adm0name"],round(x,5),round(y,5),prop["pop_max"]])
places.sort(key=lambda c:-c[4])
Path("web/world.json").write_text(json.dumps([countries,places],separators=(",",":")))
