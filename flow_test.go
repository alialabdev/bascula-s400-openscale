// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 ALIALAB

package main

// Prueba de extremo a extremo contra un Xiaomi simulado (no sale nada a internet).
// El simulador verifica la firma y el cifrado de cada petición y cifra sus respuestas.

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	fakeUID       = "1234567890"
	fakeST        = "ST-secret-token"
	fakePT        = "PT-secret-pass"
	fakeBLEKey    = "2a3b4c5d6e7f80912a3b4c5d6e7f8091"
	fakeDevToken  = "tok-secret-device"
	fakeSsecB64   = "AAECAwQFBgcICQoLDA0ODw=="
	scaleDID      = "blt.4.1qfpabcdef00"
	scaleModel    = "yunmai.scales.ms104"
	fakeHomeID    = "100200300400"
	startCreateMS = int64(1754000000000) // agosto de 2025
)

var appUA = regexp.MustCompile(`^[a-z]{18}-[A-E]{13} APP/com\.xiaomi\.mihome APPV/10\.5\.201$`)

type fakeXiaomi struct {
	t                 *testing.T
	rejectBodyHistory bool
	failHistoryPage   int  // si >0, esa página del historial devuelve HTTP 500
	noScale           bool // la cuenta no tiene báscula
	textDates         bool // createTime llega como texto
	records           []map[string]any

	mu           sync.Mutex
	polls        int
	historyCalls map[string]int // modo -> llamadas
	pageSizes    []int
}

func newFake(t *testing.T) *fakeXiaomi {
	f := &fakeXiaomi{t: t, historyCalls: map[string]int{}}
	users := []struct {
		name   string
		height any
		n      int
	}{{"ALIALAB", "165", 25}, {"Bea", 158, 14}, {"Carlos", "180", 8}}
	i := 0
	for _, u := range users {
		for j := 0; j < u.n; j++ {
			ct := startCreateMS + int64(i)*86_400_000 + int64(j)*37_000
			data := map[string]any{
				"weight": 60.0 + float64(i)/10, "bmi": 22.1, "bfp": 24.5, "bwp": 52.3, "bmc": 2.6,
				"ma": 41, "slm": 45.2, "bt": 5, "pm": 9.8, "pp": 16.2, "vfl": 6, "bmr": 1320, "sbc": 82,
				"heartRate": 64, "smm": 25.4, "bfm": 15.1, "ffm": 46.3, "bwm": 33.4, "slp": 69.5,
				"bodyRes": 512.3, "bodyRes2": 471.9, "reportFrom": "Regular",
				"user": map[string]any{"name": u.name, "height": u.height, "sex": "f", "birth": 0},
			}
			if i == 5 { // pesada con calcetines: solo peso
				data = map[string]any{"weight": 99.9, "user": map[string]any{"name": u.name, "height": u.height}}
			}
			item := map[string]any{
				"model": scaleModel, "uid": 1234567890, "accountId": 1000 + len(u.name), "did": scaleDID,
				"createTime": ct, "dataVersion": 1, "sn": fmt.Sprintf("sn-%03d", i), "fromSource": 1,
			}
			if i == 30 { // registro de tipo 3: valores en texto y composición en bodyResData
				item["fromSource"] = 3
				data = map[string]any{
					"weight": "70.1", "bmi": "22.4", "bodyRes": "420.5", "bodyRes2": "401.2", "heartRate": 0,
					"time":        fmt.Sprint(ct - 5000),
					"bodyResData": `{"bfp":"25.3","slm":"48.2","bmr":"1400"}`,
					"user":        map[string]any{"name": u.name},
				}
			}
			ds, _ := json.Marshal(data)
			item["data"] = string(ds)
			f.records = append(f.records, item)
			i++
		}
	}
	return f
}

func resp(req *http.Request, code int, body string, hdr map[string]string) *http.Response {
	h := http.Header{}
	for k, v := range hdr {
		h.Add(k, v)
	}
	return &http.Response{StatusCode: code, Status: fmt.Sprint(code), Header: h,
		Body: io.NopCloser(strings.NewReader(body)), Request: req}
}

