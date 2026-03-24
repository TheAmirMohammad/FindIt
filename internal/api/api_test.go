package api

import (
	"os"
	"regexp"

	"encoding/json"
	"github.com/gin-gonic/gin"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/search"
)

func srv() http.Handler {
	e, st, sg := search.Demo(catalog.Generate(400, 3))
	return (&Server{Eng: e, St: st, Sig: sg, Log: slog.New(slog.DiscardHandler)}).Router()
}

func do(h http.Handler, method, url, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, url, strings.NewReader(body)))
	return w
}

func TestEndpoints(t *testing.T) {
	h := srv()
	if w := do(h, "GET", "/healthz", ""); w.Code != 200 {
		t.Fatal(w.Body)
	}
	w := do(h, "GET", "/search?q=red+jaket&limit=3&filters=available%3Dtrue", "")
	var p search.Page
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &p) != nil || len(p.Results) == 0 {
		t.Fatal(w.Code, w.Body)
	}
	if w := do(h, "GET", "/search?cursor="+p.NextCursor, ""); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if w := do(h, "GET", "/search?cursor=zz.0", ""); w.Code != 410 {
		t.Fatalf("want 410 got %d", w.Code)
	}
	for _, bad := range []string{"/search", "/search?q=x&filters=bogus=1", "/search?q=x&strategy=nope"} {
		if w := do(h, "GET", bad, ""); w.Code != 400 {
			t.Fatalf("%s: %d", bad, w.Code)
		}
	}
	w = do(h, "GET", "/debug/explain?q=sofa", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"why"`) || !strings.Contains(w.Body.String(), "keyword_rrf") {
		t.Fatal(w.Body)
	}
	id := p.Results[0].Item.ID
	if w := do(h, "POST", "/events", `{"user":"u1","session":"s1","item":"`+id+`","type":"click"}`); w.Code != 202 {
		t.Fatal(w.Body)
	}
	if w := do(h, "POST", "/events", `{"user":"u1","item":"nope","type":"click"}`); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := do(h, "POST", "/events", `{"user":"u1","item":"x","type":"zzz"}`); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := do(h, "GET", "/items/"+id+"/similar", ""); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if w := do(h, "GET", "/items/none/similar", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := do(h, "GET", "/recommendations/u1", ""); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if w := do(h, "GET", "/metrics", ""); !strings.Contains(w.Body.String(), "findit_http_requests_total") {
		t.Fatal("metrics missing")
	}
}

func TestOpenAPIDocumentsEveryRoute(t *testing.T) {
	b, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range srv().(*gin.Engine).Routes() {
		p := regexp.MustCompile(`:(\w+)`).ReplaceAllString(r.Path, "{$1}")
		if !strings.Contains(string(b), "  "+p+":") {
			t.Errorf("route %s %s missing from api/openapi.yaml", r.Method, p)
		}
	}
}
