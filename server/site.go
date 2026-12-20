package main

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
)

type release struct {
	dir string
	sha string
}

// site liefert Dateien aus dem aktuell aktiven Verzeichnis aus. Ein neuer
// Stand wird per atomarem Zeigertausch aktiviert.
type site struct {
	cur atomic.Pointer[release]
}

func newSite(defaultDir string) *site {
	s := &site{}
	s.cur.Store(&release{dir: defaultDir, sha: "image"})
	return s
}

func (s *site) swap(dir, sha string) (old *release) {
	return s.cur.Swap(&release{dir: dir, sha: sha})
}

func (s *site) version() string { return s.cur.Load().sha }

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	root := s.cur.Load().dir
	p := path.Clean("/" + r.URL.Path)

	// Verzeichnisse ohne Slash umleiten, index.html ausliefern,
	// "/impressum" -> "/impressum.html".
	candidates := []string{p}
	if strings.HasSuffix(r.URL.Path, "/") || p == "/" {
		candidates = []string{path.Join(p, "index.html")}
	} else if path.Ext(p) == "" {
		candidates = append(candidates, p+".html")
	}

	for _, c := range candidates {
		fp := filepath.Join(root, filepath.FromSlash(c))
		fi, err := os.Stat(fp)
		if err != nil {
			continue
		}
		if fi.IsDir() {
			if _, err := os.Stat(filepath.Join(fp, "index.html")); err == nil {
				http.Redirect(w, r, p+"/", http.StatusMovedPermanently)
				return
			}
			continue
		}
		serveFile(w, r, fp, http.StatusOK)
		return
	}

	nf := filepath.Join(root, "404.html")
	if _, err := os.Stat(nf); err == nil {
		serveFile(w, r, nf, http.StatusNotFound)
		return
	}
	http.NotFound(w, r)
}

func serveFile(w http.ResponseWriter, r *http.Request, fp string, status int) {
	f, err := os.Open(fp)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// HTML, CSS und JS immer neu prüfen lassen (ETag/Last-Modified),
	// damit nach einem Inhalts-Update nichts Altes aus dem Cache kommt.
	if ext := filepath.Ext(fp); ext == ".html" || ext == ".css" || ext == ".js" {
		w.Header().Set("Cache-Control", "no-cache")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}

	if status != http.StatusOK {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		if r.Method != http.MethodHead {
			buf := make([]byte, 32<<10)
			for {
				n, err := f.Read(buf)
				w.Write(buf[:n])
				if err != nil {
					break
				}
			}
		}
		return
	}
	http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
}