func (f *fakeXiaomi) RoundTrip(req *http.Request) (*http.Response, error) {
	t := f.t
	host, path := req.URL.Host, req.URL.Path

	switch {
	case host == "account.xiaomi.com" && path == "/longPolling/loginUrl":
		if req.Header.Get("User-Agent") != qrUserAgent {
			t.Errorf("QR: User-Agent %q", req.Header.Get("User-Agent"))
		}
		q := req.URL.RawQuery
		for _, want := range []string{"sid=xiaomiio", "qs=%253Fsid%253Dxiaomiio%2526_json%253Dtrue",
			"callback=https%3A%2F%2Fsts.api.io.mi.com%2Fsts", "_qrsize=480", "serviceParam=&"} {
			if !strings.Contains(q, want) {
				t.Errorf("QR: falta %q en %s", want, q)
			}
		}
		return resp(req, 200, loginPrefix+`{"qr":"https://account.xiaomi.com/pass/qr/login?x=1","loginUrl":"https://account.xiaomi.com/pass/login?x=1","lp":"https://c3.account.xiaomi.com/longPolling/poll?t=1","timeout":300,"code":0}`,
			map[string]string{"Set-Cookie": "uLocale=en_GB; Domain=.xiaomi.com; Path=/"}), nil

	case host == "account.xiaomi.com" && path == "/pass/qr/login":
		return resp(req, 200, "\x89PNG\r\n\x1a\nFAKE", nil), nil

	case host == "c3.account.xiaomi.com" && path == "/longPolling/poll":
		if !strings.Contains(req.Header.Get("Cookie"), "uLocale=en_GB") {
			t.Errorf("QR: la espera no lleva las cookies del paso anterior: %q", req.Header.Get("Cookie"))
		}
		f.mu.Lock()
		f.polls++
		n := f.polls
		f.mu.Unlock()
		switch n {
		case 1: // nadie ha escaneado aún: la conexión queda colgada hasta el tiempo límite
			<-req.Context().Done()
			return nil, req.Context().Err()
		case 2:
			return resp(req, 502, "bad gateway", nil), nil
		default:
			return resp(req, 200, loginPrefix+`{"code":0,"userId":`+fakeUID+`,"ssecurity":"`+fakeSsecB64+`","cUserId":"cUser-x","passToken":"`+fakePT+`","location":"https://sts.api.io.mi.com/sts?d=abc"}`, nil), nil
		}

	case host == "sts.api.io.mi.com" && path == "/sts":
		if req.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			t.Errorf("sts: Content-Type %q", req.Header.Get("Content-Type"))
		}
		return resp(req, 302, "", map[string]string{"Location": "/sts/done", "Set-Cookie": "serviceToken=" + fakeST + "; Path=/"}), nil

	case host == "sts.api.io.mi.com" && path == "/sts/done":
		return resp(req, 200, "ok", nil), nil

	case strings.HasSuffix(host, "api.io.mi.com"):
		return f.api(req)
	}
	t.Errorf("petición inesperada: %s %s", req.Method, req.URL)
	return resp(req, 404, "", nil), nil
}

