package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"sync"
)

const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

type store struct {
	mu   sync.RWMutex
	urls map[string]string
}

func newStore() *store {
	return &store{urls: make(map[string]string)}
}

func (s *store) save(code, rawURL string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.urls[code] = rawURL
}

func (s *store) lookup(code string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.urls[code]
	return u, ok
}

func (s *store) exists(code string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.urls[code]
	return ok
}

func generateCode() (string, error) {
	b := make([]byte, 6)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			return "", err
		}
		b[i] = charset[n.Int64()]
	}
	return string(b), nil
}

const page = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>URL Shortener</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  body { font-family: system-ui, sans-serif; background: #0f172a; color: #e2e8f0; min-height: 100vh; display: flex; align-items: center; justify-content: center; }
  .card { background: #1e293b; border-radius: 12px; padding: 2rem; width: 90vw; max-width: 480px; }
  h1 { font-size: 1.5rem; margin-bottom: 1.5rem; text-align: center; }
  input, button { width: 100%; padding: 0.75rem 1rem; border-radius: 8px; border: none; font-size: 1rem; }
  input { background: #0f172a; color: #e2e8f0; margin-bottom: 0.75rem; border: 1px solid #334155; }
  input:focus { outline: 2px solid #3b82f6; }
  button { background: #3b82f6; color: white; cursor: pointer; font-weight: 600; }
  button:active { background: #2563eb; }
  .result { margin-top: 1rem; padding: 0.75rem 1rem; background: #0f172a; border-radius: 8px; word-break: break-all; display: none; }
  .result a { color: #60a5fa; text-decoration: none; }
  .result a:active { color: #93c5fd; }
  .error { color: #f87171; }
  .copied { font-size: 0.85rem; color: #4ade80; margin-top: 0.5rem; }
</style>
</head>
<body>
<div class="card">
  <h1>URL Shortener</h1>
  <form id="f">
    <input id="url" type="url" placeholder="https://example.com" required autofocus>
    <button type="submit">Shorten</button>
  </form>
  <div class="result" id="res"></div>
</div>
<script>
document.getElementById('f').onsubmit = async (e) => {
  e.preventDefault();
  const res = document.getElementById('res');
  const url = document.getElementById('url').value;
  try {
    const r = await fetch('/shorten', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({url})
    });
    if (!r.ok) { const d = await r.json(); throw new Error(d.error); }
    const d = await r.json();
    res.innerHTML = '<a href="'+d.short_url+'" target="_blank">'+d.short_url+'</a>';
    res.style.display = 'block';
    if (navigator.clipboard) {
      navigator.clipboard.writeText(d.short_url).then(() => {
        res.innerHTML += '<div class="copied">Copied to clipboard</div>';
      });
    }
  } catch (err) {
    res.innerHTML = '<span class="error">'+err.message+'</span>';
    res.style.display = 'block';
  }
};
</script>
</body>
</html>`

func main() {
	s := newStore()

	http.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, page)
	})

	http.HandleFunc("POST /shorten", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
			return
		}
		if _, err := url.ParseRequestURI(req.URL); err != nil || req.URL == "" {
			http.Error(w, `{"error":"invalid URL"}`, http.StatusBadRequest)
			return
		}

		var code string
		for {
			var err error
			code, err = generateCode()
			if err != nil {
				http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
				return
			}
			if !s.exists(code) {
				break
			}
		}
		s.save(code, req.URL)

		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"short_url": fmt.Sprintf("%s://%s/%s", scheme, r.Host, code),
		})
	})

	http.HandleFunc("GET /{code}", func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("code")
		rawURL, ok := s.lookup(code)
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, rawURL, http.StatusMovedPermanently)
	})

	fmt.Println("URL shortener running on http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
