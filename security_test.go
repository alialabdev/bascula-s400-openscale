// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 ALIALAB

package main

// Pruebas de seguridad: errores de red sin secretos, direcciones que no son de Xiaomi,
// CSV sin fórmulas y nombres de archivo que no se pisan.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// failing deja pasar las peticiones al Xiaomi simulado salvo las que cumplan fail,
// que fallan como un corte de red.
type failing struct {
	f    *fakeXiaomi
	fail func(*http.Request) bool
}

func (t failing) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.fail(req) {
		return nil, errors.New("conexión perdida")
	}
	return t.f.RoundTrip(req)
}

func runWith(t *testing.T, tr http.RoundTripper) (dir, console string, err error) {
	t.Helper()
	var out bytes.Buffer
	dir, err = run(context.Background(), Config{
		OutBase: t.TempDir(), Servers: allServers, Transport: tr,
		Open: func(string) error { return nil }, Out: &out, Now: time.Now,
		Tune: func(s *Session) {
			s.pollTimeout = 50 * time.Millisecond
			s.retryDelay = time.Millisecond
			s.pageDelay = 0
		},
	})
	return dir, out.String(), err
}

func TestNetworkErrorsDoNotLeakSecrets(t *testing.T) {
	ssecPrefix := strings.TrimRight(fakeSsecB64, "=")
	cases := map[string]func(*http.Request) bool{
		// Toda petición con ssecurity en la URL (modo alternativo) falla.
		"api con ssecurity en la URL": func(r *http.Request) bool { return strings.Contains(r.URL.RawQuery, "ssecurity=") },
		// La consulta del escaneo (su URL entrega la sesión) falla siempre.
		"espera del QR": func(r *http.Request) bool { return strings.Contains(r.URL.Path, "longPolling") },
		// El paso final del inicio de sesión (URL con el ticket) falla.
		"obtención del serviceToken": func(r *http.Request) bool { return r.URL.Host == "sts.api.io.mi.com" },
	}
	for name, fail := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			f.rejectBodyHistory = true
			dir, console, err := runWith(t, failing{f, fail})
			if err == nil {
				t.Fatalf("se esperaba un error")
			}
			diag, _ := os.ReadFile(filepath.Join(dir, "diagnostico.txt"))
			for where, text := range map[string]string{"consola": console + err.Error(), "diagnostico.txt": string(diag)} {
				for _, s := range []string{ssecPrefix, "_nonce=", "signature=", "poll?t=", "sts?d=", fakeST, fakePT} {
					if strings.Contains(text, s) {
						t.Errorf("%s contiene %q:\n%s", where, s, text)
					}
				}
			}
		})
	}
}

func TestIsXiaomiURL(t *testing.T) {
	for u, want := range map[string]bool{
		"https://account.xiaomi.com/x":         true,
		"https://c3.account.xiaomi.com/lp?t=1": true,
		"https://sts.api.io.mi.com/sts":        true,
		"http://account.xiaomi.com/x":          false,
		"https://xiaomi.com.evil.example/x":    false,
		"https://evilxiaomi.com/x":             false,
		"https://user@account.xiaomi.com/x":    false,
		"/relativa":                            false,
	} {
		if got := isXiaomiURL(u); got != want {
			t.Errorf("isXiaomiURL(%q) = %v", u, got)
		}
	}
}

func TestCSVSafe(t *testing.T) {
	for in, want := range map[string]string{
		`=HYPERLINK("x")`: `'=HYPERLINK("x")`,
		"@SUM(A1)":        "'@SUM(A1)",
		"+1+1":            "'+1+1",
		"-x":              "'-x",
		"-5":              "-5",
		"-5,3":            "-5,3",
		"95,7":            "95,7",
		"Ana":             "Ana",
		"Ana\x1b[31m":     "Ana[31m",
		"\t=1+1":          "'=1+1",
		"\r\n@SUM(A1)":    "'@SUM(A1)",
		"\u202e=1+1":      "'=1+1",
		"\ufeff=1+1":      "'\ufeff=1+1",
		" =1+1":           "' =1+1",
		"-Inf":            "'-Inf",
		"-0x1p3":          "'-0x1p3",
		"":                "",
	} {
		if got := csvSafe(in); got != want {
			t.Errorf("csvSafe(%q) = %q, se esperaba %q", in, got, want)
		}
	}
}

