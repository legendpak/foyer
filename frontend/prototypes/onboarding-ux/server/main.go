// PROTOTYPE (throwaway): serves the SvelteKit static build with the planned split CSP.
// The header lists every non-script fetch directive explicitly and has no default-src, so the script rules (with the
// per-build boot-script hash) come only from SvelteKit's <meta> tag. -csp=strict adds default-src 'self'
// to the header to show why the header must not have one.
package main

import (
	"flag"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"strings"
)

// style-src-attr: the one inline style attribute SvelteKit's route announcer ships (root.svelte), by hash.
// img-src data:: UI SDK's web.css draws its icons (chevrons, checks, eye) as data: SVG images.
const split = "style-src 'self'; style-src-attr 'unsafe-hashes' 'sha256-S8qMpvofolR8Mpjy4kQvEm7m1q8clzU4dfDH0AmvZjo='; img-src 'self' data:; font-src 'self'; connect-src 'self'; " +
	"media-src 'self'; manifest-src 'self'; worker-src 'self'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; report-uri /csp-report"

func main() {
	dir := flag.String("dir", "../build", "static build directory")
	addr := flag.String("addr", "127.0.0.1:8787", "listen address")
	mode := flag.String("csp", "split", "split | strict")
	flag.Parse()

	policy := split
	if *mode == "strict" {
		policy = "default-src 'self'; " + split
	}

	files := http.FileServer(http.Dir(*dir))
	mux := http.NewServeMux()
	logBody := func(prefix string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(io.LimitReader(r.Body, 8192))
			log.Printf("%s %s %s", prefix, r.UserAgent(), b)
			w.WriteHeader(http.StatusNoContent)
		}
	}
	mux.HandleFunc("POST /csp-report", logBody("HEADER-REPORT"))
	mux.HandleFunc("POST /csp-log", logBody("PAGE-EVENT"))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		p := path.Clean(r.URL.Path)
		if _, err := os.Stat(*dir + p); err != nil || strings.HasSuffix(p, "/") || p == "/" {
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFile(w, r, *dir+"/200.html") // SPA fallback
			return
		}
		files.ServeHTTP(w, r)
	})
	log.Printf("serving %s on http://%s with CSP %q", *dir, *addr, policy)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
