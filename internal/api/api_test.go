package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/johnspence0212/NonLinear/internal/cursor"
	"github.com/johnspence0212/NonLinear/internal/store"
	"github.com/johnspence0212/NonLinear/internal/version"
)

func TestIssueLifecycle(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	mapIssue := postJSON(t, mux, "/api/issues", map[string]any{
		"title":  "Find the way to a local tracker",
		"labels": []string{"wayfinder:map"},
		"body":   "## Destination\n\nA tracker Cursor can drive.\n",
	})
	if mapIssue["identifier"] != "NL-1" {
		t.Fatalf("%v", mapIssue)
	}
	parentID := int(mapIssue["id"].(float64))

	a := postJSON(t, mux, "/api/issues", map[string]any{
		"title":    "What store?",
		"labels":   []string{"wayfinder:grilling"},
		"parentId": parentID,
	})
	b := postJSON(t, mux, "/api/issues", map[string]any{
		"title":    "How to expose MCP?",
		"labels":   []string{"wayfinder:grilling"},
		"parentId": parentID,
	})
	putJSON(t, mux, "/api/issues/"+itoa(b["id"])+"/blocked-by", map[string]any{
		"issueIds": []any{a["id"]},
	})

	front := getJSON(t, mux, "/api/frontier?parentId="+itoa(mapIssue["id"]))
	issues := front["issues"].([]any)
	if len(issues) != 1 {
		t.Fatalf("frontier: %v", front)
	}
	if issues[0].(map[string]any)["id"] != a["id"] {
		t.Fatalf("expected A, got %v", issues[0])
	}

	postJSON(t, mux, "/api/issues/"+itoa(a["id"])+"/resolve", map[string]any{
		"author": "cursor",
		"answer": "One JSON file, atomic rename.",
	})
	front = getJSON(t, mux, "/api/frontier?parentId="+itoa(mapIssue["id"]))
	issues = front["issues"].([]any)
	if len(issues) != 1 || issues[0].(map[string]any)["id"] != b["id"] {
		t.Fatalf("after resolve, expected B: %v", front)
	}

	health := getJSON(t, mux, "/api/health")
	if health["version"] != version.Version || health["ok"] != true {
		t.Fatalf("health: %v", health)
	}

	deleted := deleteJSON(t, mux, "/api/issues/"+itoa(mapIssue["id"]))
	ids, _ := deleted["deleted"].([]any)
	if len(ids) != 3 {
		t.Fatalf("cascade delete: %v", deleted)
	}

	wipe := postJSON(t, mux, "/api/wipe", map[string]any{"confirm": true})
	if wipe["deleted"] != float64(0) {
		t.Fatalf("wipe after delete: %v", wipe)
	}
	again := postJSON(t, mux, "/api/issues", map[string]any{"title": "Fresh"})
	if again["identifier"] != "NL-1" {
		t.Fatalf("%v", again)
	}
}

func TestUpdateComment(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	issue := postJSON(t, mux, "/api/issues", map[string]any{"title": "Ticket"})
	id := itoa(issue["id"])
	withComment := postJSON(t, mux, "/api/issues/"+id+"/comments", map[string]any{
		"author": "me",
		"body":   "first draft",
	})
	comments, _ := withComment["comments"].([]any)
	if len(comments) != 1 {
		t.Fatalf("comments: %v", withComment)
	}
	cid := comments[0].(map[string]any)["id"].(string)
	updated := patchJSON(t, mux, "/api/issues/"+id+"/comments/"+cid, map[string]any{
		"body": "now markdown **preview**",
	})
	got := updated["comments"].([]any)[0].(map[string]any)
	if got["body"] != "now markdown **preview**" {
		t.Fatalf("body: %v", got)
	}
}

