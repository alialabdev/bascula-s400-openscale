// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 ALIALAB

package main

// Comunicación con la nube de Xiaomi: inicio de sesión por QR, búsqueda de
// básculas con su BLE key y descarga del historial.
//
// - Inicio de sesión por QR, lista de hogares/dispositivos y BLE key: copiado del
//   comportamiento de Xiaomi-cloud-tokens-extractor (Piotr Machowski, licencia MIT).
// - Historial de la báscula: copiado del comportamiento de SmartScaleConnect
//   (Alexey Khit, licencia MIT), probado por su autor con la S400 europea.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	accountURL  = "https://account.xiaomi.com"
	stsCallback = "https://sts.api.io.mi.com/sts"
	loginPrefix = "&&&START&&&"

	// token_extractor hace el inicio de sesión por QR con la librería "requests" de
	// Python, sin cabeceras propias; enviamos la misma identificación.
	qrUserAgent = "python-requests/2.32.3"

	maxBody = 32 << 20 // 32 MB por respuesta como máximo
)

// Servidores regionales de Xiaomi (mismo orden que token_extractor).
var allServers = []string{"cn", "de", "us", "ru", "tw", "sg", "in", "i2"}

// ---------------------------------------------------------------------------
// Registro de diagnóstico: pasos, códigos HTTP y recuentos. Nunca tokens,
// claves, identificadores de usuario ni datos personales.

type Logger struct {
	mu  sync.Mutex
	buf strings.Builder
	now func() time.Time
}

func (l *Logger) Diag(format string, a ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf.WriteString(l.now().Format("15:04:05.000"))
	l.buf.WriteString("  ")
	l.buf.WriteString(fmt.Sprintf(format, a...))
	l.buf.WriteString("\n")
}

func (l *Logger) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// ---------------------------------------------------------------------------

type Session struct {
	login *http.Client // con cookies, para el inicio de sesión
	api   *http.Client // sin cookies automáticas, para la API cifrada
	agent string       // User-Agent de la app Xiaomi Home para la API
	now   func() time.Time
	log   *Logger

	pollTimeout time.Duration // espera de cada consulta mientras no se escanea el QR
	retryDelay  time.Duration // pausa antes de reintentar tras un error
	pageDelay   time.Duration // pausa entre páginas del historial

	userID       string
	cUserID      string
	ssecurity    []byte
	ssecurityB64 string
	serviceToken string
}

func NewSession(transport http.RoundTripper, log *Logger, now func() time.Time) *Session {
	if transport == nil {
		transport = http.DefaultTransport
	}
	jar, _ := cookiejar.New(nil)
	// Redirecciones: la API solo a Xiaomi; el inicio de sesión, solo por HTTPS (las
	// cookies de la cuenta las limita el cookie jar a los dominios que las crearon).
	checkRedirect := func(allowed func(string) bool) func(*http.Request, []*http.Request) error {
		return func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("demasiadas redirecciones")
			}
			if !allowed(req.URL.String()) {
				return fmt.Errorf("redirección no permitida (%s)", req.URL.Hostname())
			}
			return nil
		}
	}
	httpsOnly := func(u string) bool { return strings.HasPrefix(u, "https://") }
	loginRedirect := checkRedirect(httpsOnly)
	return &Session{
		login: &http.Client{Transport: transport, Jar: jar, Timeout: 60 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
			req.Header.Del("Referer") // la URL anterior puede llevar el ticket en la consulta
			return loginRedirect(req, via)
		}},
		api:         &http.Client{Transport: transport, Timeout: 60 * time.Second, CheckRedirect: checkRedirect(isXiaomiURL)},
		agent:       newAgent(),
		now:         now,
		log:         log,
		pollTimeout: 10 * time.Second,
		retryDelay:  2 * time.Second,
		pageDelay:   150 * time.Millisecond,
	}
}

