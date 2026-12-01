// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 ALIALAB

package main

// Cifrado de la API de Xiaomi (nube MIoT).
//
// Es el mismo esquema que usan la app Xiaomi Home, Xiaomi-cloud-tokens-extractor
// (Piotr Machowski, MIT) y SmartScaleConnect (Alexey Khit, MIT):
//   - nonce = 8 bytes aleatorios + minutos desde 1970 (4 bytes, big endian)
//   - clave = sha256(ssecurity + nonce)               -> "signed nonce"
//   - rc4_hash__ = firma sha1 de los parámetros en claro
//   - cada parámetro se cifra con RC4 (descartando los primeros 1024 bytes)
//   - signature = firma sha1 de los parámetros cifrados
//   - la respuesta llega en base64, cifrada con la misma clave

import (
	"crypto/rand"
	"crypto/rc4"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"net/url"
	"strings"
	"time"
)

var b64 = base64.StdEncoding

// kv es un parámetro "clave=valor"; se usa una lista para conservar el orden.
type kv struct{ K, V string }

// newNonce devuelve 8 bytes aleatorios seguidos de los minutos transcurridos desde 1970.
func newNonce(now time.Time) []byte {
	n := make([]byte, 12)
	_, _ = rand.Read(n[:8])
	binary.BigEndian.PutUint32(n[8:], uint32(now.UnixMilli()/60000))
	return n
}

// signedNonce es la clave de cada petición: sha256(ssecurity + nonce).
func signedNonce(ssecurity, nonce []byte) []byte {
	h := sha256.New()
	h.Write(ssecurity)
	h.Write(nonce)
	return h.Sum(nil)
}

// rc4Crypt cifra o descifra (RC4 es simétrico) descartando los primeros 1024 bytes del flujo.
func rc4Crypt(key, in []byte) []byte {
	c, err := rc4.NewCipher(key)
	if err != nil {
		panic(err) // solo ocurre con claves vacías o de más de 256 bytes; la nuestra siempre tiene 32
	}
	skip := make([]byte, 1024)
	c.XORKeyStream(skip, skip)
	out := make([]byte, len(in))
	c.XORKeyStream(out, in)
	return out
}

// encSignature calcula base64(sha1("POST&/ruta&k1=v1&k2=v2&<signed nonce en base64>")).
// La ruta va sin el prefijo "/app" (por ejemplo "/v2/homeroom/gethome").
func encSignature(method, path string, params []kv, signedNonceB64 string) string {
	parts := make([]string, 0, len(params)+3)
	parts = append(parts, strings.ToUpper(method), path)
	for _, p := range params {
		parts = append(parts, p.K+"="+p.V)
	}
	parts = append(parts, signedNonceB64)
	sum := sha1.Sum([]byte(strings.Join(parts, "&")))
	return b64.EncodeToString(sum[:])
}

// encryptParams prepara los parámetros cifrados de una llamada: data, rc4_hash__ y signature.
// Devuelve también la clave con la que habrá que descifrar la respuesta.
func encryptParams(path, data string, ssecurity, nonce []byte) (params []kv, key []byte) {
	key = signedNonce(ssecurity, nonce)
	keyB64 := b64.EncodeToString(key)

	hash := encSignature("POST", path, []kv{{"data", data}}, keyB64)
	encData := b64.EncodeToString(rc4Crypt(key, []byte(data)))
	encHash := b64.EncodeToString(rc4Crypt(key, []byte(hash)))
	sig := encSignature("POST", path, []kv{{"data", encData}, {"rc4_hash__", encHash}}, keyB64)

	return []kv{{"data", encData}, {"rc4_hash__", encHash}, {"signature", sig}}, key
}

// decryptBody descifra una respuesta de la API (texto base64 cifrado con RC4).
func decryptBody(key, body []byte) ([]byte, error) {
	raw, err := b64.DecodeString(strings.TrimSpace(string(body)))
	if err != nil {
		return nil, err
	}
	return rc4Crypt(key, raw), nil
}

// encodeKV codifica los parámetros en formato URL respetando su orden.
func encodeKV(params []kv) string {
	var sb strings.Builder
	for i, p := range params {
		if i > 0 {
			sb.WriteByte('&')
		}
		sb.WriteString(url.QueryEscape(p.K))
		sb.WriteByte('=')
		sb.WriteString(url.QueryEscape(p.V))
	}
	return sb.String()
}