func (f *fakeXiaomi) api(req *http.Request) (*http.Response, error) {
	t := f.t
	server := strings.TrimSuffix(req.URL.Host, ".api.io.mi.com")
	if req.URL.Host == "api.io.mi.com" {
		server = "cn"
	}
	path := strings.TrimPrefix(req.URL.Path, "/app")

	if !appUA.MatchString(req.Header.Get("User-Agent")) {
		t.Errorf("%s: User-Agent %q", path, req.Header.Get("User-Agent"))
	}
	ck := req.Header.Get("Cookie")
	if !strings.Contains(ck, "serviceToken="+fakeST) || !strings.Contains(ck, "userId="+fakeUID) {
		t.Errorf("%s: cookies %q", path, ck)
	}

	var params url.Values
	mode := "url"
	if strings.Contains(req.URL.RawQuery, "signature=") {
		params = req.URL.Query()
		if params.Get("ssecurity") != fakeSsecB64 {
			t.Errorf("%s: falta ssecurity en modo URL", path)
		}
		if req.Header.Get("MIOT-ENCRYPT-ALGORITHM") != "ENCRYPT-RC4" || req.Header.Get("Accept-Encoding") != "identity" {
			t.Errorf("%s: cabeceras de token_extractor ausentes", path)
		}
	} else {
		mode = "cuerpo"
		b, _ := io.ReadAll(req.Body)
		params, _ = url.ParseQuery(string(b))
	}

	// Verificación criptográfica completa de la petición.
	ssec, _ := b64.DecodeString(fakeSsecB64)
	nonce, err := b64.DecodeString(params.Get("_nonce"))
	if err != nil || len(nonce) != 12 {
		t.Errorf("%s: nonce inválido", path)
		return resp(req, 400, "", nil), nil
	}
	key := signedNonce(ssec, nonce)
	keyB64 := b64.EncodeToString(key)
	if want := encSignature("POST", path, []kv{{"data", params.Get("data")}, {"rc4_hash__", params.Get("rc4_hash__")}}, keyB64); want != params.Get("signature") {
		t.Errorf("%s: firma incorrecta", path)
	}
	plainData, _ := decryptBody(key, []byte(params.Get("data")))
	hash, _ := decryptBody(key, []byte(params.Get("rc4_hash__")))
	if want := encSignature("POST", path, []kv{{"data", string(plainData)}}, keyB64); want != string(hash) {
		t.Errorf("%s: rc4_hash__ incorrecto", path)
	}

	reply := func(result any) (*http.Response, error) {
		r, _ := json.Marshal(map[string]any{"code": 0, "message": "ok", "result": result})
		return resp(req, 200, b64.EncodeToString(rc4Crypt(key, r)), nil), nil
	}

	if server == "cn" { // un servidor que rechaza la sesión
		return resp(req, 401, `{"code":3,"message":"auth err"}`, nil), nil
	}

	switch path {
	case "/v2/homeroom/gethome":
		if server == "de" {
			return reply(map[string]any{"homelist": []any{map[string]any{"id": fakeHomeID, "name": "Casa"}}})
		}
		return reply(map[string]any{"homelist": []any{}})
	case "/v2/user/get_device_cnt":
		return reply(map[string]any{"share": map[string]any{"share_family": []any{}}})
	case "/v2/home/home_device_list":
		pd := string(plainData)
		if !strings.Contains(pd, `"home_id": `+fakeHomeID) || !strings.Contains(pd, `"home_owner": `+fakeUID) {
			t.Errorf("home_device_list: data %s", pd)
		}
		if f.noScale {
			return reply(map[string]any{"device_info": []any{
				map[string]any{"did": "98765", "name": "Bombilla", "model": "yeelink.light.ceiling1"}}})
		}
		return reply(map[string]any{"device_info": []any{
			map[string]any{"did": scaleDID, "name": "Pesa", "model": scaleModel, "mac": "AA:BB:CC:DD:EE:FF", "token": fakeDevToken},
			map[string]any{"did": "98765", "name": "Bombilla", "model": "yeelink.light.ceiling1", "token": "tok2"},
		}})
	case "/v2/device/blt_get_beaconkey":
		if string(plainData) != `{"did":"`+scaleDID+`","pdid":1}` {
			t.Errorf("beaconkey: data %s", plainData)
		}
		return reply(map[string]any{"beaconkey": fakeBLEKey, "pdid": 1})
	case "/eco/common/scale/getUserDataByPage":
		if req.Header.Get("MIOT-REQUEST-MODEL") != scaleModel {
			t.Errorf("historial: MIOT-REQUEST-MODEL %q", req.Header.Get("MIOT-REQUEST-MODEL"))
		}
		f.mu.Lock()
		f.historyCalls[mode]++
		calls := f.historyCalls["cuerpo"] + f.historyCalls["url"]
		f.mu.Unlock()
		if f.failHistoryPage > 0 && calls == f.failHistoryPage {
			return resp(req, 500, "", nil), nil
		}
		if mode == "cuerpo" && f.rejectBodyHistory {
			return resp(req, 400, `{"code":-8,"message":"bad request"}`, nil), nil
		}
		var p struct {
			EndTime   int64  `json:"endTime"`
			BeginTime int64  `json:"beginTime"`
			Model     string `json:"model"`
			UID       string `json:"uid"`
			AccountID int    `json:"accountId"`
		}
		if err := json.Unmarshal(plainData, &p); err != nil || p.UID != fakeUID || p.Model != scaleModel || p.EndTime != 1 {
			t.Errorf("historial: data %s (%v)", plainData, err)
		}
		// Semántica supuesta: registros con createTime <= beginTime, del más nuevo al más viejo, 20 por página.
		var page []map[string]any
		for _, r := range f.records {
			if r["createTime"].(int64) <= p.BeginTime {
				page = append(page, r)
			}
		}
		sort.Slice(page, func(i, j int) bool { return page[i]["createTime"].(int64) > page[j]["createTime"].(int64) })
		if len(page) > 20 {
			page = page[:20]
		}
		f.mu.Lock()
		f.pageSizes = append(f.pageSizes, len(page))
		f.mu.Unlock()
		if f.textDates {
			out := make([]map[string]any, len(page))
			for i, r := range page {
				c := map[string]any{}
				for k, v := range r {
					c[k] = v
				}
				c["createTime"] = fmt.Sprint(r["createTime"])
				out[i] = c
			}
			return reply(out)
		}
		return reply(page)
	}
	t.Errorf("API inesperada: %s %s", server, path)
	return resp(req, 404, "", nil), nil
}