// newAgent genera un User-Agent de la app Xiaomi Home con el mismo formato que token_extractor.
func newAgent() string {
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	pick := func(alphabet string, n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = alphabet[r.Intn(len(alphabet))]
		}
		return string(b)
	}
	return pick("abcdefghijklmnopqrstuvwxyz", 18) + "-" + pick("ABCDE", 13) +
		" APP/com.xiaomi.mihome APPV/10.5.201"
}

func stripPrefix(body []byte) []byte {
	return bytes.TrimPrefix(bytes.TrimSpace(body), []byte(loginPrefix))
}

// redactURLError quita la consulta y el fragmento de la URL de un error de red. Los
// errores de net/http incluyen la URL completa, y en ella pueden ir ssecurity, nonces
// o el ticket de inicio de sesión; así no llegan a la consola ni a diagnostico.txt.
func redactURLError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		if u, perr := url.Parse(ue.URL); perr == nil {
			u.RawQuery, u.Fragment, u.User = "", "", nil
			ue.URL = u.String()
		} else {
			ue.URL = "(URL omitida)"
		}
	}
	return err
}

// pageTime da la fecha por la que pagina el servidor: createTime (número o texto). Solo si
// falta se usa la fecha de parseRecord, porque "time" de los registros de tipo 3 puede ser
// mucho más antigua y haría saltarse pesadas.
func pageTime(server string, it json.RawMessage) int64 {
	var raw map[string]json.RawMessage
	if json.Unmarshal(it, &raw) == nil {
		if v, ok := raw["createTime"]; ok {
			if ms, err := strconv.ParseInt(rawText(v), 10, 64); err == nil && ms > 0 {
				return ms
			}
		}
	}
	if r, err := parseRecord(server, it); err == nil {
		return r.MS
	}
	return 0
}

// isHTTPSURL comprueba que una URL es HTTPS, tiene servidor y no lleva usuario.
func isHTTPSURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

// isXiaomiURL comprueba que una URL recibida del servidor apunta a Xiaomi por HTTPS
// antes de pedirla o de mostrarla al usuario.
func isXiaomiURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	for _, d := range []string{"xiaomi.com", "mi.com"} {
		if h == d || strings.HasSuffix(h, "."+d) {
			return true
		}
	}
	return false
}

// cleanText quita los caracteres de control (saltos de línea, secuencias ANSI…) de
// los textos que llegan del servidor antes de mostrarlos o guardarlos.
func cleanText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s)
}

func readAll(r io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, maxBody))
}

func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// loginGet hace una petición GET del inicio de sesión (con cookies y la identificación de token_extractor).
func (s *Session) loginGet(ctx context.Context, rawURL string, extra map[string]string) (body []byte, status int, finalURL *url.URL, err error) {
	req, err := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
	if err != nil {
		return nil, 0, nil, redactURLError(err)
	}
	req.Header.Set("User-Agent", qrUserAgent)
	req.Header.Set("Accept", "*/*")
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	res, err := s.login.Do(req)
	if err != nil {
		return nil, 0, nil, redactURLError(err)
	}
	defer res.Body.Close()
	body, err = readAll(res.Body)
	return body, res.StatusCode, res.Request.URL, err
}

// describeLoginReply resume una respuesta de error del servidor de cuentas.
func describeLoginReply(body []byte) string {
	var r map[string]any
	if json.Unmarshal(stripPrefix(body), &r) != nil {
		return "respuesta no reconocida"
	}
	var parts []string
	for _, k := range []string{"code", "result", "desc", "description"} {
		if v, ok := r[k]; ok && v != nil && fmt.Sprint(v) != "" {
			parts = append(parts, cleanText(fmt.Sprintf("%s=%v", k, v)))
		}
	}
	if len(parts) == 0 {
		return "respuesta sin código de error"
	}
	return truncRunes(strings.Join(parts, " "), 200)
}

// truncRunes corta un texto del servidor para que un mensaje de error no ocupe la pantalla.
func truncRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// ---------------------------------------------------------------------------
// Inicio de sesión con código QR

type QRCode struct {
	ImageURL string
	LoginURL string
	PollURL  string
	Expires  time.Duration
	PNG      []byte
}

