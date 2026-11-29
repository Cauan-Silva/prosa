package web

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func siteDeTeste() (fstest.MapFS, []byte) {
	js := strings.Repeat("console.log('prosa');\n", 500)
	index := "<!doctype html><title>Prosa</title>" + strings.Repeat("<!-- -->", 200)
	return fstest.MapFS{
		"index.html":             {Data: []byte(index)},
		"assets/index-abc.js":    {Data: []byte(js)},
		"assets/fonte-abc.woff2": {Data: []byte(strings.Repeat("x", 4000))},
		"icone-32.png":           {Data: []byte("png")},
	}, []byte(index)
}

func pedir(t *testing.T, h http.Handler, caminho string, gzip bool) *http.Response {
	t.Helper()
	req := httptest.NewRequest("GET", caminho, nil)
	if gzip {
		req.Header.Set("Accept-Encoding", "br, gzip;q=0.9")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Result()
}

func TestComprimeQuemAceita(t *testing.T) {
	dist, index := siteDeTeste()
	h := servir(dist, index)

	r := pedir(t, h, "/assets/index-abc.js", true)
	if r.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("esperava gzip, veio %q", r.Header.Get("Content-Encoding"))
	}
	if !strings.Contains(r.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("assets deveriam ficar em cache para sempre: %q", r.Header.Get("Cache-Control"))
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "text/javascript") {
		t.Errorf("tipo errado: %q", r.Header.Get("Content-Type"))
	}
	leitor, err := gzip.NewReader(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	corpo, _ := io.ReadAll(leitor)
	if string(corpo) != string(dist["assets/index-abc.js"].Data) {
		t.Error("o conteúdo descomprimido não bate com o original")
	}

	// Sem Accept-Encoding: arquivo original.
	r = pedir(t, h, "/assets/index-abc.js", false)
	if r.Header.Get("Content-Encoding") != "" {
		t.Errorf("não deveria comprimir sem o navegador pedir")
	}
	if r.Header.Get("Vary") != "Accept-Encoding" {
		t.Errorf("faltou Vary: %q", r.Header.Get("Vary"))
	}
}

func TestRotasDoReactRecebemIndexComprimido(t *testing.T) {
	dist, index := siteDeTeste()
	h := servir(dist, index)
	r := pedir(t, h, "/s/1/2", true)
	if r.Header.Get("Content-Encoding") != "gzip" || r.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("index: encoding %q, cache %q", r.Header.Get("Content-Encoding"), r.Header.Get("Cache-Control"))
	}
	r = pedir(t, h, "/redefinir-senha", false)
	corpo, _ := io.ReadAll(r.Body)
	if string(corpo) != string(index) {
		t.Error("sem gzip deveria vir o index.html original")
	}
}

func TestNaoComprimeFonteNemImagem(t *testing.T) {
	dist, index := siteDeTeste()
	h := servir(dist, index)
	if r := pedir(t, h, "/assets/fonte-abc.woff2", true); r.Header.Get("Content-Encoding") != "" {
		t.Error("woff2 já é comprimido")
	}
	r := pedir(t, h, "/icone-32.png", true)
	if r.Header.Get("Content-Encoding") != "" || r.Header.Get("Cache-Control") != "public, max-age=86400" {
		t.Errorf("ícone: encoding %q, cache %q", r.Header.Get("Content-Encoding"), r.Header.Get("Cache-Control"))
	}
}

func TestAceitaGzip(t *testing.T) {
	casos := map[string]bool{"gzip": true, "br, gzip": true, "gzip;q=0": false, "br": false, "": false, "GZIP": true}
	for cabecalho, esperado := range casos {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Accept-Encoding", cabecalho)
		if aceitaGzip(r) != esperado {
			t.Errorf("%q: esperava %v", cabecalho, esperado)
		}
	}
}