func TestMapExportImport(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	mapIssue := postJSON(t, mux, "/api/issues", map[string]any{
		"title":  "Find the way",
		"labels": []string{"wayfinder:map"},
	})
	parentID := int(mapIssue["id"].(float64))
	a := postJSON(t, mux, "/api/issues", map[string]any{
		"title":    "What store?",
		"parentId": parentID,
	})
	b := postJSON(t, mux, "/api/issues", map[string]any{
		"title":    "How to expose MCP?",
		"parentId": parentID,
	})
	putJSON(t, mux, "/api/issues/"+itoa(b["id"])+"/blocked-by", map[string]any{
		"issueIds": []any{a["id"]},
	})

	exported := getJSON(t, mux, "/api/issues/"+itoa(mapIssue["id"])+"/export")
	if exported["kind"] != "nonlinear.map" {
		t.Fatalf("kind: %v", exported)
	}
	issues, _ := exported["issues"].([]any)
	if len(issues) != 3 {
		t.Fatalf("export issues: %v", exported)
	}

	ticket := postJSON(t, mux, "/api/issues", map[string]any{"title": "Not a map"})
	req := httptest.NewRequest(http.MethodGet, "/api/issues/"+itoa(ticket["id"])+"/export", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("export ticket: %d %s", rec.Code, rec.Body.String())
	}

	imported := postJSON(t, mux, "/api/import", exported)
	gotMap, _ := imported["map"].(map[string]any)
	if gotMap["id"] == mapIssue["id"] {
		t.Fatalf("imported map should be new: %v", imported)
	}
	if gotMap["title"] != "Find the way" {
		t.Fatalf("title: %v", gotMap)
	}
}