var errQRExpired = errors.New("el código QR ha caducado sin que se confirmara el acceso; vuelve a ejecutar el programa")

// StartQR pide a Xiaomi un código QR de inicio de sesión para la app Xiaomi Home ("xiaomiio").
func (s *Session) StartQR(ctx context.Context) (*QRCode, error) {
	q := []kv{
		{"_qrsize", "480"},
		{"qs", "%3Fsid%3Dxiaomiio%26_json%3Dtrue"},
		{"callback", stsCallback},
		{"_hasLogo", "false"},
		{"sid", "xiaomiio"},
		{"serviceParam", ""},
		{"_locale", "en_GB"},
		{"_dc", strconv.FormatInt(s.now().UnixMilli(), 10)},
	}
	body, status, _, err := s.loginGet(ctx, accountURL+"/longPolling/loginUrl?"+encodeKV(q), nil)
	if err != nil {
		return nil, fmt.Errorf("no se pudo contactar con account.xiaomi.com: %w", err)
	}
	s.log.Diag("QR: petición del código -> HTTP %d", status)
	if status != http.StatusOK {
		return nil, fmt.Errorf("Xiaomi no entregó el código QR (HTTP %d)", status)
	}

	var r struct {
		QR       string      `json:"qr"`
		LoginURL string      `json:"loginUrl"`
		LP       string      `json:"lp"`
		Timeout  json.Number `json:"timeout"`
	}
	if err = json.Unmarshal(stripPrefix(body), &r); err != nil || r.QR == "" || r.LP == "" {
		return nil, fmt.Errorf("Xiaomi no entregó el código QR (%s)", describeLoginReply(body))
	}

	qr := &QRCode{ImageURL: absURL(r.QR), LoginURL: r.LoginURL, PollURL: absURL(r.LP), Expires: 5 * time.Minute}
	// La consulta del escaneo entrega la sesión: solo a Xiaomi. La imagen del QR puede
	// venir de otro servidor de Xiaomi (CDN); basta con HTTPS, las cookies de la cuenta
	// solo se envían a los dominios que las crearon.
	if !isXiaomiURL(qr.PollURL) || !isHTTPSURL(qr.ImageURL) {
		return nil, errors.New("Xiaomi devolvió un código QR con una dirección que no es de Xiaomi")
	}
	if qr.LoginURL != "" && !isXiaomiURL(qr.LoginURL) {
		qr.LoginURL = ""
	}
	if secs, err := r.Timeout.Float64(); err == nil && secs > 0 {
		qr.Expires = time.Duration(secs * float64(time.Second))
	}
	s.log.Diag("QR: código recibido, caduca en %s", qr.Expires)

	png, status, _, err := s.loginGet(ctx, qr.ImageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("no se pudo descargar la imagen del QR: %w", err)
	}
	s.log.Diag("QR: imagen -> HTTP %d, %d bytes", status, len(png))
	if status != http.StatusOK || len(png) == 0 {
		return nil, fmt.Errorf("no se pudo descargar la imagen del QR (HTTP %d)", status)
	}
	qr.PNG = png
	return qr, nil
}

func absURL(u string) string {
	if strings.HasPrefix(u, "/") {
		return accountURL + u
	}
	return u
}

// WaitQR espera a que el QR se escanee y se confirme en el móvil, y completa el inicio de sesión.
func (s *Session) WaitQR(ctx context.Context, qr *QRCode) error {
	deadline := s.now().Add(qr.Expires)
	netErrors := 0
	for polls := 1; ; polls++ {
		if s.now().After(deadline) {
			s.log.Diag("QR: caducado tras %d consultas", polls-1)
			return errQRExpired
		}
		pctx, cancel := context.WithTimeout(ctx, s.pollTimeout)
		body, status, _, err := s.loginGet(pctx, qr.PollURL, nil)
		cancel()

		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if isTimeout(err) { // todavía nadie ha escaneado: se vuelve a preguntar
				netErrors = 0
				continue
			}
			netErrors++
			s.log.Diag("QR: error de red esperando el escaneo (%d): %v", netErrors, err)
			if netErrors >= 5 {
				return fmt.Errorf("se perdió la conexión con Xiaomi mientras se esperaba el escaneo: %w", err)
			}
			if err := sleepCtx(ctx, s.retryDelay); err != nil {
				return err
			}
			continue
		}
		if status != http.StatusOK {
			s.log.Diag("QR: consulta %d -> HTTP %d, se reintenta", polls, status)
			if err := sleepCtx(ctx, s.retryDelay); err != nil {
				return err
			}
			continue
		}
		s.log.Diag("QR: escaneo confirmado (consulta %d)", polls)
		return s.finishQR(ctx, body)
	}
}

