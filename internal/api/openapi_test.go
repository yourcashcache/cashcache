package api

import (
	"bufio"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/auth"
	"cashcache/internal/store/sqlite"
)

type openAPIOp struct {
	Method string
	Path   string
}

var pendingMobileAuthRoutes = map[openAPIOp]bool{
	{Method: "GET", Path: "/api/v1/meta"}:                    true,
	{Method: "POST", Path: "/api/v1/auth/device/login"}:      true,
	{Method: "POST", Path: "/api/v1/auth/device/logout"}:     true,
	{Method: "GET", Path: "/api/v1/auth/devices"}:            true,
	{Method: "DELETE", Path: "/api/v1/auth/devices/{id}"}:    true,
}

func parseOpenAPIPaths(t *testing.T, specPath string) (version string, ops []openAPIOp, rawContent string) {
	t.Helper()
	b, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("read %s: %v", specPath, err)
	}
	rawContent = string(b)

	validMethods := map[string]bool{
		"get": true, "post": true, "put": true, "patch": true, "delete": true, "head": true, "options": true,
	}

	inPaths := false
	pathsIndent := -1
	pathKeyIndent := -1
	methodKeyIndent := -1
	currentPath := ""

	scanner := bufio.NewScanner(strings.NewReader(rawContent))
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.ContainsRune(line[:len(line)-len(strings.TrimLeft(line, " \t"))], '\t') {
			t.Fatalf("tab indentation found in %s on line: %q", specPath, line)
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))

		if indent == 0 && strings.HasPrefix(trimmed, "openapi:") {
			version = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "openapi:")), `"'`)
			continue
		}

		if indent == 0 && trimmed == "paths:" {
			inPaths = true
			pathsIndent = indent
			pathKeyIndent = -1
			methodKeyIndent = -1
			currentPath = ""
			continue
		}

		if inPaths && indent <= pathsIndent {
			inPaths = false
			continue
		}
		if !inPaths {
			continue
		}

		if strings.HasPrefix(trimmed, "/") && strings.HasSuffix(trimmed, ":") {
			if pathKeyIndent == -1 {
				pathKeyIndent = indent
			}
			if indent == pathKeyIndent {
				currentPath = strings.TrimSpace(strings.TrimSuffix(trimmed, ":"))
				methodKeyIndent = -1
				continue
			}
		}

		if currentPath != "" && strings.HasSuffix(trimmed, ":") {
			key := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(trimmed, ":")))
			if validMethods[key] {
				if methodKeyIndent == -1 && indent > pathKeyIndent {
					methodKeyIndent = indent
				}
				if indent == methodKeyIndent {
					ops = append(ops, openAPIOp{
						Method: strings.ToUpper(key),
						Path:   currentPath,
					})
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan %s: %v", specPath, err)
	}
	return version, ops, rawContent
}

func TestOpenAPIContractMatchesRouter(t *testing.T) {
	specPath := filepath.Join("..", "..", "api", "openapi.yaml")
	version, ops, raw := parseOpenAPIPaths(t, specPath)

	if !strings.HasPrefix(version, "3.1.") {
		t.Fatalf("expected OpenAPI 3.1.x header, got %q", version)
	}
	if len(ops) == 0 {
		t.Fatalf("parsed zero operations from %s", specPath)
	}
	if !strings.Contains(raw, "https://cashcache.example.com") {
		t.Fatalf("api/openapi.yaml should use https://cashcache.example.com as the example server URL")
	}

	docSet := make(map[openAPIOp]bool, len(ops))
	for _, op := range ops {
		if docSet[op] {
			t.Errorf("duplicate OpenAPI operation: %s %s", op.Method, op.Path)
		}
		docSet[op] = true
	}

	// Ensure all 5 required mobile auth & meta endpoints are documented.
	for reqOp := range pendingMobileAuthRoutes {
		if !docSet[reqOp] {
			t.Errorf("missing required mobile auth/meta operation in openapi.yaml: %s %s", reqOp.Method, reqOp.Path)
		}
	}

	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "openapi.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	authSvc := auth.NewService(st, false, "")
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{DataDir: t.TempDir()})
	routes, ok := srv.Handler().(chi.Routes)
	if !ok {
		t.Fatalf("server handler does not implement chi.Routes")
	}

	routerSet := make(map[openAPIOp]bool)
	err = chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.HasPrefix(route, "/api/v1/") {
			return nil
		}
		clean := strings.TrimSuffix(route, "/")
		if clean == "" {
			clean = "/"
		}
		routerSet[openAPIOp{
			Method: strings.ToUpper(method),
			Path:   clean,
		}] = true
		return nil
	})
	if err != nil {
		t.Fatalf("chi.Walk: %v", err)
	}

	pendingCount := 0
	for reqOp := range pendingMobileAuthRoutes {
		if !routerSet[reqOp] {
			pendingCount++
		}
	}

	var missingFromRouter []openAPIOp
	for _, op := range ops {
		if routerSet[op] {
			continue
		}
		if pendingMobileAuthRoutes[op] {
			t.Logf("NOTE: pending mobile auth/meta route not yet registered in router: %s %s", op.Method, op.Path)
			continue
		}
		missingFromRouter = append(missingFromRouter, op)
	}
	sort.Slice(missingFromRouter, func(i, j int) bool {
		if missingFromRouter[i].Path != missingFromRouter[j].Path {
			return missingFromRouter[i].Path < missingFromRouter[j].Path
		}
		return missingFromRouter[i].Method < missingFromRouter[j].Method
	})
	for _, op := range missingFromRouter {
		t.Errorf("documented in openapi.yaml but missing from chi router: %s %s", op.Method, op.Path)
	}

	var undocumented []openAPIOp
	for op := range routerSet {
		if !docSet[op] {
			undocumented = append(undocumented, op)
		}
	}
	sort.Slice(undocumented, func(i, j int) bool {
		if undocumented[i].Path != undocumented[j].Path {
			return undocumented[i].Path < undocumented[j].Path
		}
		return undocumented[i].Method < undocumented[j].Method
	})
	for _, op := range undocumented {
		t.Errorf("registered in chi router but missing from openapi.yaml: %s %s", op.Method, op.Path)
	}

	t.Logf("OpenAPI %s verified: %d documented ops, %d live /api/v1 ops (%d pending mobile auth/meta)", version, len(ops), len(routerSet), pendingCount)
}