func TestWipeRequiresConfirm(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)
	req := httptest.NewRequest(http.MethodPost, "/api/wipe", bytes.NewReader([]byte(`{"confirm":false}`)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestCreateAndAddLabelHTTP(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	created := postJSON(t, mux, "/api/labels", map[string]any{"label": "#focus"})
	if created["label"] != "focus" || created["created"] != true {
		t.Fatalf("create: %v", created)
	}
	listed := getJSON(t, mux, "/api/labels")
	found := false
	for _, v := range listed["labels"].([]any) {
		if v == "focus" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("list: %v", listed)
	}

	issue := postJSON(t, mux, "/api/issues", map[string]any{"title": "Ticket"})
	tagged := postJSON(t, mux, "/api/issues/"+itoa(issue["id"])+"/labels", map[string]any{"label": "focus"})
	labels, _ := tagged["labels"].([]any)
	if len(labels) != 1 || labels[0] != "focus" {
		t.Fatalf("add: %v", tagged)
	}
}

func TestLinkedMapsHTTP(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	origin := postJSON(t, mux, "/api/issues", map[string]any{
		"title":  "Origin",
		"labels": []string{"wayfinder:map"},
	})
	spawned := postJSON(t, mux, "/api/issues", map[string]any{
		"title":       "Spawned",
		"linkedMapId": origin["id"],
	})
	linked, _ := spawned["linked"].([]any)
	if len(linked) != 1 {
		t.Fatalf("spawned linked: %v", spawned)
	}
	got := getJSON(t, mux, "/api/issues/"+itoa(origin["id"]))
	if len(got["linked"].([]any)) != 1 {
		t.Fatalf("origin linked: %v", got)
	}
	putJSON(t, mux, "/api/issues/"+itoa(origin["id"])+"/linked-maps", map[string]any{
		"issueIds": []any{},
	})
	got = getJSON(t, mux, "/api/issues/"+itoa(origin["id"]))
	if linked, ok := got["linked"].([]any); ok && len(linked) != 0 {
		t.Fatalf("unlinked: %v", got)
	}
}

func TestCreateMapDoesNotCreateProjectHTTP(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	m := postJSON(t, mux, "/api/issues", map[string]any{
		"title":  "First session",
		"labels": []string{"wayfinder:map"},
	})
	if m["kind"] != "decision-map" {
		t.Fatalf("kind: %v", m)
	}
	if _, ok := m["projectId"]; ok && m["projectId"] != nil {
		t.Fatalf("standalone map created a project: %v", m["projectId"])
	}
	projects := getJSON(t, mux, "/api/projects")
	if list, _ := projects["projects"].([]any); len(list) != 0 {
		t.Fatalf("projects: %v", projects)
	}
}

func TestCreateMapOnProjectHTTP(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	p := postJSON(t, mux, "/api/projects", map[string]any{"title": "Idle Frontier"})
	pid := p["id"]
	first := postJSON(t, mux, "/api/issues", map[string]any{
		"title":     "First session",
		"labels":    []string{"wayfinder:map"},
		"projectId": pid,
	})
	second := postJSON(t, mux, "/api/issues", map[string]any{
		"title":     "Second session",
		"labels":    []string{"wayfinder:map"},
		"projectId": pid,
	})
	if first["projectId"] != pid || second["projectId"] != pid {
		t.Fatalf("projectId first=%v second=%v want %v", first["projectId"], second["projectId"], pid)
	}
	got := getJSON(t, mux, "/api/projects/"+itoa(pid))
	maps, _ := got["maps"].([]any)
	if len(maps) != 2 {
		t.Fatalf("maps: %v", got)
	}
}

func TestSecondMapDoesNotInheritSpecHTTP(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	p := postJSON(t, mux, "/api/projects", map[string]any{
		"title":       "Idle Frontier",
		"destination": "Project destination",
	})
	first := postJSON(t, mux, "/api/issues", map[string]any{
		"title":     "First session",
		"labels":    []string{"wayfinder:map"},
		"body":      "## Destination\n\nFirst map dest.\n",
		"projectId": p["id"],
	})
	spec := postJSON(t, mux, "/api/issues/"+itoa(first["id"])+"/advance-to-spec", map[string]any{})
	if spec["kind"] != "spec" {
		t.Fatalf("spec: %v", spec)
	}
	second := postJSON(t, mux, "/api/issues", map[string]any{
		"title":     "Second session",
		"labels":    []string{"wayfinder:map"},
		"projectId": p["id"],
	})
	if second["derivedFromArtifactId"] != nil {
		t.Fatalf("new map inherited derivedFrom: %v", second)
	}
	if derived, ok := second["derived"].([]any); ok && len(derived) != 0 {
		t.Fatalf("new map inherited derived: %v", second["derived"])
	}
	gotFirst := getJSON(t, mux, "/api/issues/"+itoa(first["id"]))
	derived, _ := gotFirst["derived"].([]any)
	if len(derived) != 1 {
		t.Fatalf("first map derived: %v", gotFirst["derived"])
	}
	own := postJSON(t, mux, "/api/issues/"+itoa(second["id"])+"/advance-to-spec", map[string]any{})
	if own["kind"] != "spec" || own["derivedFromArtifactId"] != second["id"] {
		t.Fatalf("second spec: %v", own)
	}
	got := getJSON(t, mux, "/api/projects/"+itoa(p["id"]))
	specs, _ := got["specs"].([]any)
	if len(specs) != 2 {
		t.Fatalf("project specs: %v", got["specs"])
	}
	firstPlan := postJSON(t, mux, "/api/issues/"+itoa(first["id"])+"/advance-to-plan", map[string]any{})
	secondPlan := postJSON(t, mux, "/api/issues/"+itoa(second["id"])+"/advance-to-plan", map[string]any{})
	if firstPlan["kind"] != "plan" || secondPlan["kind"] != "plan" || firstPlan["id"] == secondPlan["id"] {
		t.Fatalf("each map should get its own plan: %v %v", firstPlan, secondPlan)
	}
	if firstPlan["derivedFromArtifactId"] == secondPlan["derivedFromArtifactId"] {
		t.Fatalf("plans inherited the same spec: %v %v", firstPlan, secondPlan)
	}
}

func TestProjectLifecycle(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	p := postJSON(t, mux, "/api/projects", map[string]any{"title": "Ship"})
	m := postJSON(t, mux, "/api/issues", map[string]any{
		"title":     "Decision map",
		"labels":    []string{"wayfinder:map"},
		"body":      "## Destination\n\nShip it.\n",
		"projectId": p["id"],
	})
	ready := postJSON(t, mux, "/api/issues/"+itoa(m["id"])+"/ready-for-spec", map[string]any{})
	if ready["lifecycle"] != "ready_for_spec" {
		t.Fatalf("ready: %v", ready)
	}
	spec := postJSON(t, mux, "/api/issues/"+itoa(m["id"])+"/create-spec", map[string]any{})
	if spec["kind"] != "spec" || spec["lifecycle"] != "draft" {
		t.Fatalf("spec: %v", spec)
	}
	approved := postJSON(t, mux, "/api/issues/"+itoa(spec["id"])+"/approve", map[string]any{})
	if approved["lifecycle"] != "approved" {
		t.Fatalf("approve: %v", approved)
	}
	plan := postJSON(t, mux, "/api/issues/"+itoa(spec["id"])+"/create-plan", map[string]any{})
	if plan["kind"] != "plan" || plan["lifecycle"] != "draft" {
		t.Fatalf("plan: %v", plan)
	}
	projects := getJSON(t, mux, "/api/projects")
	list, _ := projects["projects"].([]any)
	if len(list) != 1 {
		t.Fatalf("projects: %v", projects)
	}
	pid := int(list[0].(map[string]any)["id"].(float64))
	got := getJSON(t, mux, fmt.Sprintf("/api/projects/%d", pid))
	if got["stage"] != "ready_for_tickets" {
		t.Fatalf("stage: %v", got)
	}
	status := getJSON(t, mux, fmt.Sprintf("/api/projects/%d/status", pid))
	if status["kind"] != "nonlinear.project-status" || status["stage"] != "ready_for_tickets" {
		t.Fatalf("status: %v", status)
	}
	byQuery := getJSON(t, mux, "/api/projects/status?query=Ship")
	if byQuery["id"] != status["id"] {
		t.Fatalf("query status: %v", byQuery)
	}
	byIdent := getJSON(t, mux, fmt.Sprintf("/api/projects/status?project=P-%d", pid))
	if byIdent["id"] != status["id"] {
		t.Fatalf("P-n status: %v", byIdent)
	}
}

func TestProjectExportHTTP(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	p := postJSON(t, mux, "/api/projects", map[string]any{"title": "Idle Frontier", "destination": "Ship it."})
	m := postJSON(t, mux, "/api/issues", map[string]any{
		"title":     "Decision map",
		"labels":    []string{"wayfinder:map"},
		"body":      "## Destination\n\nShip it.\n",
		"projectId": p["id"],
	})
	a := postJSON(t, mux, "/api/issues", map[string]any{
		"title":    "What store?",
		"labels":   []string{"wayfinder:grilling"},
		"parentId": m["id"],
	})
	postJSON(t, mux, "/api/issues/"+itoa(a["id"])+"/comments", map[string]any{
		"author": "cursor",
		"body":   "JSON on disk.",
	})
	postJSON(t, mux, "/api/projects/"+itoa(p["id"])+"/bugs", map[string]any{
		"title": "Overflow on mobile",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/projects/"+itoa(p["id"])+"/export", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("export: %d %s", rec.Code, rec.Body.String())
	}
	disp := rec.Header().Get("Content-Disposition")
	if !strings.Contains(disp, "P-1-idle-frontier.nlproject.json") {
		t.Fatalf("disposition: %s", disp)
	}
	var exported map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &exported); err != nil {
		t.Fatal(err)
	}
	if exported["kind"] != "nonlinear.project" {
		t.Fatalf("kind: %v", exported)
	}
	project, _ := exported["project"].(map[string]any)
	if project["identifier"] != "P-1" || project["title"] != "Idle Frontier" {
		t.Fatalf("project: %v", project)
	}
	maps, _ := exported["maps"].([]any)
	if len(maps) != 1 {
		t.Fatalf("maps: %v", exported["maps"])
	}
	tickets, _ := maps[0].(map[string]any)["tickets"].([]any)
	if len(tickets) != 1 {
		t.Fatalf("tickets: %v", maps[0])
	}
	gotTicket := tickets[0].(map[string]any)
	comments, _ := gotTicket["comments"].([]any)
	if len(comments) != 1 || comments[0].(map[string]any)["body"] != "JSON on disk." {
		t.Fatalf("comments: %v", gotTicket)
	}
	bugs, _ := exported["bugs"].([]any)
	if len(bugs) != 1 || bugs[0].(map[string]any)["identifier"] != "B-1" {
		t.Fatalf("bugs: %v", exported["bugs"])
	}

	byQuery := getJSON(t, mux, "/api/projects/export?project=P-1")
	if byQuery["kind"] != "nonlinear.project" {
		t.Fatalf("query export: %v", byQuery)
	}
	qProject, _ := byQuery["project"].(map[string]any)
	if qProject["id"] != p["id"] {
		t.Fatalf("query project: %v", byQuery)
	}

	miss := httptest.NewRequest(http.MethodGet, "/api/projects/99/export", nil)
	missRec := httptest.NewRecorder()
	mux.ServeHTTP(missRec, miss)
	if missRec.Code != http.StatusNotFound {
		t.Fatalf("missing: %d %s", missRec.Code, missRec.Body.String())
	}
}

func TestAdvanceToSpecHTTP(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	m := postJSON(t, mux, "/api/issues", map[string]any{
		"title":  "Decision map",
		"labels": []string{"wayfinder:map"},
		"body":   "## Destination\n\nShip it.\n",
	})
	spec := postJSON(t, mux, "/api/issues/"+itoa(m["id"])+"/advance-to-spec", map[string]any{})
	if spec["kind"] != "spec" || spec["lifecycle"] != "draft" {
		t.Fatalf("spec: %v", spec)
	}
	again := postJSON(t, mux, "/api/issues/"+itoa(m["id"])+"/ensure-spec", map[string]any{})
	if again["id"] != spec["id"] {
		t.Fatalf("ensure-spec should reuse: %v vs %v", again, spec)
	}
	plan := postJSON(t, mux, "/api/issues/"+itoa(m["id"])+"/advance-to-plan", map[string]any{})
	if plan["kind"] != "plan" || plan["derivedFromArtifactId"] != spec["id"] {
		t.Fatalf("advance-to-plan: %v", plan)
	}
	got := getJSON(t, mux, "/api/issues/"+itoa(m["id"]))
	if got["lifecycle"] != "ready_for_spec" {
		t.Fatalf("map lifecycle: %v", got["lifecycle"])
	}
}

func TestMoveAndDeleteProjectHTTP(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	src := postJSON(t, mux, "/api/projects", map[string]any{"title": "Solo"})
	srcID := int(src["id"].(float64))
	postJSON(t, mux, "/api/issues", map[string]any{
		"title":     "Solo loop",
		"labels":    []string{"wayfinder:map"},
		"projectId": srcID,
	})
	dest := postJSON(t, mux, "/api/projects", map[string]any{"title": "Idle Frontier"})
	destID := int(dest["id"].(float64))
	moved := postJSON(t, mux, "/api/projects/move", map[string]any{
		"fromProjectId": srcID,
		"projectId":     destID,
	})
	ids, _ := moved["moved"].([]any)
	if len(ids) != 1 {
		t.Fatalf("moved: %v", moved)
	}
	got := getJSON(t, mux, "/api/projects/"+itoa(destID))
	maps, _ := got["maps"].([]any)
	if len(maps) != 1 {
		t.Fatalf("dest maps: %v", got)
	}
	deleted := deleteJSON(t, mux, "/api/projects/"+itoa(srcID))
	if n, _ := deleted["deleted"].([]any); len(n) != 0 {
		t.Fatalf("empty delete: %v", deleted)
	}
}

func TestCursorRunHTTP(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc := cursor.New(dir)
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	svc.Getwd = func() (string, error) { return root, nil }
	svc.LookPath = func(name string) (string, error) {
		if name == "agent" {
			return "/bin/agent", nil
		}
		return "", os.ErrNotExist
	}
	svc.Command = func(name string, args ...string) *exec.Cmd {
		if len(args) == 1 && args[0] == "models" {
			return exec.Command("sh", "-c", "printf '%s\\n' 'composer-2 (current)' 'gpt-5.4'")
		}
		return exec.Command("true")
	}
	mux := http.NewServeMux()
	(&Handler{Store: st, Cursor: svc}).Register(mux)

	status := getJSON(t, mux, "/api/cursor")
	if status["workspace"] != root || fmt.Sprint(status["models"]) != "[composer-2 gpt-5.4]" {
		t.Fatalf("status: %v", status)
	}
	other := t.TempDir()
	if err := os.Mkdir(filepath.Join(other, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	proj := postJSON(t, mux, "/api/projects", map[string]any{"title": "Other tree", "repo": other})
	if proj["repo"] != other {
		t.Fatalf("project repo: %v", proj)
	}
	cleared := patchJSON(t, mux, "/api/projects/"+itoa(proj["id"]), map[string]any{"repo": ""})
	if cleared["repo"] != nil && cleared["repo"] != "" {
		t.Fatalf("cleared: %v", cleared)
	}
	restored := patchJSON(t, mux, "/api/projects/"+itoa(proj["id"]), map[string]any{"repo": other})
	if restored["repo"] != other {
		t.Fatalf("restored: %v", restored)
	}
	saved := putJSON(t, mux, "/api/cursor", map[string]any{"model": "gpt-5.4"})
	if saved["model"] != "gpt-5.4" {
		t.Fatalf("saved: %v", saved)
	}

	parent := postJSON(t, mux, "/api/issues", map[string]any{
		"title":  "Map",
		"labels": []string{"wayfinder:map"},
	})
	openTicket := postJSON(t, mux, "/api/issues", map[string]any{
		"title":    "Unblocked",
		"parentId": parent["id"],
	})
	blocked := postJSON(t, mux, "/api/issues", map[string]any{
		"title":    "Waiting",
		"parentId": parent["id"],
	})
	putJSON(t, mux, "/api/issues/"+itoa(blocked["id"])+"/blocked-by", map[string]any{
		"issueIds": []any{openTicket["id"]},
	})

	sent := postJSON(t, mux, "/api/cursor/run", map[string]any{"action": "issue", "id": openTicket["id"]})
	if sent["mode"] != "print" || sent["workspace"] != root || sent["model"] != "gpt-5.4" {
		t.Fatalf("sent: %v", sent)
	}
	reqRaw, _ := json.Marshal(map[string]any{"action": "issue", "id": blocked["id"]})
	req := httptest.NewRequest(http.MethodPost, "/api/cursor/run", bytes.NewReader(reqRaw))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("blocked send: %d %s", rec.Code, rec.Body.String())
	}

	specd := postJSON(t, mux, "/api/cursor/run", map[string]any{"action": "to-spec", "id": parent["id"]})
	specIssue, _ := specd["issue"].(map[string]any)
	if specIssue["kind"] != "spec" {
		t.Fatalf("to-spec should create a spec: %v", specd)
	}
	if !strings.Contains(fmt.Sprint(specd["prompt"]), "/to-spec #"+fmt.Sprint(specIssue["identifier"])) {
		t.Fatalf("to-spec prompt should point at the spec: %v", specd)
	}
	planned := postJSON(t, mux, "/api/cursor/run", map[string]any{"action": "to-plan", "id": parent["id"]})
	planIssue, _ := planned["issue"].(map[string]any)
	if planIssue["kind"] != "plan" {
		t.Fatalf("to-plan should create a plan: %v", planned)
	}
	if !strings.Contains(fmt.Sprint(planned["prompt"]), fmt.Sprintf("parentId=%d", int(planIssue["id"].(float64)))) {
		t.Fatalf("to-plan prompt should parent tickets to the plan: %v", planned)
	}
	if planIssue["derivedFromArtifactId"] != specIssue["id"] {
		t.Fatalf("plan should derive from this map's spec: plan=%v spec=%v", planIssue, specIssue)
	}

	onProj := postJSON(t, mux, "/api/issues", map[string]any{
		"title":     "Project map",
		"labels":    []string{"wayfinder:map"},
		"projectId": proj["id"],
	})
	ticket := postJSON(t, mux, "/api/issues", map[string]any{
		"title":    "Work the other tree",
		"parentId": onProj["id"],
	})
	otherSent := postJSON(t, mux, "/api/cursor/run", map[string]any{"action": "issue", "id": ticket["id"]})
	if otherSent["workspace"] != other {
		t.Fatalf("project workspace: %v", otherSent)
	}
}

func TestIssueQueryMatchesLabels(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	mapIssue := postJSON(t, mux, "/api/issues", map[string]any{
		"title":  "Map",
		"labels": []string{"wayfinder:map"},
	})
	tagged := postJSON(t, mux, "/api/issues", map[string]any{
		"title":    "Silent ticket",
		"labels":   []string{"wayfinder:grilling"},
		"parentId": mapIssue["id"],
	})
	listed := getJSON(t, mux, "/api/issues?query=%23grilling")
	issues := listed["issues"].([]any)
	if len(issues) != 1 || issues[0].(map[string]any)["id"] != tagged["id"] {
		t.Fatalf("query #grilling: %v", listed)
	}
}

func TestProjectBugsHTTP(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	proj := postJSON(t, mux, "/api/projects", map[string]any{"title": "Ship"})
	bug := postJSON(t, mux, "/api/projects/"+itoa(proj["id"])+"/bugs", map[string]any{
		"title": "Overflow on mobile",
		"body":  "The row wraps.",
	})
	if bug["identifier"] != "B-1" || bug["kind"] != "bug" || bug["priority"] != "medium" {
		t.Fatalf("bug: %v", bug)
	}
	listed := getJSON(t, mux, "/api/projects/"+itoa(proj["id"])+"/bugs")
	bugs := listed["bugs"].([]any)
	if len(bugs) != 1 || bugs[0].(map[string]any)["identifier"] != "B-1" {
		t.Fatalf("list: %v", listed)
	}
	got := getJSON(t, mux, "/api/projects/"+itoa(proj["id"]))
	if n := len(got["bugs"].([]any)); n != 1 {
		t.Fatalf("project bugs: %v", got["bugs"])
	}

	crit := postJSON(t, mux, "/api/projects/"+itoa(proj["id"])+"/bugs", map[string]any{
		"title":    "Crash on boot",
		"priority": "p0",
	})
	if crit["priority"] != "critical" {
		t.Fatalf("p0: %v", crit)
	}
	ordered := getJSON(t, mux, "/api/projects/"+itoa(proj["id"])+"/bugs")
	ids := []string{}
	for _, raw := range ordered["bugs"].([]any) {
		ids = append(ids, raw.(map[string]any)["identifier"].(string))
	}
	if fmt.Sprint(ids) != "[B-2 B-1]" {
		t.Fatalf("priority order: %v", ids)
	}
	filtered := getJSON(t, mux, "/api/projects/"+itoa(proj["id"])+"/bugs?priority=critical")
	if n := len(filtered["bugs"].([]any)); n != 1 || filtered["bugs"].([]any)[0].(map[string]any)["identifier"] != "B-2" {
		t.Fatalf("filter: %v", filtered)
	}
	patched := patchJSON(t, mux, "/api/issues/"+itoa(bug["id"]), map[string]any{"priority": "high"})
	if patched["priority"] != "high" {
		t.Fatalf("patch: %v", patched)
	}
}

func TestProjectTestsHTTP(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	proj := postJSON(t, mux, "/api/projects", map[string]any{"title": "Ship"})
	pid := "/api/projects/" + itoa(proj["id"])
	t1 := postJSON(t, mux, pid+"/tests", map[string]any{"title": "Sign in on mobile"})
	if t1["identifier"] != "T-1" || t1["kind"] != "test" || t1["priority"] != "medium" {
		t.Fatalf("test: %v", t1)
	}
	if body, _ := t1["body"].(string); !strings.Contains(body, "## Setup") {
		t.Fatalf("skeleton: %v", t1["body"])
	}
	t2 := postJSON(t, mux, pid+"/tests", map[string]any{
		"title":     "Create a project",
		"blockedBy": []any{t1["id"]},
	})
	if t2["identifier"] != "T-2" || t2["blocked"] != true {
		t.Fatalf("blocked test: %v", t2)
	}

	listed := getJSON(t, mux, pid+"/tests")
	tests := listed["tests"].([]any)
	if len(tests) != 2 || tests[0].(map[string]any)["identifier"] != "T-1" {
		t.Fatalf("list: %v", listed)
	}
	got := getJSON(t, mux, pid)
	if n := len(got["tests"].([]any)); n != 2 {
		t.Fatalf("project tests: %v", got["tests"])
	}

	status := getJSON(t, mux, pid+"/status")
	progress := status["progress"].(map[string]any)
	testCounts := progress["tests"].(map[string]any)
	if testCounts["total"] != float64(2) || testCounts["open"] != float64(2) {
		t.Fatalf("status progress: %v", progress)
	}
	if status["next"] != nil {
		t.Fatalf("tests must not be wayfinding next: %v", status["next"])
	}

	blocked := postJSONStatus(t, mux, pid+"/tests/run", map[string]any{"id": t2["id"]}, http.StatusBadRequest)
	if !strings.Contains(fmt.Sprint(blocked["error"]), "blocked") {
		t.Fatalf("blocked run: %v", blocked)
	}

	suite := postJSON(t, mux, pid+"/tests/run", map[string]any{"all": true})
	if suite["kind"] != "nonlinear.test-run" {
		t.Fatalf("suite kind: %v", suite)
	}
	rows := suite["tests"].([]any)
	if len(rows) != 2 {
		t.Fatalf("suite rows: %v", suite)
	}
	if rows[0].(map[string]any)["identifier"] != "T-1" || rows[0].(map[string]any)["runnable"] != true {
		t.Fatalf("suite first: %v", rows[0])
	}
	if rows[1].(map[string]any)["identifier"] != "T-2" || rows[1].(map[string]any)["runnable"] != false {
		t.Fatalf("suite second: %v", rows[1])
	}
	next := suite["next"].(map[string]any)
	if next["identifier"] != "T-1" {
		t.Fatalf("suite next: %v", next)
	}

	ran := postJSON(t, mux, pid+"/tests/run", map[string]any{"id": t1["id"]})
	if ran["identifier"] != "T-1" || ran["assignee"] != "cursor" {
		t.Fatalf("run one: %v", ran)
	}

	exported := getJSON(t, mux, pid+"/export")
	if n := len(exported["tests"].([]any)); n != 2 {
		t.Fatalf("export tests: %v", exported["tests"])
	}

	crit := postJSON(t, mux, pid+"/tests", map[string]any{
		"title":    "Pay with saved card",
		"priority": "p0",
	})
	if crit["priority"] != "critical" {
		t.Fatalf("p0: %v", crit)
	}
	ordered := getJSON(t, mux, pid+"/tests")
	ids := []string{}
	for _, raw := range ordered["tests"].([]any) {
		ids = append(ids, raw.(map[string]any)["identifier"].(string))
	}
	if fmt.Sprint(ids) != "[T-3 T-1 T-2]" {
		t.Fatalf("priority order: %v", ids)
	}
	filtered := getJSON(t, mux, pid+"/tests?priority=critical")
	if n := len(filtered["tests"].([]any)); n != 1 || filtered["tests"].([]any)[0].(map[string]any)["identifier"] != "T-3" {
		t.Fatalf("filter: %v", filtered)
	}
	patched := patchJSON(t, mux, "/api/issues/"+itoa(t1["id"]), map[string]any{"priority": "high"})
	if patched["priority"] != "high" {
		t.Fatalf("patch: %v", patched)
	}
}

func TestHomeHTTP(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&Handler{Store: st}).Register(mux)

	postJSON(t, mux, "/api/projects", map[string]any{"title": "Ship"})
	home := getJSON(t, mux, "/api/home")
	if _, ok := home["events"].([]any); !ok {
		t.Fatalf("home: %v", home)
	}
	if _, ok := home["claimed"].([]any); !ok {
		t.Fatalf("claimed: %v", home)
	}
}

func postJSONStatus(t *testing.T, h http.Handler, path string, body any, want int) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("%s %s -> %d want %d %s", http.MethodPost, path, rec.Code, want, rec.Body.String())
	}
	var out map[string]any
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return out
}

func postJSON(t *testing.T, h http.Handler, path string, body any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code >= 300 {
		t.Fatalf("%s %s -> %d %s", http.MethodPost, path, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func patchJSON(t *testing.T, h http.Handler, path string, body any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPatch, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code >= 300 {
		t.Fatalf("PATCH %s -> %d %s", path, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func putJSON(t *testing.T, h http.Handler, path string, body any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code >= 300 {
		t.Fatalf("%s -> %d %s", path, rec.Code, rec.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func deleteJSON(t *testing.T, h http.Handler, path string) map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodDelete, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code >= 300 {
		t.Fatalf("DELETE %s -> %d %s", path, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func getJSON(t *testing.T, h http.Handler, path string) map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code >= 300 {
		t.Fatalf("%s -> %d %s", path, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func itoa(v any) string {
	switch n := v.(type) {
	case float64:
		return fmt.Sprintf("%.0f", n)
	default:
		return fmt.Sprint(v)
	}
}
