# SPDX-License-Identifier: GPL-3.0-or-later
# Copyright (C) 2026 ALIALAB
"""Genera los casos de la comparación con openScale (inputs.csv e hydration.csv).

Uso: python3 -I casos_openscale.py <carpeta de salida>
Formato de inputs.csv: edad,varon(0/1),altura,peso,R_250kHz,R_50kHz,hueso_legacy(0/1),bmr_1991(0/1)
"""
import os
import random
import sys

out = sys.argv[1]
random.seed(20261107)
rows = []


def r1(a, b):
    return f"{random.uniform(a, b):.1f}"


# Casos de las pruebas unitarias de openScale (y uno con las bandas invertidas)
for t in [(27, 1, "172", "76.5", "365", "402"), (27, 1, "172", "76.5", "365", "420"), (27, 1, "172", "76.5", "369", "402"),
          (40, 1, "178", "80", "497.6", "543.2"), (70, 1, "170", "80", "520", "610"), (55, 0, "162", "68", "600", "690"),
          (10, 1, "140", "35", "500", "600"), (40, 1, "150", "250", "500", "600"), (30, 1, "175", "75", "50", "600"),
          (27, 1, "172", "76.5", "402", "365")]:
    for bone in "01":
        for bmr in "01":
            rows.append(",".join(map(str, t)) + f",{bone},{bmr}")
# Límites exactos de validación y de dispersión entre bandas
for age in (17, 18, 120, 121):
    for h in ("99.9", "100", "230", "230.1"):
        for w in ("19.9", "20", "60", "250", "250.1"):
            for rl, rh in (("200", "199.9"), ("1500", "1400"), ("1500.1", "600"), ("500", "500"), ("505", "500"), ("505.1", "500")):
                rows.append(f"{age},{random.randint(0, 1)},{h},{w},{rh},{rl},{random.randint(0, 1)},{random.randint(0, 1)}")
# Realistas: incluye bandas invertidas y dispersión pequeña
for _ in range(200000):
    rl = random.uniform(250, 900)
    ratio = random.choice([random.uniform(1.0, 1.02), random.uniform(1.02, 1.25), random.uniform(0.85, 1.0)])
    rh = rl / ratio
    rows.append(f"{random.randint(16, 95)},{random.randint(0, 1)},{r1(140, 205)},{r1(38, 170)},{rh:.1f},{rl:.1f},{random.randint(0, 1)},{random.randint(0, 1)}")
# Amplios: fuera de rango por todos los lados
for _ in range(100000):
    rows.append(f"{random.randint(5, 130)},{random.randint(0, 1)},{r1(80, 250)},{r1(10, 270)},{r1(100, 1700)},{r1(100, 1700)},{random.randint(0, 1)},{random.randint(0, 1)}")
open(os.path.join(out, "inputs.csv"), "w").write("\n".join(rows) + "\n")

hy = []
for _ in range(50000):
    def v():
        return "null" if random.random() < 0.05 else f"{random.uniform(300, 700):.1f}"
    a = v()
    bb = a if random.random() < 0.03 else v()
    hy.append(f"{a},{bb},{v()},{v()}")
open(os.path.join(out, "hydration.csv"), "w").write("\n".join(hy) + "\n")
print("casos:", len(rows), "hidratación:", len(hy))
