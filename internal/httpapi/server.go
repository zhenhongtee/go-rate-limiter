package httpapi

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"time"

	"rate-limiter/internal/limiter"
)

type Server struct {
	limiter *limiter.Service
}

func NewServer(l *limiter.Service) *Server {
	return &Server{limiter: l}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.home)
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("POST /check", s.check)
	mux.HandleFunc("GET /check", s.checkFromQuery)
	mux.HandleFunc("GET /limited", s.limited)
	return mux
}

type checkRequest struct {
	Key       string            `json:"key"`
	Algorithm limiter.Algorithm `json:"algorithm"`
	Limit     int               `json:"limit"`
	WindowMS  int64             `json:"window_ms"`
	Burst     int               `json:"burst"`
}

type checkResponse struct {
	Allowed      bool              `json:"allowed"`
	Remaining    int               `json:"remaining"`
	RetryAfterMS int64             `json:"retry_after_ms"`
	ResetAt      time.Time         `json:"reset_at"`
	Algorithm    limiter.Algorithm `json:"algorithm"`
	Limit        int               `json:"limit"`
}

func (s *Server) home(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = homeTemplate.Execute(w, nil)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	var req checkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.Key == "" {
		writeError(w, http.StatusBadRequest, "key is required")
		return
	}

	decision, err := s.limiter.Allow(req.Key, limiter.Rule{
		Algorithm: req.Algorithm,
		Limit:     req.Limit,
		Window:    time.Duration(req.WindowMS) * time.Millisecond,
		Burst:     req.Burst,
	}, time.Now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeDecisionHeaders(w, decision)
	writeJSON(w, http.StatusOK, toResponse(decision))
}

func (s *Server) checkFromQuery(w http.ResponseWriter, r *http.Request) {
	rule, err := ruleFromQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	key := r.URL.Query().Get("key")
	if key == "" {
		key = "browser-demo"
	}

	decision, err := s.limiter.Allow(key, rule, time.Now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeDecisionHeaders(w, decision)
	writeJSON(w, http.StatusOK, toResponse(decision))
}

func (s *Server) limited(w http.ResponseWriter, r *http.Request) {
	rule, err := ruleFromQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	key := r.URL.Query().Get("key")
	if key == "" {
		key = r.RemoteAddr
	}

	decision, err := s.limiter.Allow(key, rule, time.Now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeDecisionHeaders(w, decision)

	if !decision.Allowed {
		writeJSON(w, http.StatusTooManyRequests, toResponse(decision))
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"message":  "request allowed",
		"decision": toResponse(decision),
	})
}

func ruleFromQuery(r *http.Request) (limiter.Rule, error) {
	q := r.URL.Query()
	algorithm := limiter.Algorithm(q.Get("algorithm"))
	if algorithm == "" {
		algorithm = limiter.FixedWindow
	}

	limit, err := intQuery(q.Get("limit"), 5)
	if err != nil {
		return limiter.Rule{}, fmt.Errorf("invalid limit")
	}
	windowMS, err := intQuery(q.Get("window_ms"), 10_000)
	if err != nil {
		return limiter.Rule{}, fmt.Errorf("invalid window_ms")
	}
	burst, err := intQuery(q.Get("burst"), limit)
	if err != nil {
		return limiter.Rule{}, fmt.Errorf("invalid burst")
	}

	return limiter.Rule{
		Algorithm: algorithm,
		Limit:     limit,
		Window:    time.Duration(windowMS) * time.Millisecond,
		Burst:     burst,
	}, nil
}

func intQuery(value string, fallback int) (int, error) {
	if value == "" {
		return fallback, nil
	}
	return strconv.Atoi(value)
}

func toResponse(decision limiter.Decision) checkResponse {
	return checkResponse{
		Allowed:      decision.Allowed,
		Remaining:    decision.Remaining,
		RetryAfterMS: decision.RetryAfter.Milliseconds(),
		ResetAt:      decision.ResetAt,
		Algorithm:    decision.Algorithm,
		Limit:        decision.Limit,
	}
}

func writeDecisionHeaders(w http.ResponseWriter, decision limiter.Decision) {
	w.Header().Set("X-RateLimit-Limit", strconv.Itoa(decision.Limit))
	w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(decision.Remaining))
	if !decision.Allowed {
		w.Header().Set("Retry-After", strconv.Itoa(int(decision.RetryAfter.Seconds()+0.999)))
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

var homeTemplate = template.Must(template.New("home").Parse(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Rate Limiter Demo</title>
  <style>
    :root {
      color-scheme: light dark;
      font-family: ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
      line-height: 1.5;
    }
    body {
      margin: 0;
      background: #f5f7fa;
      color: #19202a;
    }
    main {
      max-width: 1080px;
      margin: 0 auto;
      padding: 36px 20px;
    }
    h1 {
      margin: 0 0 8px;
      font-size: 2.5rem;
      line-height: 1;
    }
    .top {
      display: flex;
      align-items: end;
      justify-content: space-between;
      gap: 16px;
      margin-bottom: 24px;
    }
    .health {
      border: 1px solid #cfd6df;
      border-radius: 999px;
      padding: 6px 12px;
      background: #fff;
      color: #3e4a58;
      font-size: .92rem;
    }
    .grid {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(235px, 1fr));
      gap: 14px;
    }
    .card {
      border: 1px solid #d7dce2;
      border-radius: 8px;
      background: #fff;
      padding: 16px;
    }
    .card h2 {
      margin: 0 0 10px;
      font-size: 1.05rem;
    }
    .meta {
      display: flex;
      flex-wrap: wrap;
      gap: 6px;
      min-height: 28px;
    }
    .pill {
      border-radius: 999px;
      background: #edf1f5;
      color: #405060;
      padding: 3px 8px;
      font-size: .82rem;
    }
    button {
      width: 100%;
      margin-top: 14px;
      border: 0;
      border-radius: 8px;
      background: #1868c9;
      color: white;
      cursor: pointer;
      font: inherit;
      font-weight: 700;
      padding: 10px 12px;
    }
    button:hover {
      background: #1457a8;
    }
    .result {
      margin-top: 12px;
      min-height: 50px;
      border-radius: 8px;
      background: #f3f6f9;
      padding: 10px;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: .86rem;
      overflow-wrap: anywhere;
    }
    .allowed {
      color: #0f6b3f;
    }
    .denied {
      color: #a33420;
    }
    .panel {
      margin-top: 18px;
      border: 1px solid #d7dce2;
      border-radius: 8px;
      background: #fff;
      padding: 16px;
    }
    .panel h2 {
      margin: 0 0 10px;
      font-size: 1rem;
    }
    pre {
      margin: 0;
      min-height: 140px;
      white-space: pre-wrap;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: .86rem;
    }
    a.inline {
      color: #1457a8;
      text-decoration: none;
    }
    @media (prefers-color-scheme: dark) {
      body { background: #11151b; color: #edf2f7; }
      .card, .panel, .health { background: #19212b; border-color: #303b48; }
      .result { background: #121820; }
      .pill { background: #293342; color: #c6d0dc; }
      a.inline { color: #8ab9ff; }
      .allowed { color: #60d394; }
      .denied { color: #ff9b86; }
    }
  </style>
</head>
<body>
  <main>
    <div class="top">
      <h1>Rate Limiter Demo</h1>
      <div class="health">Service ready</div>
    </div>
    <section class="grid">
      <article class="card" data-algorithm="fixed_window">
        <h2>Fixed Window</h2>
        <div class="meta"><span class="pill">limit 3</span><span class="pill">10s</span></div>
        <button type="button">Send request</button>
        <div class="result">No requests yet</div>
      </article>
      <article class="card" data-algorithm="sliding_window">
        <h2>Sliding Window</h2>
        <div class="meta"><span class="pill">limit 3</span><span class="pill">10s</span></div>
        <button type="button">Send request</button>
        <div class="result">No requests yet</div>
      </article>
      <article class="card" data-algorithm="token_bucket">
        <h2>Token Bucket</h2>
        <div class="meta"><span class="pill">limit 3</span><span class="pill">burst 3</span><span class="pill">10s</span></div>
        <button type="button">Send request</button>
        <div class="result">No requests yet</div>
      </article>
      <article class="card" data-algorithm="leaky_bucket">
        <h2>Leaky Bucket</h2>
        <div class="meta"><span class="pill">limit 3</span><span class="pill">burst 3</span><span class="pill">10s</span></div>
        <button type="button">Send request</button>
        <div class="result">No requests yet</div>
      </article>
    </section>
    <section class="panel">
      <h2>Recent Decisions</h2>
      <pre id="history">Click any algorithm button a few times.</pre>
      <p><a class="inline" href="/check?key=browser-check&algorithm=token_bucket&limit=5&window_ms=1000&burst=5">Open raw JSON check</a></p>
    </section>
  </main>
  <script>
    const historyBox = document.querySelector('#history');
    const rows = [];

    document.querySelectorAll('.card').forEach((card) => {
      const button = card.querySelector('button');
      const result = card.querySelector('.result');
      const algorithm = card.dataset.algorithm;
      let count = 0;

      button.addEventListener('click', async () => {
        count += 1;
        const params = new URLSearchParams({
          key: 'browser-' + algorithm,
          algorithm,
          limit: '3',
          window_ms: '10000',
          burst: '3'
        });
        const response = await fetch('/limited?' + params.toString());
        const body = await response.json();
        const decision = body.decision || body;
        const label = decision.allowed ? 'ALLOW' : 'DENY';
        const retry = decision.retry_after_ms > 0 ? ', retry ' + decision.retry_after_ms + 'ms' : '';
        result.className = 'result ' + (decision.allowed ? 'allowed' : 'denied');
        result.textContent = label + ' remaining=' + decision.remaining + retry;

        rows.unshift(new Date().toLocaleTimeString() + ' ' + algorithm + ' #' + count + ' -> ' + response.status + ' ' + label + ' remaining=' + decision.remaining);
        historyBox.textContent = rows.slice(0, 10).join('\n');
      });
    });
  </script>
</body>
</html>`))