func (s *Session) finishQR(ctx context.Context, body []byte) error {
	dec := json.NewDecoder(bytes.NewReader(stripPrefix(body)))
	dec.UseNumber()
	var r map[string]any
	if err := dec.Decode(&r); err != nil {
		return fmt.Errorf("respuesta del inicio de sesión ilegible: %w", err)
	}
	str := func(k string) string {
		if v, ok := r[k]; ok && v != nil {
			return fmt.Sprint(v)
		}
		return ""
	}

	ssec, location := str("ssecurity"), str("location")
	if ssec == "" || location == "" {
		return fmt.Errorf("Xiaomi no completó el inicio de sesión (%s)", describeLoginReply(body))
	}
	key, err := b64.DecodeString(ssec)
	if err != nil {
		return fmt.Errorf("clave de sesión con formato inesperado: %w", err)
	}
	s.ssecurity, s.ssecurityB64 = key, ssec
	s.userID, s.cUserID = str("userId"), str("cUserId")
	if s.userID == "" {
		return errors.New("Xiaomi no indicó el usuario de la sesión")
	}

	if !isXiaomiURL(location) {
		return errors.New("Xiaomi devolvió una dirección de inicio de sesión que no es de Xiaomi")
	}
	// Último paso: abrir "location" para recibir el serviceToken (como token_extractor).
	_, status, finalURL, err := s.loginGet(ctx, location, map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
	})
	if err != nil {
		return fmt.Errorf("no se pudo completar el inicio de sesión: %w", err)
	}
	s.log.Diag("QR: obtención del serviceToken -> HTTP %d", status)

	for _, u := range []string{location, finalURL.String()} {
		pu, err := url.Parse(u)
		if err != nil {
			continue
		}
		for _, c := range s.login.Jar.Cookies(pu) {
			if c.Name == "serviceToken" && c.Value != "" {
				s.serviceToken = c.Value
			}
		}
	}
	if s.serviceToken == "" {
		return fmt.Errorf("Xiaomi aceptó el QR pero no entregó el token de servicio (HTTP %d)", status)
	}
	s.log.Diag("QR: sesión iniciada")
	return nil
}

// ---------------------------------------------------------------------------
// API cifrada

type apiMode int

const (
	// modeQuery: parámetros en la URL, como token_extractor (hogares, dispositivos, BLE key).
	modeQuery apiMode = iota
	// modeBody: parámetros en el cuerpo, como SmartScaleConnect (historial de la báscula).
	modeBody
)

func (m apiMode) String() string {
	if m == modeBody {
		return "parámetros en el cuerpo"
	}
	return "parámetros en la URL"
}

type APIError struct {
	HTTP    int
	Code    int
	Message string
}

func (e *APIError) Error() string {
	msg := cleanText(e.Message)
	msg = truncRunes(msg, 200)
	switch {
	case e.HTTP != 0 && e.HTTP != http.StatusOK:
		if msg != "" {
			return fmt.Sprintf("HTTP %d (%s)", e.HTTP, msg)
		}
		return fmt.Sprintf("HTTP %d", e.HTTP)
	default:
		return fmt.Sprintf("código %d (%s)", e.Code, msg)
	}
}

func apiBase(server string) string {
	if server == "cn" {
		return "https://api.io.mi.com/app"
	}
	return "https://" + server + ".api.io.mi.com/app"
}