func runFake(t *testing.T, f *fakeXiaomi) (dir, console string, err error) {
	t.Helper()
	var out bytes.Buffer
	base := t.TempDir()
	opened := ""
	dir, err = run(context.Background(), Config{
		OutBase:   base,
		Servers:   allServers,
		Transport: f,
		Open:      func(p string) error { opened = p; return nil },
		Out:       &out,
		Now:       time.Now,
		Tune: func(s *Session) {
			s.pollTimeout = 50 * time.Millisecond
			s.retryDelay = 10 * time.Millisecond
			s.pageDelay = 0
		},
	})
	if opened == "" || filepath.Base(opened) != "qr_xiaomi.png" {
		t.Errorf("no se intentó abrir la imagen del QR (%q)", opened)
	}
	if _, serr := os.Stat(opened); !os.IsNotExist(serr) {
		t.Errorf("la imagen del QR no se borró tras iniciar sesión")
	}
	return dir, out.String(), err
}

func checkOutputs(t *testing.T, f *fakeXiaomi, dir, console string) {
	t.Helper()
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("falta %s: %v", name, err)
		}
		return string(b)
	}
	if !regexp.MustCompile(`s400_\d{4}-\d{2}-\d{2}_\d{4}$`).MatchString(dir) {
		t.Errorf("nombre de carpeta: %s", dir)
	}

	// bascula.json
	var bj struct {
		Scales []Scale `json:"basculas"`
	}
	if err := json.Unmarshal([]byte(read("bascula.json")), &bj); err != nil {
		t.Fatal(err)
	}
	if len(bj.Scales) != 1 || bj.Scales[0].BLEKey != fakeBLEKey || bj.Scales[0].Model != scaleModel ||
		bj.Scales[0].Name != "Pesa" || bj.Scales[0].Server != "de" || bj.Scales[0].MAC != "AA:BB:CC:DD:EE:FF" {
		t.Errorf("bascula.json: %+v", bj.Scales)
	}

	// historial_completo.json
	var hj struct {
		Total   int              `json:"total_registros"`
		Records []map[string]any `json:"registros"`
	}
	if err := json.Unmarshal([]byte(read("historial_completo.json")), &hj); err != nil {
		t.Fatal(err)
	}
	if hj.Total != len(f.records) || len(hj.Records) != len(f.records) {
		t.Errorf("historial_completo: %d registros, esperados %d", len(hj.Records), len(f.records))
	}
	var prev float64
	for i, r := range hj.Records {
		if _, ok := r["data"].(map[string]any); !ok {
			t.Errorf("registro %d: data no es objeto", i)
		}
		if r["servidor"] != "de" || r["did"] != scaleDID {
			t.Errorf("registro %d: servidor/did %v %v", i, r["servidor"], r["did"])
		}
		ct := r["createTime"].(float64)
		if ct < prev {
			t.Errorf("registros desordenados en %d", i)
		}
		prev = ct
	}
	if d := hj.Records[0]["data"].(map[string]any); d["bodyRes"] != 512.3 || d["bodyRes2"] != 471.9 {
		t.Errorf("impedancias perdidas en el JSON: %v", d)
	}

	// historial.csv
	csvText := read("historial.csv")
	if !strings.HasPrefix(csvText, "\xEF\xBB\xBF") {
		t.Errorf("CSV sin BOM")
	}
	cr := csv.NewReader(strings.NewReader(strings.TrimPrefix(csvText, "\xEF\xBB\xBF")))
	cr.Comma = ';'
	rows, err := cr.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(f.records)+1 {
		t.Fatalf("CSV: %d filas, esperadas %d", len(rows), len(f.records)+1)
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[h] = i
	}
	first := rows[1]
	for name, want := range map[string]string{
		"usuario": "ALIALAB", "peso_kg": "60", "imc": "22,1", "grasa_pct": "24,5", "impedancia_1": "512,3",
		"impedancia_2": "471,9", "pulso_bpm": "64", "altura_cm": "165", "origen": "Regular", "tipo_registro": "1",
		"marca_tiempo_ms": fmt.Sprint(startCreateMS),
	} {
		if got := first[col[name]]; got != want {
			t.Errorf("CSV fila 1, %s = %q, esperado %q", name, got, want)
		}
	}
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`).MatchString(first[col["fecha_hora"]]) {
		t.Errorf("CSV fecha_hora %q", first[col["fecha_hora"]])
	}
	var socks, type3 []string
	for _, r := range rows[1:] {
		if r[col["peso_kg"]] == "99,9" {
			socks = r
		}
		if r[col["tipo_registro"]] == "3" {
			type3 = r
		}
	}
	if socks == nil || socks[col["impedancia_1"]] != "" || socks[col["grasa_pct"]] != "" {
		t.Errorf("pesada con calcetines mal convertida: %v", socks)
	}
	if type3 == nil || type3[col["grasa_pct"]] != "25,3" || type3[col["impedancia_2"]] != "401,2" ||
		type3[col["metabolismo_basal_kcal"]] != "1400" || type3[col["usuario"]] != "Bea" ||
		type3[col["marca_tiempo_ms"]] != fmt.Sprint(f.records[30]["createTime"].(int64)-5000) { // usa data.time
		t.Errorf("registro de tipo 3 mal convertido: %v", type3)
	}

	// LEEME y consola
	leeme := read("LEEME.txt")
	for _, want := range []string{"HISTORIAL: 47 pesadas", "ALIALAB: 25 pesadas", "Bea: 14 pesadas", "Carlos: 8 pesadas"} {
		if !strings.Contains(leeme, want) {
			t.Errorf("LEEME sin %q", want)
		}
	}
	if !strings.Contains(console, "BLE key 2a3b...8091") || !strings.Contains(console, "OK: 47 pesadas") ||
		!strings.Contains(console, "cámara del móvil") || !strings.Contains(console, "https://account.xiaomi.com/pass/login?x=1") {
		t.Errorf("consola inesperada:\n%s", console)
	}

	// Nada secreto donde no debe.
	diag := read("diagnostico.txt")
	secrets := []string{fakeST, fakePT, fakeSsecB64, fakeDevToken, "cUser-x"}
	for _, s := range append(secrets, fakeBLEKey, fakeUID, "ALIALAB", "Bea", "pass/login?x=1") {
		if strings.Contains(diag, s) {
			t.Errorf("diagnostico.txt contiene %q", s)
		}
	}
	for _, s := range append(secrets, fakeBLEKey, fakeUID) {
		if strings.Contains(console, s) {
			t.Errorf("la consola muestra %q", s)
		}
	}
	for _, name := range []string{"bascula.json", "historial_completo.json", "historial.csv", "LEEME.txt"} {
		content := read(name)
		for _, s := range secrets {
			if strings.Contains(content, s) {
				t.Errorf("%s contiene %q", name, s)
			}
		}
	}
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "LEEME.txt,bascula.json,diagnostico.txt,historial.csv,historial_completo.json" {
		t.Errorf("archivos de salida: %v", names)
	}
}

func TestEndToEnd(t *testing.T) {
	f := newFake(t)
	dir, console, err := runFake(t, f)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, console)
	}
	checkOutputs(t, f, dir, console)
	if f.historyCalls["url"] != 0 || f.historyCalls["cuerpo"] == 0 {
		t.Errorf("modo del historial: %v", f.historyCalls)
	}
	if f.polls < 3 {
		t.Errorf("la espera del QR no pasó por el tiempo límite y el error 502 (%d consultas)", f.polls)
	}
	t.Logf("páginas devueltas: %v", f.pageSizes)
	t.Logf("consola:\n%s", console)
	diag, _ := os.ReadFile(filepath.Join(dir, "diagnostico.txt"))
	t.Logf("diagnostico.txt:\n%s", diag)
}

func TestEndToEndFallbackToURLMode(t *testing.T) {
	f := newFake(t)
	f.rejectBodyHistory = true
	dir, console, err := runFake(t, f)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, console)
	}
	checkOutputs(t, f, dir, console)
	if f.historyCalls["cuerpo"] != 1 || f.historyCalls["url"] == 0 {
		t.Errorf("no se usó el modo alternativo: %v", f.historyCalls)
	}
}

func TestQRExpires(t *testing.T) {
	f := newFake(t)
	s := NewSession(f, &Logger{now: time.Now}, time.Now)
	err := s.WaitQR(context.Background(), &QRCode{PollURL: "https://c3.account.xiaomi.com/longPolling/poll?t=1", Expires: 0})
	if err != errQRExpired {
		t.Errorf("esperado errQRExpired, obtenido %v", err)
	}
}

func TestHistoryFailsMidway(t *testing.T) {
	f := newFake(t)
	f.failHistoryPage = 2
	dir, console, err := runFake(t, f)
	if err == nil || !strings.Contains(err.Error(), "página 2") || !strings.Contains(err.Error(), "20 pesadas") {
		t.Fatalf("error esperado en la página 2, obtenido: %v", err)
	}
	leeme, _ := os.ReadFile(filepath.Join(dir, "LEEME.txt"))
	if !strings.Contains(string(leeme), "ATENCIÓN") || !strings.Contains(string(leeme), "HISTORIAL: 20 pesadas") {
		t.Errorf("LEEME no avisa de la descarga incompleta:\n%s", leeme)
	}
	for _, name := range []string{"bascula.json", "historial_completo.json", "historial.csv", "diagnostico.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("falta %s tras un fallo parcial", name)
		}
	}
	diag, _ := os.ReadFile(filepath.Join(dir, "diagnostico.txt"))
	if !strings.Contains(string(diag), "HTTP 500") || !strings.Contains(string(diag), "ERROR:") {
		t.Errorf("diagnostico sin el error:\n%s", diag)
	}
	t.Logf("error mostrado: %v", err)
	_ = console
}

func TestNoScaleFound(t *testing.T) {
	f := newFake(t)
	f.noScale = true
	dir, _, err := runFake(t, f)
	if err == nil || !strings.Contains(err.Error(), "ninguna báscula") {
		t.Fatalf("error esperado, obtenido %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "diagnostico.txt")); err != nil {
		t.Errorf("sin diagnostico.txt")
	}
	if _, err := os.Stat(filepath.Join(dir, "bascula.json")); !os.IsNotExist(err) {
		t.Errorf("no debería crearse bascula.json")
	}
	t.Logf("error mostrado: %v", err)
}
