package polyfill

import (
	"bufio"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dop251/goja"
	"github.com/dop251/goja_nodejs/eventloop"
	"golang.org/x/net/html/charset"
	"golang.org/x/net/publicsuffix"
)

const (
	defaultAxiosMaxContentBytes = 16 << 20
	hardAxiosMaxContentBytes    = 32 << 20
	maxAxiosInFlightPerVM       = 32
)

var safeAxiosTransport = NewSafeTransport()

var defaultHTTPClient = &http.Client{
	Timeout:       30 * time.Second,
	Transport:     safeAxiosTransport,
	CheckRedirect: SafeCheckRedirect(-1, false),
}

// CreateAxiosModule creates the 'axios' module bound to an EventLoop
func CreateAxiosModule(vm *goja.Runtime, loop *eventloop.EventLoop, contexts ...context.Context) goja.Value {
	return createAxiosModule(vm, loop, nil, true, contexts...)
}

type preparedAxiosRequest struct {
	reqURL           string
	method           string
	headers          http.Header
	body             []byte
	timeout          time.Duration
	withCredentials  bool
	redirectLimit    int
	redirectLimitSet bool
	contentLimit     int64
	responseType     string
	responseEncoding string
	safeConfig       map[string]interface{}
}

func parseAxiosInt64(v interface{}) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case int32:
		return int64(x), true
	case float64:
		return int64(x), true
	case float32:
		return int64(x), true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		if err == nil {
			return n, true
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err == nil {
			return int64(f), true
		}
	}
	return 0, false
}

func formatAxiosScalar(v interface{}) string {
	switch x := v.(type) {
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	default:
		return fmt.Sprint(x)
	}
}

func prepareAxiosRequest(reqCfg map[string]interface{}) (*preparedAxiosRequest, error) {
	reqURL, _ := reqCfg["url"].(string)
	if base, ok := reqCfg["baseURL"].(string); ok && base != "" {
		if parsed, e := url.Parse(reqURL); e == nil && !parsed.IsAbs() && parsed.Host == "" {
			if reqURL == "" {
				reqURL = base
			} else {
				reqURL = strings.TrimRight(base, "/") + "/" + strings.TrimLeft(reqURL, "/")
			}
		}
	}
	method, _ := reqCfg["method"].(string)
	if method == "" {
		method = "GET"
	}
	method = strings.ToUpper(method)

	if paramsVal, ok := reqCfg["params"]; ok && paramsVal != nil {
		parsedURL, err := url.Parse(reqURL)
		if err == nil {
			q := parsedURL.Query()
			switch p := paramsVal.(type) {
			case map[string]interface{}:
				for k, v := range p {
					if v != nil {
						q.Set(k, formatAxiosScalar(v))
					}
				}
			case string:
				extraVals, _ := url.ParseQuery(p)
				for k, v := range extraVals {
					for _, subV := range v {
						q.Add(k, subV)
					}
				}
			}
			parsedURL.RawQuery = q.Encode()
			reqURL = parsedURL.String()
		}
	}

	if _, err := ValidateExternalURL(reqURL, false); err != nil {
		return nil, err
	}

	var body []byte
	var isJSON bool
	if dataVal, ok := reqCfg["data"]; ok && dataVal != nil {
		switch d := dataVal.(type) {
		case string:
			body = []byte(d)
		case []byte:
			body = append([]byte(nil), d...)
		default:
			jsonBytes, err := json.Marshal(d)
			if err != nil {
				return nil, fmt.Errorf("encode request data: %w", err)
			}
			body = jsonBytes
			isJSON = true
		}
	}

	headers := make(http.Header)
	headers.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/121.0.0.0 Safari/537.36")
	if isJSON {
		headers.Set("Content-Type", "application/json;charset=utf-8")
	}
	if headersVal, ok := reqCfg["headers"]; ok && headersVal != nil {
		if hMap, ok := headersVal.(map[string]interface{}); ok {
			for k, v := range hMap {
				if v != nil {
					headers.Set(k, formatAxiosScalar(v))
				}
			}
		}
	}

	var timeout time.Duration
	if timeoutVal, ok := reqCfg["timeout"]; ok && timeoutVal != nil {
		if ms, ok := parseAxiosInt64(timeoutVal); ok && ms > 0 {
			timeout = time.Duration(ms) * time.Millisecond
		}
	}
	withCredentials, _ := reqCfg["withCredentials"].(bool)
	redirectLimit := -1
	redirectLimitSet := false
	if rawLimit, ok := reqCfg["maxRedirects"]; ok && rawLimit != nil {
		if n, parsed := parseAxiosInt64(rawLimit); parsed && n >= 0 {
			redirectLimit = int(n)
			redirectLimitSet = true
		}
	}

	contentLimit := int64(defaultAxiosMaxContentBytes)
	if value, ok := reqCfg["maxContentLength"]; ok && value != nil {
		if n, parsed := parseAxiosInt64(value); parsed && n > 0 {
			if n > hardAxiosMaxContentBytes {
				n = hardAxiosMaxContentBytes
			}
			contentLimit = n
		}
	}

	responseType, _ := reqCfg["responseType"].(string)
	responseEncoding, _ := reqCfg["responseEncoding"].(string)

	// Build a detached config snapshot for JS callbacks so no Go map is ever
	// shared between the event loop thread and background HTTP goroutines.
	safeConfig := map[string]interface{}{
		"url":          reqURL,
		"method":       method,
		"responseType": responseType,
	}

	return &preparedAxiosRequest{
		reqURL:           reqURL,
		method:           method,
		headers:          headers,
		body:             body,
		timeout:          timeout,
		withCredentials:  withCredentials,
		redirectLimit:    redirectLimit,
		redirectLimitSet: redirectLimitSet,
		contentLimit:     contentLimit,
		responseType:     responseType,
		responseEncoding: responseEncoding,
		safeConfig:       safeConfig,
	}, nil
}