func (s *Session) cookieHeader(mode apiMode) string {
	c := []string{
		"userId=" + s.userID,
		"yetAnotherServiceToken=" + s.serviceToken,
		"serviceToken=" + s.serviceToken,
		"locale=en_GB",
		"timezone=GMT+02:00",
		"is_daylight=1",
		"dst_offset=3600000",
		"channel=MI_APP_STORE",
	}
	if mode == modeBody && s.cUserID != "" {
		c = append(c, "cUserId="+s.cUserID)
	}
	return strings.Join(c, "; ")
}

// Call hace una llamada cifrada a la API y devuelve el campo "result" de la respuesta.
func (s *Session) Call(ctx context.Context, server, path, data string, mode apiMode, extra map[string]string) (json.RawMessage, error) {
	nonce := newNonce(s.now())
	params, key := encryptParams(path, data, s.ssecurity, nonce)
	nonceB64 := b64.EncodeToString(nonce)

	var req *http.Request
	var err error
	switch mode {
	case modeQuery:
		all := append(append([]kv{}, params...), kv{"ssecurity", s.ssecurityB64}, kv{"_nonce", nonceB64})
		req, err = http.NewRequestWithContext(ctx, "POST", apiBase(server)+path+"?"+encodeKV(all), nil)
		if err != nil {
			return nil, redactURLError(err)
		}
		req.Header.Set("Accept-Encoding", "identity")
		req.Header.Set("x-xiaomi-protocal-flag-cli", "PROTOCAL-HTTP2")
		req.Header.Set("MIOT-ENCRYPT-ALGORITHM", "ENCRYPT-RC4")
	case modeBody:
		all := append(append([]kv{}, params...), kv{"_nonce", nonceB64})
		req, err = http.NewRequestWithContext(ctx, "POST", apiBase(server)+path, strings.NewReader(encodeKV(all)))
		if err != nil {
			return nil, redactURLError(err)
		}
	}
	req.Header.Set("User-Agent", s.agent)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", s.cookieHeader(mode))
	for k, v := range extra {
		req.Header.Set(k, v)
	}

	res, err := s.api.Do(req)
	if err != nil {
		return nil, redactURLError(err)
	}
	defer res.Body.Close()
	body, err := readAll(res.Body)
	if err != nil {
		return nil, err
	}

	if res.StatusCode != http.StatusOK {
		return nil, &APIError{HTTP: res.StatusCode, Message: plainMessage(body)}
	}
	plain, err := decryptBody(key, body)
	if err != nil || !json.Valid(plain) {
		if msg := plainMessage(body); msg != "" {
			return nil, &APIError{HTTP: res.StatusCode, Message: msg}
		}
		return nil, errors.New("respuesta de la API ilegible")
	}

	var r struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Result  json.RawMessage `json:"result"`
	}
	if err = json.Unmarshal(plain, &r); err != nil {
		return nil, err
	}
	if r.Code != 0 {
		return nil, &APIError{Code: r.Code, Message: r.Message}
	}
	return r.Result, nil
}

