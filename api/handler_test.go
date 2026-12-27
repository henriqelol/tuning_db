package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func do(t *testing.T, method, target, body string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	NewRouter().ServeHTTP(rec, req)
	return rec
}

func TestTuneJSON(t *testing.T) {
	rec := do(t, http.MethodPost, "/tune", `{"memory_gb": 4, "vcpus": 2}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, corpo: %s", rec.Code, rec.Body)
	}
	var resp struct {
		Input  map[string]any `json:"input"`
		Params map[string]any `json:"params"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Params["innodb_buffer_pool_size"] != "2816M" {
		t.Errorf("params = %v", resp.Params)
	}
	if resp.Input["db_version"] != "8.0" {
		t.Errorf("input = %v", resp.Input)
	}
}

func TestTuneCNF(t *testing.T) {
	for name, r := range map[string]*httptest.ResponseRecorder{
		"query":  do(t, http.MethodPost, "/tune?format=cnf", `{"memory_gb": 8, "vcpus": 4}`, nil),
		"accept": do(t, http.MethodPost, "/tune", `{"memory_gb": 8, "vcpus": 4}`, map[string]string{"Accept": "text/plain"}),
	} {
		if r.Code != http.StatusOK || !strings.HasPrefix(r.Header().Get("Content-Type"), "text/plain") {
			t.Errorf("%s: status %d, content-type %q", name, r.Code, r.Header().Get("Content-Type"))
		}
		if !strings.Contains(r.Body.String(), "[mysqld]") {
			t.Errorf("%s: corpo sem [mysqld]: %s", name, r.Body)
		}
	}
}

func TestTuneErros(t *testing.T) {
	cases := map[string]struct {
		method, body string
		status       int
	}{
		"campo desconhecido": {http.MethodPost, `{"memory": "4 GB", "vcpus": 2}`, http.StatusBadRequest},
		"json quebrado":      {http.MethodPost, `{"memory_gb":`, http.StatusBadRequest},
		"corpo vazio":        {http.MethodPost, ``, http.StatusBadRequest},
		"valores inválidos":  {http.MethodPost, `{"memory_gb": 0, "vcpus": 2}`, http.StatusUnprocessableEntity},
		"versão inválida":    {http.MethodPost, `{"memory_gb": 4, "vcpus": 2, "db_version": "5.7"}`, http.StatusUnprocessableEntity},
		"método errado":      {http.MethodGet, ``, http.StatusMethodNotAllowed},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rec := do(t, c.method, "/tune", c.body, nil)
			if rec.Code != c.status {
				t.Errorf("status = %d, quero %d (corpo: %s)", rec.Code, c.status, rec.Body)
			}
		})
	}
}

func TestHealthz(t *testing.T) {
	if rec := do(t, http.MethodGet, "/healthz", "", nil); rec.Code != http.StatusOK {
		t.Errorf("status = %d", rec.Code)
	}
}
