package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/config"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
	"github.com/Fabverse0/viastra/backend/internal/platform/token"
	"github.com/Fabverse0/viastra/backend/internal/platform/webpush"
)

// docs/adr/0019-dokumentasi-api.md describes these tests and how to add an endpoint.

const (
	docsFile    = "../../../docs/api/openapi.yaml"
	docsSchemas = "#/components/schemas/"
	docsCookie  = "viastra_session="
	docsClient  = "X-Client-Id"
)

var docsJobsToken = strings.Repeat("a", 32)

var docsEmails = []string{"first@example.com", "second@example.com", "third@example.com"}

// docsHeaders are the headers that any answer can have. The start of the file explains the
// first two, and the others go without saying.
var docsHeaders = []string{"X-Request-Id", "Cache-Control", "Content-Type", "X-Content-Type-Options"}

// docsNotCovered lists what the file documents but the contract test cannot reach.
var docsNotCovered = map[string]string{
	"POST /api/integrations/obsidian/sync 409":                            "needs two requests at once",
	"POST /api/integrations/obsidian/sync 409 sync_in_progress":           "needs two requests at once",
	"POST /api/integrations/obsidian/sync 409.error value":                "needs two requests at once",
	"GET /api/auth/google/callback 303 Location /":                        "needs a real Google sign-in",
	"GET /api/auth/google/callback 303 Location /login?error=not_allowed": "needs a real Google sign-in",
	"POST /api/import 503 import_timeout":                                 "needs an import of five minutes; internal/dataimport tests it",
	"POST /api/import/notion 503 import_timeout":                          "needs an import of five minutes; internal/notionimport tests it",
	"POST /api/inbox/{id}/process 422 invalid_target":                     "no input reaches it while every target accepts what the inbox accepts",
}

func docsLoad(t *testing.T) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile(docsFile)
	if err != nil {
		t.Fatalf("read %s: %v", docsFile, err)
	}
	return doc
}

// docsRouter has every setting, because a route may exist only with one of them.
func docsRouter(stopping context.Context, t *testing.T, pool *pgxpool.Pool) chi.Router {
	t.Helper()
	return docsRouterWith(stopping, t, pool, docsConfig(t))
}

func docsConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := config.Config{
		Env: "development", LogLevel: slog.LevelError, HTTPAddr: "unused", DatabaseURL: "unused",
		BaseURL: "http://localhost:5173", GoogleClientID: "unused", GoogleClientSecret: docsClientSecret,
		AllowedEmails: docsEmails, IntegrationKeys: docsKeys(t), JobsToken: secret.New(docsJobsToken),
		PushKey: docsPushKey(t), PushSubject: "https://viastra.example",
		MCPTrustedProxies: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")},
		Version:           "unused",
	}
	for field, value := range reflect.ValueOf(cfg).Fields() {
		if value.IsZero() {
			t.Errorf("give config.Config.%s a value in docsRouter: a route that needs it would be missed", field.Name)
		}
	}
	return cfg
}

func docsRouterWith(stopping context.Context, t *testing.T, pool *pgxpool.Pool, cfg config.Config) chi.Router {
	t.Helper()
	router, err := newRouter(stopping, cfg, slog.New(slog.DiscardHandler), pool, docsPushServices{})
	if err != nil {
		t.Fatal(err)
	}
	return router
}

func docsKeys(t *testing.T) *secret.Keyring {
	t.Helper()
	keys, err := secret.ParseKeys(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func docsPushKey(t *testing.T) *webpush.Key {
	t.Helper()
	random := make([]byte, 32)
	_, _ = rand.Read(random)
	key, err := webpush.ParseKey(base64.StdEncoding.EncodeToString(random))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// docsPushServices answers in place of the real push services. The last part of the
// endpoint is the status.
type docsPushServices struct{}

func (docsPushServices) RoundTrip(r *http.Request) (*http.Response, error) {
	if answer := docsConnectedServices(r); answer != nil {
		return answer, nil
	}
	status, err := strconv.Atoi(path.Base(r.URL.Path))
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: http.NoBody}, err
}

// docsUnusedPool never connects, because a pool only does so for its first query.
func docsUnusedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), "postgres://unused.invalid/unused")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func docsOperations(doc *openapi3.T) map[string]*openapi3.Operation {
	all := make(map[string]*openapi3.Operation)
	for path, item := range doc.Paths.Map() {
		for method, operation := range item.Operations() {
			all[method+" "+path] = operation
		}
	}
	return all
}