// plainMessage extrae el mensaje de una respuesta de error no cifrada.
func plainMessage(body []byte) string {
	var r struct {
		Code    any    `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(bytes.TrimSpace(body), &r) == nil && (r.Message != "" || r.Code != nil) {
		return fmt.Sprintf("code=%v %s", r.Code, r.Message)
	}
	return ""
}

// ---------------------------------------------------------------------------
// Básculas y BLE key

type Scale struct {
	Server   string          `json:"servidor"`
	HomeID   string          `json:"hogar_id"`
	HomeName string          `json:"hogar,omitempty"`
	Name     string          `json:"nombre"`
	DID      string          `json:"did"`
	Model    string          `json:"modelo"`
	MAC      string          `json:"mac,omitempty"`
	BLEKey   string          `json:"ble_key,omitempty"`
	BLEData  json.RawMessage `json:"ble_datos,omitempty"`
}

func isScale(model string) bool {
	return strings.Contains(model, ".scales.") || strings.HasPrefix(model, "yunmai.scales")
}

func rawText(r json.RawMessage) string {
	return strings.Trim(strings.TrimSpace(string(r)), `"`)
}

type homeRef struct {
	ID, Owner, Name string
}

// FindScales recorre los servidores indicados y devuelve las básculas con su BLE key.
func (s *Session) FindScales(ctx context.Context, servers []string) ([]Scale, error) {
	var scales []Scale
	okServers := 0
	var lastErr error

	for _, server := range servers {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var homes []homeRef
		answered := false

		res, err := s.Call(ctx, server, "/v2/homeroom/gethome",
			`{"fg": true, "fetch_share": true, "fetch_share_dev": true, "limit": 300, "app_ver": 7}`, modeQuery, nil)
		if err != nil {
			s.log.Diag("servidor %s: lista de hogares -> %v", server, err)
			lastErr = err
		} else {
			answered = true
			var r struct {
				HomeList []struct {
					ID   json.RawMessage `json:"id"`
					Name string          `json:"name"`
				} `json:"homelist"`
			}
			_ = json.Unmarshal(res, &r)
			for _, h := range r.HomeList {
				homes = append(homes, homeRef{ID: rawText(h.ID), Owner: s.userID, Name: cleanText(h.Name)})
			}
		}

		res, err = s.Call(ctx, server, "/v2/user/get_device_cnt", `{ "fetch_own": true, "fetch_share": true}`, modeQuery, nil)
		if err != nil {
			s.log.Diag("servidor %s: hogares compartidos -> %v", server, err)
		} else {
			answered = true
			var r struct {
				Share struct {
					Family []struct {
						HomeID    json.RawMessage `json:"home_id"`
						HomeOwner json.RawMessage `json:"home_owner"`
					} `json:"share_family"`
				} `json:"share"`
			}
			_ = json.Unmarshal(res, &r)
			for _, h := range r.Share.Family {
				homes = append(homes, homeRef{ID: rawText(h.HomeID), Owner: rawText(h.HomeOwner)})
			}
		}
		if answered {
			okServers++
		}

		devices, found := 0, 0
		for _, h := range homes {
			if h.ID == "" || h.Owner == "" {
				continue
			}
			data := `{"home_owner": ` + h.Owner + `,"home_id": ` + h.ID +
				`,  "limit": 200,  "get_split_device": true, "support_smart_home": true}`
			res, err := s.Call(ctx, server, "/v2/home/home_device_list", data, modeQuery, nil)
			if err != nil {
				s.log.Diag("servidor %s: dispositivos de un hogar -> %v", server, err)
				lastErr = err
				continue
			}
			var r struct {
				DeviceInfo []struct {
					Name  string `json:"name"`
					DID   string `json:"did"`
					Model string `json:"model"`
					MAC   string `json:"mac"`
				} `json:"device_info"`
			}
			_ = json.Unmarshal(res, &r)
			devices += len(r.DeviceInfo)

			for _, d := range r.DeviceInfo {
				if !isScale(d.Model) {
					continue
				}
				found++
				sc := Scale{Server: server, HomeID: h.ID, HomeName: h.Name, Name: cleanText(d.Name), DID: d.DID, Model: d.Model, MAC: d.MAC}
				if strings.Contains(d.DID, "blt") {
					res, err := s.Call(ctx, server, "/v2/device/blt_get_beaconkey", `{"did":"`+d.DID+`","pdid":1}`, modeQuery, nil)
					if err != nil {
						s.log.Diag("servidor %s: BLE key de una báscula -> %v", server, err)
					} else {
						var k struct {
							BeaconKey string `json:"beaconkey"`
						}
						_ = json.Unmarshal(res, &k)
						sc.BLEKey = k.BeaconKey
						sc.BLEData = res
					}
				}
				s.log.Diag("servidor %s: báscula encontrada (modelo %s, BLE key %s)", server, cleanText(d.Model), yesNo(sc.BLEKey != ""))
				scales = append(scales, sc)
			}
		}
		s.log.Diag("servidor %s: %d hogares, %d dispositivos, %d básculas", server, len(homes), devices, found)
	}

	if okServers == 0 && lastErr != nil {
		return nil, fmt.Errorf("ningún servidor de Xiaomi respondió a la consulta de dispositivos (último error: %v)", lastErr)
	}
	return scales, nil
}

func yesNo(b bool) string {
	if b {
		return "sí"
	}
	return "no"
}

// ---------------------------------------------------------------------------
// Historial

// History descarga todas las pesadas guardadas en la nube para un modelo de báscula,
// de todos los usuarios de la familia. Devuelve los registros tal cual los da Xiaomi.
func (s *Session) History(ctx context.Context, server, model string, progress func(n int)) ([]json.RawMessage, error) {
	const maxPages = 5000
	var all []json.RawMessage
	seen := map[string]bool{}
	// Límite superior de la primera página: ahora + 2 días, por si el reloj del PC va
	// atrasado (si no, se perderían en silencio las pesadas más recientes).
	ts := s.now().Add(48 * time.Hour).UnixMilli()
	mode := modeBody
	fallbackTried := false
	hdr := map[string]string{"MIOT-REQUEST-MODEL": model}

	for page := 1; page <= maxPages; page++ {
		if ctx.Err() != nil {
			return all, ctx.Err()
		}
		var path, data string
		if server == "cn" {
			path = "/eco/scale/getData"
			data = fmt.Sprintf(`{"param":{"endTime":1,"beginTime":%d},"model":"%s","uid":%s,"did":0}`, ts, model, s.userID)
		} else {
			path = "/eco/common/scale/getUserDataByPage"
			data = fmt.Sprintf(`{"endTime":1,"beginTime":%d,"model":"%s","uid":"%s","did":0,"accountId":0}`, ts, model, s.userID)
		}

		res, err := s.Call(ctx, server, path, data, mode, hdr)
		if err != nil {
			s.log.Diag("historial %s/%s: página %d (%s) -> %v", server, cleanText(model), page, mode, err)
			if page == 1 && !fallbackTried {
				fallbackTried = true
				mode = modeQuery
				s.log.Diag("historial %s/%s: se reintenta con %s", server, cleanText(model), mode)
				page--
				continue
			}
			return all, fmt.Errorf("fallo al descargar la página %d del historial: %w", page, err)
		}

		var items []json.RawMessage
		if len(bytes.TrimSpace(res)) > 0 && string(bytes.TrimSpace(res)) != "null" {
			if err := json.Unmarshal(res, &items); err != nil {
				return all, fmt.Errorf("formato inesperado en la página %d del historial: %w", page, err)
			}
		}

		added := 0
		oldest := int64(0)
		for _, it := range items {
			var c bytes.Buffer
			if json.Compact(&c, it) != nil {
				c.Reset()
				c.Write(it)
			}
			if !seen[c.String()] {
				seen[c.String()] = true
				all = append(all, json.RawMessage(c.Bytes()))
				added++
			}
			if ms := pageTime(server, it); ms > 0 && (oldest == 0 || ms < oldest) {
				oldest = ms
			}
		}
		s.log.Diag("historial %s/%s: página %d (%s): %d registros, %d nuevos", server, cleanText(model), page, mode, len(items), added)
		if progress != nil {
			progress(len(all))
		}

		// Fin: página vacía o sin registros nuevos. Si hay registros nuevos pero no se
		// puede retroceder en el tiempo, se avisa en vez de cortar el historial en silencio.
		if len(items) == 0 || added == 0 {
			break
		}
		if oldest <= 0 || oldest >= ts {
			return all, fmt.Errorf("no se pudo seguir paginando el historial tras la página %d (fechas no reconocidas)", page)
		}
		if page == maxPages {
			return all, fmt.Errorf("el historial tiene más de %d páginas: se ha detenido la descarga", maxPages)
		}
		ts = oldest
		if err := sleepCtx(ctx, s.pageDelay); err != nil {
			return all, err
		}
	}
	return all, nil
}