// Fechas en texto (como acepta parseRecord) no deben cortar el historial en silencio.
func TestHistoryPaginatesWithTextDates(t *testing.T) {
	f := newFake(t)
	total := len(f.records)
	f.textDates = true
	_, console, err := runWith(t, f)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, console)
	}
	if !strings.Contains(console, fmt.Sprintf("OK: %d pesadas", total)) {
		t.Errorf("no se descargaron las %d pesadas:\n%s", total, console)
	}
}

// Un registro de tipo 3 con "time" muy anterior a su createTime no hace saltarse pesadas:
// el servidor pagina por createTime.
func TestHistoryPaginatesWithOldType3Time(t *testing.T) {
	f := newFake(t)
	total := len(f.records)
	changed := false
	for _, it := range f.records {
		if it["fromSource"] != 3 {
			continue
		}
		var d map[string]any
		if err := json.Unmarshal([]byte(it["data"].(string)), &d); err != nil {
			t.Fatal(err)
		}
		d["time"] = fmt.Sprint(it["createTime"].(int64) - 20*86_400_000)
		b, _ := json.Marshal(d)
		it["data"] = string(b)
		changed = true
	}
	if !changed {
		t.Fatal("el falso no tiene registros de tipo 3")
	}
	_, console, err := runWith(t, f)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, console)
	}
	if !strings.Contains(console, fmt.Sprintf("OK: %d pesadas", total)) {
		t.Errorf("no se descargaron las %d pesadas:\n%s", total, console)
	}
}

func TestNoNaNInOutputs(t *testing.T) {
	for _, v := range []any{"NaN", "Inf", "-Inf", "1e400", "1e40"} {
		if o := tenths(v); o.OK {
			t.Errorf("tenths(%v) = %v, se esperaba vacío", v, o.V)
		}
	}
	for _, v := range []any{"NaN", "+Inf"} {
		if got := excelNumber(v); got != "" {
			t.Errorf("excelNumber(%v) = %q", v, got)
		}
	}
}

// Dos usuarios cuyo nombre da el mismo archivo (mayúsculas, signos) no se pisan.
func TestOpenScaleFileNamesDoNotCollide(t *testing.T) {
	dir := t.TempDir()
	mk := func(ct int64, name string) map[string]any {
		return map[string]any{"createTime": ct, "fromSource": 2, "accountId": 7,
			"data": json.RawMessage(`{"weight":70.5,"bodyRes":480,"user":{"name":"` + name + `","height":170}}`)}
	}
	doc := map[string]any{"registros": []any{
		mk(1785000000000, "Bea"), mk(1785086400000, "bea"), mk(1785172800000, "Bea!"),
	}}
	b, _ := json.Marshal(doc)
	if err := os.WriteFile(filepath.Join(dir, "historial_completo.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	answers := strings.Repeat("1990-01-02\nM\n\n", 3)
	err := runOpenScale(convertConfig{Dir: dir, Out: &out, In: bufio.NewReader(strings.NewReader(answers)),
		Now: time.Now, Loc: time.UTC})
	if err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	files, _ := filepath.Glob(filepath.Join(dir, "openscale_*.csv"))
	seen := map[string]bool{}
	for _, f := range files {
		seen[strings.ToLower(filepath.Base(f))] = true
		rows := simulateOpenScaleImport(t, f, time.UTC)
		if len(rows) != 1 {
			t.Errorf("%s: %d filas, esperada 1", filepath.Base(f), len(rows))
		}
	}
	if len(files) != 3 || len(seen) != 3 {
		t.Errorf("se esperaban 3 archivos distintos, hay %v", files)
	}
}