func createAxiosModule(vm *goja.Runtime, loop *eventloop.EventLoop, boundary func(func()), allowNetwork bool, contexts ...context.Context) goja.Value {
	runOnLoop := func(fn func(*goja.Runtime)) {
		loop.RunOnLoop(func(vm *goja.Runtime) {
			if boundary != nil {
				boundary(func() { fn(vm) })
			} else {
				fn(vm)
			}
		})
	}
	ctx := context.Background()
	if len(contexts) > 0 {
		ctx = contexts[0]
	}
	sem := make(chan struct{}, maxAxiosInFlightPerVM)
	var makeAxios func(defaults map[string]interface{}) goja.Value

	executeRequest := func(reqCfg map[string]interface{}, jar http.CookieJar, resolve, reject func(interface{}) error) {
		if !allowNetwork {
			_ = reject(vm.NewGoError(fmt.Errorf("network access is disabled during plugin metadata discovery")))
			return
		}
		prepared, err := prepareAxiosRequest(reqCfg)
		if err != nil {
			_ = reject(vm.NewGoError(err))
			return
		}
		select {
		case sem <- struct{}{}:
		default:
			_ = reject(vm.NewGoError(fmt.Errorf("too many concurrent HTTP requests")))
			return
		}
		go func() {
			defer func() { <-sem }()

			var bodyReader io.Reader
			if prepared.body != nil {
				bodyReader = bytes.NewReader(prepared.body)
			}
			httpReq, err := http.NewRequestWithContext(ctx, prepared.method, prepared.reqURL, bodyReader)
			if err != nil {
				runOnLoop(func(v *goja.Runtime) {
					reject(v.NewGoError(err))
				})
				return
			}
			httpReq.Header = prepared.headers.Clone()

			client := defaultHTTPClient
			if prepared.timeout > 0 || prepared.withCredentials || prepared.redirectLimitSet {
				copied := *defaultHTTPClient
				if prepared.timeout > 0 {
					copied.Timeout = prepared.timeout
				}
				if prepared.withCredentials {
					copied.Jar = jar
				}
				if prepared.redirectLimitSet {
					copied.CheckRedirect = SafeCheckRedirect(prepared.redirectLimit, false)
				}
				client = &copied
			}

			resp, err := client.Do(httpReq)
			if err != nil {
				runOnLoop(func(v *goja.Runtime) {
					reject(v.NewGoError(err))
				})
				return
			}
			defer resp.Body.Close()

			var reader io.Reader = resp.Body
			// Decompress if gzip / deflate
			encoding := strings.ToLower(resp.Header.Get("Content-Encoding"))
			if strings.Contains(encoding, "gzip") {
				if gz, err := gzip.NewReader(resp.Body); err == nil {
					defer gz.Close()
					reader = gz
				}
			} else if strings.Contains(encoding, "deflate") {
				br := bufio.NewReader(resp.Body)
				peek, _ := br.Peek(6)
				isZlib := false
				if len(peek) >= 2 {
					if testZr, testErr := zlib.NewReader(bytes.NewReader(peek)); testErr == nil {
						_ = testZr.Close()
						isZlib = true
					}
				}
				if isZlib {
					if zr, err := zlib.NewReader(br); err == nil {
						defer zr.Close()
						reader = zr
					}
				} else {
					fr := flate.NewReader(br)
					defer fr.Close()
					reader = fr
				}
			}

			reader = io.LimitReader(reader, prepared.contentLimit+1)
			respBytes, err := io.ReadAll(reader)
			if err != nil {
				runOnLoop(func(v *goja.Runtime) {
					reject(v.NewGoError(err))
				})
				return
			}
			if int64(len(respBytes)) > prepared.contentLimit {
				runOnLoop(func(v *goja.Runtime) {
					reject(v.NewGoError(fmt.Errorf("response exceeds maxContentLength")))
				})
				return
			}

			if prepared.responseType != "arraybuffer" {
				encName := prepared.responseEncoding
				if encName == "" {
					if _, params, parseErr := mime.ParseMediaType(resp.Header.Get("Content-Type")); parseErr == nil {
						encName = params["charset"]
					}
				}
				if enc, _ := charset.Lookup(encName); enc != nil {
					if decoded, decodeErr := enc.NewDecoder().Bytes(respBytes); decodeErr == nil {
						respBytes = decoded
					}
				}
				respBytes = bytes.TrimPrefix(respBytes, []byte("\xef\xbb\xbf"))
			}

			runOnLoop(func(v *goja.Runtime) {
				resObj := v.NewObject()
				_ = resObj.Set("status", resp.StatusCode)
				_ = resObj.Set("statusText", resp.Status)

				headersObj := v.NewObject()
				for k, vals := range resp.Header {
					lk := strings.ToLower(k)
					if lk == "set-cookie" {
						_ = headersObj.Set(lk, vals)
					} else {
						_ = headersObj.Set(lk, strings.Join(vals, ", "))
					}
				}
				_ = resObj.Set("headers", headersObj)
				_ = resObj.Set("config", prepared.safeConfig)

				if prepared.responseType == "arraybuffer" {
					_ = resObj.Set("data", v.NewArrayBuffer(respBytes))
				} else if prepared.responseType == "text" {
					_ = resObj.Set("data", string(respBytes))
				} else {
					// Attempt JSON parse
					var jsonVal interface{}
					if err := json.Unmarshal(respBytes, &jsonVal); err == nil {
						_ = resObj.Set("data", jsonVal)
					} else {
						_ = resObj.Set("data", string(respBytes))
					}
				}

				if resp.StatusCode >= 200 && resp.StatusCode < 400 {
					resolve(resObj)
				} else {
					// Axios treats >= 400 as error, but still attaches response
					errObj := v.NewObject()
					_ = errObj.Set("message", fmt.Sprintf("Request failed with status code %d", resp.StatusCode))
					_ = errObj.Set("response", resObj)
					_ = errObj.Set("config", prepared.safeConfig)
					reject(errObj)
				}
			})
		}()
	}

	makeAxios = func(defaults map[string]interface{}) goja.Value {
		jar, _ := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
		axiosFn := func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 {
				return goja.Undefined()
			}
			cfg := make(map[string]interface{})
			for k, v := range defaults {
				mergeAxiosField(cfg, k, v)
			}

			if urlStr, ok := call.Arguments[0].Export().(string); ok {
				cfg["url"] = urlStr
				if len(call.Arguments) > 1 && !goja.IsUndefined(call.Arguments[1]) {
					if extraCfg, ok := call.Arguments[1].Export().(map[string]interface{}); ok {
						for k, v := range extraCfg {
							mergeAxiosField(cfg, k, v)
						}
					}
				}
			} else if objCfg, ok := call.Arguments[0].Export().(map[string]interface{}); ok {
				for k, v := range objCfg {
					mergeAxiosField(cfg, k, v)
				}
			}

			promise, resolve, reject := vm.NewPromise()
			executeRequest(cfg, jar, resolve, reject)
			return vm.ToValue(promise)
		}

		fnVal := vm.ToValue(axiosFn)
		axiosObj := fnVal.ToObject(vm)

		_ = axiosObj.Set("get", func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 {
				return goja.Undefined()
			}
			cfg := make(map[string]interface{})
			for k, v := range defaults {
				mergeAxiosField(cfg, k, v)
			}
			cfg["method"] = "GET"
			cfg["url"] = call.Arguments[0].String()
			if len(call.Arguments) > 1 && !goja.IsUndefined(call.Arguments[1]) {
				if extra, ok := call.Arguments[1].Export().(map[string]interface{}); ok {
					for k, v := range extra {
						mergeAxiosField(cfg, k, v)
					}
				}
			}
			promise, resolve, reject := vm.NewPromise()
			executeRequest(cfg, jar, resolve, reject)
			return vm.ToValue(promise)
		})

		_ = axiosObj.Set("post", func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 {
				return goja.Undefined()
			}
			cfg := make(map[string]interface{})
			for k, v := range defaults {
				mergeAxiosField(cfg, k, v)
			}
			cfg["method"] = "POST"
			cfg["url"] = call.Arguments[0].String()
			if len(call.Arguments) > 1 && !goja.IsUndefined(call.Arguments[1]) {
				cfg["data"] = call.Arguments[1].Export()
			}
			if len(call.Arguments) > 2 && !goja.IsUndefined(call.Arguments[2]) {
				if extra, ok := call.Arguments[2].Export().(map[string]interface{}); ok {
					for k, v := range extra {
						mergeAxiosField(cfg, k, v)
					}
				}
			}
			promise, resolve, reject := vm.NewPromise()
			executeRequest(cfg, jar, resolve, reject)
			return vm.ToValue(promise)
		})

		_ = axiosObj.Set("request", axiosFn)
		// A jar belongs to this axios instance and is used only for requests
		// explicitly made with withCredentials. It is never persisted by the host.
		_ = axiosObj.Set("getCookieHeader", func(address string) string {
			parsed, err := url.Parse(address)
			if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
				return ""
			}
			req := &http.Request{Header: make(http.Header)}
			for _, cookie := range jar.Cookies(parsed) {
				req.AddCookie(cookie)
			}
			return req.Header.Get("Cookie")
		})

		_ = axiosObj.Set("create", func(call goja.FunctionCall) goja.Value {
			newDefaults := make(map[string]interface{})
			for k, v := range defaults {
				mergeAxiosField(newDefaults, k, v)
			}
			if len(call.Arguments) > 0 && !goja.IsUndefined(call.Arguments[0]) {
				if custom, ok := call.Arguments[0].Export().(map[string]interface{}); ok {
					for k, v := range custom {
						mergeAxiosField(newDefaults, k, v)
					}
				}
			}
			return makeAxios(newDefaults)
		})

		_ = axiosObj.Set("default", axiosObj)
		return fnVal
	}

	return makeAxios(nil)
}

func mergeAxiosField(dst map[string]interface{}, key string, value interface{}) {
	if key == "headers" || key == "params" {
		if incoming, ok := value.(map[string]interface{}); ok {
			merged := make(map[string]interface{})
			if old, ok := dst[key].(map[string]interface{}); ok {
				for k, v := range old {
					merged[k] = v
				}
			}
			for k, v := range incoming {
				merged[k] = v
			}
			dst[key] = merged
			return
		}
	}
	dst[key] = value
}
