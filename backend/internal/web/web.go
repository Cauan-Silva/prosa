// Package web serve as telas (o React compilado, embutido no binário).
package web

import (
	"bytes"
	"compress/gzip"
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// O Dockerfile copia o frontend/dist para cá antes de compilar. Sem ele (rodando o Go
// direto, com o Vite à parte), só existe o .gitkeep e a raiz mostra um aviso.
//
//go:embed all:dist
var arquivos embed.FS

func init() {
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
	_ = mime.AddExtensionType(".webp", "image/webp")
	_ = mime.AddExtensionType(".wasm", "application/wasm")
}

// Tipos que vale a pena comprimir (imagens e fontes já vêm comprimidas).
var compressiveis = map[string]bool{
	".html": true, ".js": true, ".css": true, ".json": true, ".webmanifest": true,
	".svg": true, ".txt": true, ".wasm": true,
}

// comprimido é a versão gzip de um arquivo, feita uma vez só ao subir o servidor.
type comprimido struct {
	dados []byte
	tipo  string
}

// comprimirTudo gera o gzip dos arquivos de texto do site. Leva uma fração de segundo
// (o site tem poucos arquivos) e economiza uns 70% do download em toda visita.
func comprimirTudo(dist fs.FS) map[string]comprimido {
	saida := map[string]comprimido{}
	_ = fs.WalkDir(dist, ".", func(caminho string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !compressiveis[path.Ext(caminho)] {
			return nil
		}
		original, err := fs.ReadFile(dist, caminho)
		if err != nil || len(original) < 1024 {
			return nil
		}
		var b bytes.Buffer
		gz, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
		gz.Write(original)
		gz.Close()
		if b.Len() >= len(original)*9/10 {
			return nil // quase não diminui: não compensa
		}
		tipo := mime.TypeByExtension(path.Ext(caminho))
		if tipo == "" {
			tipo = "application/octet-stream"
		}
		saida[caminho] = comprimido{dados: b.Bytes(), tipo: tipo}
		return nil
	})
	return saida
}

func aceitaGzip(r *http.Request) bool {
	for _, parte := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		nome, q, _ := strings.Cut(strings.TrimSpace(parte), ";")
		if strings.EqualFold(strings.TrimSpace(nome), "gzip") && strings.TrimSpace(q) != "q=0" {
			return true
		}
	}
	return false
}

// entregarComprimido responde com a versão gzip, se houver e o navegador aceitar.
func entregarComprimido(w http.ResponseWriter, r *http.Request, gz map[string]comprimido, caminho string) bool {
	c, ok := gz[caminho]
	if !ok || !aceitaGzip(r) || r.Header.Get("Range") != "" {
		return false
	}
	h := w.Header()
	h.Set("Content-Type", c.tipo)
	h.Set("Content-Encoding", "gzip")
	h.Set("Content-Length", strconv.Itoa(len(c.dados)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		w.Write(c.dados)
	}
	return true
}

// Telas devolve o handler que serve o site. Caminhos que não são arquivos (ex.: /s/1/2)
// recebem o index.html, para o roteador do React decidir o que mostrar.
func Telas() http.Handler {
	dist, _ := fs.Sub(arquivos, "dist")
	index, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write([]byte("API do Prosa no ar. As telas não foram compiladas: rode o front-end com \"npm run dev\" na pasta frontend."))
		})
	}
	return servir(dist, index)
}

func servir(dist fs.FS, index []byte) http.Handler {
	arquivosEstaticos := http.FileServerFS(dist)
	gz := comprimirTudo(dist)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Vary", "Accept-Encoding")
		caminho := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if caminho != "" && caminho != "index.html" {
			if info, err := fs.Stat(dist, caminho); err == nil && !info.IsDir() {
				switch {
				case strings.HasPrefix(caminho, "assets/"):
					// Os arquivos do Vite têm o hash no nome: podem ficar em cache para sempre.
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				case caminho == "sw.js":
					w.Header().Set("Cache-Control", "no-cache") // atualização do service worker chega na hora
				default:
					// Ícones, capa, ruído da voz: mudam raramente. Um dia de cache, e depois o
					// navegador só confere se mudou (o FileServer responde 304).
					w.Header().Set("Cache-Control", "public, max-age=86400")
				}
				if !entregarComprimido(w, r, gz, caminho) {
					arquivosEstaticos.ServeHTTP(w, r)
				}
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		if entregarComprimido(w, r, gz, "index.html") {
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(index)
	})
}