func TestDocsFileIsValid(t *testing.T) {
	doc := docsLoad(t)
	if err := doc.Validate(t.Context(), openapi3.EnableExamplesValidation()); err != nil {
		t.Fatalf("%s is not valid OpenAPI: %v", docsFile, err)
	}
	ids := make(map[string]string)
	for name, operation := range docsOperations(doc) {
		if other, taken := ids[operation.OperationID]; taken || operation.OperationID == "" || operation.Summary == "" {
			t.Errorf("%s needs a summary and an operationId of its own (%q, also %q)", name, operation.OperationID, other)
		}
		ids[operation.OperationID] = name
		signedInWrite := !strings.HasPrefix(name, "GET ") && operation.Security == nil
		if named := operation.Parameters.GetByInAndName("header", docsClient) != nil; named != signedInWrite {
			t.Errorf("%s has the parameter ClientId: %v, want %v, because only the writes of a signed-in user are announced", name, named, signedInWrite)
		}
	}
}

func TestDocsListEveryRoute(t *testing.T) {
	pool := docsUnusedPool(t)
	operations := docsOperations(docsLoad(t))
	routes := make(map[string]bool)
	err := chi.Walk(docsRouter(t.Context(), t, pool), func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes[method+" "+path] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range slices.Sorted(maps.Keys(routes)) {
		if operations[route] == nil {
			t.Errorf("the server has %s, but docs/api/openapi.yaml does not: describe it there under paths", route)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(operations)) {
		if !routes[name] {
			t.Errorf("docs/api/openapi.yaml has %s, but the server does not: remove it there or register the route", name)
		}
	}
}

// docsCoverage compares what the file documents with what the server was seen doing.
// Both sides are sets of notes such as "POST /api/tasks 422 invalid_title" and
// "Task.dueDate null".
type docsCoverage struct {
	documented, seen map[string]bool
}

func docsNote(parts ...string) string { return strings.Join(parts, " ") }

// walk notes every property that a schema documents. A property has to be seen with a
// value, as null if it is nullable, and left out if it is optional. inAllOf is true for a
// part of a schema that closes the whole.
func (c docsCoverage) walk(t *testing.T, ref *openapi3.SchemaRef, name string, inAllOf bool) {
	t.Helper()
	schema := ref.Value
	if component, ok := strings.CutPrefix(ref.Ref, docsSchemas); ok {
		name = component
	}
	if schema.Type.Includes("object") && !inAllOf && !docsClosed(schema) {
		t.Errorf("docs/api/openapi.yaml: %s must have additionalProperties: false, or unevaluatedProperties: false next to allOf", name)
	}
	if ref.Ref != "" {
		if c.documented[name] {
			return
		}
		c.documented[name], c.seen[name] = true, true
	}
	for _, part := range schema.AllOf {
		c.walk(t, part, name, true)
	}
	for _, part := range schema.OneOf {
		c.walk(t, part, name, false)
	}
	if schema.Items != nil {
		c.walk(t, schema.Items, name+"[]", false)
	}
	for key, property := range schema.Properties {
		field := name + "." + key
		c.documented[docsNote(field, "value")] = true
		if docsNullable(property.Value) {
			c.documented[docsNote(field, "null")] = true
		}
		if !docsRequired(schema, key) {
			c.documented[docsNote(field, "absent")] = true
		}
		c.walk(t, property, field, false)
	}
}

// see is walk for a value that the server sent or accepted.
func (c docsCoverage) see(ref *openapi3.SchemaRef, name string, value any) {
	schema := ref.Value
	if component, ok := strings.CutPrefix(ref.Ref, docsSchemas); ok {
		name = component
	}
	for _, part := range schema.AllOf {
		c.see(part, name, value)
	}
	for _, part := range schema.OneOf {
		if part.Value.VisitJSON(value, openapi3.EnableJSONSchema2020()) == nil {
			c.see(part, name, value)
		}
	}
	switch value := value.(type) {
	case []any:
		for _, item := range value {
			if schema.Items != nil {
				c.see(schema.Items, name+"[]", item)
			}
		}
	case map[string]any:
		for key, property := range schema.Properties {
			field := name + "." + key
			got, present := value[key]
			switch {
			case !present:
				c.seen[docsNote(field, "absent")] = true
			case got == nil:
				c.seen[docsNote(field, "null")] = true
			default:
				c.seen[docsNote(field, "value")] = true
				c.see(property, field, got)
			}
		}
	}
}

func docsClosed(schema *openapi3.Schema) bool {
	isFalse := func(allowed openapi3.BoolSchema) bool { return allowed.Has != nil && !*allowed.Has }
	freeForm := len(schema.Properties) == 0 && schema.AdditionalProperties.Has != nil
	return freeForm || isFalse(schema.AdditionalProperties) || isFalse(schema.UnevaluatedProperties) ||
		slices.ContainsFunc(schema.AllOf, func(part *openapi3.SchemaRef) bool { return docsClosed(part.Value) })
}

func docsNullable(schema *openapi3.Schema) bool {
	nullable := func(part *openapi3.SchemaRef) bool { return docsNullable(part.Value) }
	return schema.Type.Includes("null") || slices.ContainsFunc(schema.AllOf, nullable) || slices.ContainsFunc(schema.OneOf, nullable)
}

func docsRequired(schema *openapi3.Schema, key string) bool {
	return slices.Contains(schema.Required, key) ||
		slices.ContainsFunc(schema.AllOf, func(part *openapi3.SchemaRef) bool { return docsRequired(part.Value, key) })
}

// docsErrorCodes returns the codes in an error response, or nothing for another schema.
func docsErrorCodes(schema *openapi3.Schema) []string {
	var codes []string
	if property := schema.Properties["error"]; property != nil {
		for _, code := range property.Value.Enum {
			codes = append(codes, code.(string))
		}
	}
	for _, part := range schema.OneOf {
		codes = append(codes, docsErrorCodes(part.Value)...)
	}
	return codes
}

// docsExpect notes everything that the file documents.
func docsExpect(t *testing.T, doc *openapi3.T) docsCoverage {
	t.Helper()
	c := docsCoverage{documented: make(map[string]bool), seen: make(map[string]bool)}
	for name, operation := range docsOperations(doc) {
		for _, parameter := range operation.Parameters {
			c.documented[docsNote(name, parameter.Value.In, parameter.Value.Name)] = true
		}
		if operation.RequestBody != nil {
			if media := operation.RequestBody.Value.Content["application/json"]; media != nil && media.Schema != nil {
				c.walk(t, media.Schema, docsNote(name, "body"), false)
			}
		}
		for status, response := range operation.Responses.Map() {
			c.documented[docsNote(name, status)] = true
			for header, ref := range response.Value.Headers {
				for _, value := range ref.Value.Schema.Value.Enum {
					c.documented[docsNote(name, status, header, value.(string))] = true
				}
			}
			media := response.Value.Content["application/json"]
			if media == nil {
				continue
			}
			c.walk(t, media.Schema, docsNote(name, status), false)
			codes := docsErrorCodes(media.Schema.Value)
			for _, code := range codes {
				c.documented[docsNote(name, status, code)] = true
			}
			if len(codes) == 0 && docsRequired(media.Schema.Value, "error") {
				t.Errorf("docs/api/openapi.yaml: %s %s must list its error codes in an enum", name, status)
			}
		}
	}
	for name := range doc.Components.Schemas {
		if !c.documented[name] {
			t.Errorf("docs/api/openapi.yaml: no operation uses the schema %s", name)
		}
	}
	return c
}

// report fails for everything documented that the server was never seen doing.
func (c docsCoverage) report(t *testing.T) {
	t.Helper()
	for _, note := range slices.Sorted(maps.Keys(c.documented)) {
		if reason, skipped := docsNotCovered[note]; skipped && c.seen[note] {
			t.Errorf("%q was seen, so take it out of docsNotCovered (%s)", note, reason)
		} else if !skipped && !c.seen[note] {
			t.Errorf("docs/api/openapi.yaml documents %q, but the contract test never saw it: correct the file, or add a request to openapi_contract_test.go", note)
		}
	}
	for note := range docsNotCovered {
		if !c.documented[note] {
			t.Errorf("docsNotCovered has %q, which docs/api/openapi.yaml does not document", note)
		}
	}
}

// docsApp sends requests to the real router and checks every answer against the file.
type docsApp struct {
	router   chi.Router
	doc      *openapi3.T
	coverage docsCoverage
}

// A docsCall is one request. Nobody is signed in without a session.
type docsCall struct {
	method, path, body string
	session            string
	header             http.Header
	upload             io.Reader // Replaces body with a file.
	stream             bool      // Leaves after the first event.
}

// A docsListener reads a stream and calls heard for every event.
type docsListener struct {
	*httptest.ResponseRecorder
	heard func()
}

func (l docsListener) Flush() { l.ResponseRecorder.Flush(); l.heard() }

func (docsListener) SetWriteDeadline(time.Time) error { return nil }

func (a *docsApp) send(t *testing.T, call docsCall) *httptest.ResponseRecorder {
	t.Helper()
	newRequest := func(body io.Reader) *http.Request {
		r := httptest.NewRequestWithContext(t.Context(), call.method, call.path, body)
		if call.body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		maps.Copy(r.Header, call.header)
		if call.session != "" {
			r.Header.Set("Cookie", docsCookie+call.session)
			if call.method != http.MethodGet {
				r.Header.Set(docsClient, "0123456789abcdef")
			}
		}
		return r
	}
	recorder := httptest.NewRecorder()
	if call.stream {
		r := newRequest(nil)
		ctx, leave := context.WithCancel(r.Context())
		defer leave()
		a.router.ServeHTTP(docsListener{recorder, leave}, r.WithContext(ctx))
		a.check(t, call, r, recorder)
		return recorder
	}
	if call.upload != nil {
		a.router.ServeHTTP(recorder, newRequest(call.upload))
		// The file documents no schema for an upload, only that there must be one.
		a.check(t, call, newRequest(strings.NewReader("a file")), recorder)
		return recorder
	}
	a.router.ServeHTTP(recorder, newRequest(strings.NewReader(call.body)))
	a.check(t, call, newRequest(strings.NewReader(call.body)), recorder)
	return recorder
}

// check validates one exchange and notes what it showed. A refused request may be
// invalid on purpose, so requests are only checked when the server accepted them.
func (a *docsApp) check(t *testing.T, call docsCall, r *http.Request, got *httptest.ResponseRecorder) {
	t.Helper()
	match := chi.NewRouteContext()
	if !a.router.Match(match, r.Method, r.URL.Path) {
		t.Fatalf("no route for %s %s", r.Method, r.URL.Path)
	}
	name := docsNote(r.Method, match.RoutePattern())
	item := a.doc.Paths.Value(match.RoutePattern())
	if item == nil || item.GetOperation(r.Method) == nil {
		t.Fatalf("docs/api/openapi.yaml does not have %s", name)
	}
	operation := item.GetOperation(r.Method)
	params := make(map[string]string)
	for i, key := range match.URLParams.Keys {
		params[key] = match.URLParams.Values[i]
	}
	input := &openapi3filter.RequestValidationInput{
		Request: r, PathParams: params,
		Route: &routers.Route{Spec: a.doc, Path: match.RoutePattern(), PathItem: item, Method: r.Method, Operation: operation},
		Options: &openapi3filter.Options{
			IncludeResponseStatus: true, RejectWhenRequestBodyNotSpecified: true, SkipSettingDefaults: true,
			AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
		},
	}
	sent := got.Body.Bytes()
	if got.Code < 400 {
		if err := openapi3filter.ValidateRequest(t.Context(), input); err != nil {
			t.Errorf("the server accepted %s %s with %q, but docs/api/openapi.yaml does not allow it: %v", r.Method, call.path, call.body, err)
		}
		if r.Header.Get(docsClient) != "" {
			a.coverage.seen[docsNote(name, "header", docsClient)] = true
		}
		for key := range r.URL.Query() {
			a.coverage.seen[docsNote(name, "query", key)] = true
			if operation.Parameters.GetByInAndName("query", key) == nil {
				t.Errorf("docs/api/openapi.yaml: %s has no query parameter %q", name, key)
			}
		}
		if operation.RequestBody != nil && call.body != "" {
			if media := operation.RequestBody.Value.Content["application/json"]; media != nil && media.Schema != nil {
				a.coverage.see(media.Schema, docsNote(name, "body"), docsDecode(t, []byte(call.body)))
			}
		}
	}
	output := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: input, Status: got.Code, Header: got.Header(), Options: input.Options,
	}
	if err := openapi3filter.ValidateResponse(t.Context(), output.SetBodyBytes(sent)); err != nil {
		t.Errorf("%s answered %d, which docs/api/openapi.yaml does not describe: %v\n%s", name, got.Code, err, docsShorten(sent))
		return
	}
	code := strconv.Itoa(got.Code)
	response := operation.Responses.Status(got.Code).Value
	a.coverage.seen[docsNote(name, code)] = true
	for header := range response.Headers {
		a.coverage.seen[docsNote(name, code, header, got.Header().Get(header))] = true
	}
	for header := range got.Header() {
		known := slices.AppendSeq(slices.Clone(docsHeaders), maps.Keys(response.Headers))
		if !slices.ContainsFunc(known, func(name string) bool { return strings.EqualFold(name, header) }) {
			t.Errorf("%s %s sent the header %s, which docs/api/openapi.yaml does not have: describe it there under headers", name, code, header)
		}
	}
	if len(response.Content) == 0 && len(sent) != 0 && got.Code != http.StatusSeeOther {
		t.Errorf("docs/api/openapi.yaml: %s %s has no content, but the server sent %s", name, code, docsShorten(sent))
	}
	// An answer that can also be plain text has no fields then.
	mediaType, err := docsResponseMediaType(response.Content, got.Header().Get("Content-Type"))
	if err != nil {
		t.Errorf("%s %s: %v", name, code, err)
		return
	}
	if mediaType == "application/json" {
		media := response.Content[mediaType]
		value := docsDecode(t, sent)
		a.coverage.see(media.Schema, docsNote(name, code), value)
		if object, ok := value.(map[string]any); ok && object["error"] != nil {
			a.coverage.seen[docsNote(name, code, object["error"].(string))] = true
		}
	}
}

func docsResponseMediaType(content openapi3.Content, header string) (string, error) {
	if len(content) == 0 {
		return "", nil
	}
	mediaType, _, _ := strings.Cut(header, ";")
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if content[mediaType] == nil {
		return "", fmt.Errorf("undocumented response Content-Type %q", header)
	}
	return mediaType, nil
}

func TestDocsResponseMediaType(t *testing.T) {
	jsonOnly := openapi3.Content{"application/json": {}}
	for _, header := range []string{"text/plain", "application/jsonp", ""} {
		if _, err := docsResponseMediaType(jsonOnly, header); err == nil {
			t.Errorf("JSON response accepted Content-Type %q", header)
		}
	}
	if got, err := docsResponseMediaType(jsonOnly, "application/json; charset=utf-8"); err != nil || got != "application/json" {
		t.Errorf("valid JSON media type = %q, %v", got, err)
	}
	either := openapi3.Content{"application/json": {}, "text/plain": {}}
	if got, err := docsResponseMediaType(either, "text/plain; charset=utf-8"); err != nil || got != "text/plain" {
		t.Errorf("documented plain text = %q, %v", got, err)
	}
}

func docsShorten(body []byte) []byte { return body[:min(len(body), 600)] }

func docsDecode(t *testing.T, body []byte) any {
	t.Helper()
	var value any
	if err := json.NewDecoder(bytes.NewReader(body)).Decode(&value); err != nil {
		t.Fatalf("decode %s: %v", docsShorten(body), err)
	}
	return value
}

// docsPath fills the parameters of a documented path.
func docsPath(path string, value func(parameter string) string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if strings.HasPrefix(part, "{") {
			parts[i] = url.PathEscape(value(strings.Trim(part, "{}")))
		}
	}
	return strings.Join(parts, "/")
}

// docsClientSecret also signs the sessions, as in the real server.
const docsClientSecret = "unused"

// docsSignIn returns the session and the ID of a new user.
func docsSignIn(t *testing.T, pool *pgxpool.Pool, email string) (session string, id pgtype.UUID) {
	t.Helper()
	service := auth.NewService(pool, docsEmails)
	service.UseTokens(token.NewIssuer(docsClientSecret))
	session, err := service.SignIn(t.Context(), auth.Identity{GoogleID: email, Email: email, Name: "Sample User"})
	if err != nil {
		t.Fatal(err)
	}
	user, _, err := service.Authenticate(t.Context(), session)
	if err != nil {
		t.Fatal(err)
	}
	return session, user.ID
}
