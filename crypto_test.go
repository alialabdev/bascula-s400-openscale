// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 ALIALAB

package main

import (
	"encoding/json"
	"os"
	"testing"
)

// TestParityWithTokenExtractor compara el cifrado con vectores generados por el código
// original de token_extractor (ver parity.py). Se ejecuta si existe PARITY_VECTORS.
func TestParityWithTokenExtractor(t *testing.T) {
	path := os.Getenv("PARITY_VECTORS")
	if path == "" {
		t.Skip("PARITY_VECTORS no definido")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct {
		Path, Data, Ssecurity, Nonce string
		SignedNonce                  string            `json:"signed_nonce"`
		Params                       map[string]string `json:"params"`
		ReplyPlain                   string            `json:"reply_plain"`
		ReplyEnc                     string            `json:"reply_enc"`
	}
	if err = json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors) == 0 {
		t.Fatal("sin vectores")
	}
	for _, v := range vectors {
		ssec, _ := b64.DecodeString(v.Ssecurity)
		nonce, _ := b64.DecodeString(v.Nonce)
		params, key := encryptParams(v.Path, v.Data, ssec, nonce)

		if got := b64.EncodeToString(key); got != v.SignedNonce {
			t.Errorf("%s: signed nonce %s, esperado %s", v.Path, got, v.SignedNonce)
		}
		got := map[string]string{}
		for _, p := range params {
			got[p.K] = p.V
		}
		for _, k := range []string{"data", "rc4_hash__", "signature"} {
			if got[k] != v.Params[k] {
				t.Errorf("%s: %s distinto\n  go: %s\n  py: %s", v.Path, k, got[k], v.Params[k])
			}
		}
		if v.Params["_nonce"] != v.Nonce || v.Params["ssecurity"] != v.Ssecurity {
			t.Errorf("%s: _nonce/ssecurity inesperados en los vectores", v.Path)
		}
		plain, err := decryptBody(key, []byte(v.ReplyEnc))
		if err != nil || string(plain) != v.ReplyPlain {
			t.Errorf("%s: descifrado %q (%v), esperado %q", v.Path, plain, err, v.ReplyPlain)
		}
	}
	t.Logf("%d vectores idénticos a token_extractor", len(vectors))
}

func TestEncodeKVMatchesPythonQuoting(t *testing.T) {
	// requests/urlencode de Python codifican "%3F" como "%253F" y el espacio como "+".
	got := encodeKV([]kv{{"qs", "%3Fsid%3Dxiaomiio%26_json%3Dtrue"}, {"serviceParam", ""}, {"a b", "x/y+z="}})
	want := "qs=%253Fsid%253Dxiaomiio%2526_json%253Dtrue&serviceParam=&a+b=x%2Fy%2Bz%3D"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
