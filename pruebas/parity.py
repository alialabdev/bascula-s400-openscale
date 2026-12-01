# SPDX-License-Identifier: GPL-3.0-or-later
# Copyright (C) 2026 ALIALAB
"""Genera vectores de prueba con el código ORIGINAL de token_extractor.

No importa ni ejecuta el módulo completo: extrae con `ast` solo los métodos
estáticos de cifrado/firma de XiaomiCloudConnector y los ejecuta.
Uso: python3 -I parity.py <ruta a token_extractor.py> <salida.json>
"""
import ast
import json
import sys
import textwrap

src_path, out_path = sys.argv[1], sys.argv[2]
src = open(src_path, encoding="utf-8").read()
tree = ast.parse(src)
cls = next(n for n in tree.body if isinstance(n, ast.ClassDef) and n.name == "XiaomiCloudConnector")
wanted = {"signed_nonce_sec", "generate_enc_signature", "generate_enc_params", "encrypt_rc4", "decrypt_rc4"}
methods = []
for n in cls.body:
    if isinstance(n, ast.FunctionDef) and n.name in wanted:
        seg = textwrap.dedent(ast.get_source_segment(src, n, padded=True))
        methods.append(textwrap.indent("@staticmethod\n" + seg, "    "))
assert len(methods) == len(wanted), [m.splitlines()[1] for m in methods]

code = "import base64, hashlib, hmac, json\nfrom Crypto.Cipher import ARC4\n\nclass XiaomiCloudConnector:\n" + "\n".join(methods)
ns = {}
exec(code, ns)
X = ns["XiaomiCloudConnector"]

vectors = []
cases = [
    ("de", "/v2/homeroom/gethome",
     '{"fg": true, "fetch_share": true, "fetch_share_dev": true, "limit": 300, "app_ver": 7}'),
    ("de", "/v2/device/blt_get_beaconkey", '{"did":"blt.4.1qfpabcdef00","pdid":1}'),
    ("de", "/v2/home/home_device_list",
     '{"home_owner": 1234567890,"home_id": 100200300400,  "limit": 200,  "get_split_device": true, "support_smart_home": true}'),
]
ssecurity = "AAECAwQFBgcICQoLDA0ODw=="          # 16 bytes 00..0f
nonces = ["ERERERERERERIiIiIg==", "q83vASNFZ4mrze8BIzQ=", "AQIDBAUGBwgJCgsM"]
for (server, path, data), nonce in zip(cases, nonces):
    url = "https://" + server + ".api.io.mi.com/app" + path
    signed = X.signed_nonce_sec(nonce, ssecurity)
    params = X.generate_enc_params(url, "POST", signed, nonce, {"data": data}, ssecurity)
    reply = '{"code":0,"message":"ok","result":{"beaconkey":"00112233445566778899aabbccddeeff"}}'
    vectors.append({
        "path": path, "data": data, "ssecurity": ssecurity, "nonce": nonce,
        "signed_nonce": signed, "params": params,
        "reply_plain": reply, "reply_enc": X.encrypt_rc4(signed, reply),
    })

json.dump(vectors, open(out_path, "w"), indent=1)
print("vectores:", len(vectors))
