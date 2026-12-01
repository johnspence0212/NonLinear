package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/johnspence0212/NonLinear/internal/store"
)

func TestMCPCreateAndFrontier(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return New(st)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0.0.1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	created, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_issue",
		Arguments: map[string]any{
			"title":  "Map",
			"labels": []string{"wayfinder:map"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.IsError {
		t.Fatalf("%v", created.Content)
	}
	mapIssue := toolJSON(t, created)
	parentID := int(mapIssue["id"].(float64))

	done, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_issue",
		Arguments: map[string]any{
			"title":    "Already answered",
			"labels":   []string{"wayfinder:research"},
			"parentId": parentID,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if done.IsError {
		t.Fatalf("%v", done.Content)
	}
	doneIssue := toolJSON(t, done)

	next, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_issue",
		Arguments: map[string]any{
			"title":    "Next question",
			"labels":   []string{"wayfinder:grilling"},
			"parentId": parentID,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if next.IsError {
		t.Fatalf("%v", next.Content)
	}
	nextIssue := toolJSON(t, next)

	if resolved, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "resolve_issue",
		Arguments: map[string]any{
			"id":     int(doneIssue["id"].(float64)),
			"answer": "Done.",
		},
	}); err != nil {
		t.Fatal(err)
	} else if resolved.IsError {
		t.Fatalf("%v", resolved.Content)
	}

	front, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_frontier",
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if front.IsError {
		t.Fatalf("%v", front.Content)
	}
	payload := toolJSON(t, front)
	if _, ok := payload["issues"].([]any); !ok {
		t.Fatalf("list_frontier must return an issues object, got %v", payload)
	}
	gotNext, ok := payload["next"].(map[string]any)
	if !ok {
		t.Fatalf("expected next ticket, got %v", payload["next"])
	}
	if gotNext["id"] != nextIssue["id"] {
		t.Fatalf("next should skip closed and maps, got %v", gotNext)
	}

	listed, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_issues",
		Arguments: map[string]any{"frontier": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if listed.IsError {
		t.Fatalf("%v", listed.Content)
	}
	listPayload := toolJSON(t, listed)
	if _, ok := listPayload["issues"].([]any); !ok {
		t.Fatalf("list_issues must return an issues object, got %v", listPayload)
	}

	exported, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "export_map",
		Arguments: map[string]any{"id": parentID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if exported.IsError {
		t.Fatalf("%v", exported.Content)
	}
	bundle := toolJSON(t, exported)
	if bundle["kind"] != "nonlinear.map" {
		t.Fatalf("export: %v", bundle)
	}

	imported, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "import_map",
		Arguments: bundle,
	})
	if err != nil {
		t.Fatal(err)
	}
	if imported.IsError {
		t.Fatalf("%v", imported.Content)
	}
	importedPayload := toolJSON(t, imported)
	gotMap, ok := importedPayload["map"].(map[string]any)
	if !ok || gotMap["id"] == mapIssue["id"] {
		t.Fatalf("import: %v", importedPayload)
	}

	wiped, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "wipe_db",
		Arguments: map[string]any{"confirm": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if wiped.IsError {
		t.Fatalf("%v", wiped.Content)
	}
}

func TestMCPAdvanceToSpec(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return New(st)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0.0.1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	created, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_issue",
		Arguments: map[string]any{
			"title":  "Map",
			"labels": []string{"wayfinder:map"},
			"body":   "## Destination\n\nShip it.\n",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.IsError {
		t.Fatalf("%v", created.Content)
	}
	mapID := int(toolJSON(t, created)["id"].(float64))

	advanced, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "advance_to_spec",
		Arguments: map[string]any{"id": mapID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if advanced.IsError {
		t.Fatalf("%v", advanced.Content)
	}
	spec := toolJSON(t, advanced)
	if spec["kind"] != "spec" || spec["lifecycle"] != "draft" {
		t.Fatalf("advance_to_spec: %v", spec)
	}

	again, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "advance_to_spec",
		Arguments: map[string]any{"id": mapID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !again.IsError {
		t.Fatalf("second advance should report the existing spec, got %v", again.Content)
	}
}

func TestMCPLabels(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return New(st)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0.0.1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	created, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_label",
		Arguments: map[string]any{"label": "#focus"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.IsError {
		t.Fatalf("%v", created.Content)
	}
	payload := toolJSON(t, created)
	if payload["label"] != "focus" || payload["created"] != true {
		t.Fatalf("create_label: %v", payload)
	}

	listed, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_labels", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if listed.IsError {
		t.Fatalf("%v", listed.Content)
	}
	listPayload := toolJSON(t, listed)
	found := false
	for _, v := range listPayload["labels"].([]any) {
		if v == "focus" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("list_labels: %v", listPayload)
	}

	issue, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_issue",
		Arguments: map[string]any{"title": "Ticket"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if issue.IsError {
		t.Fatalf("%v", issue.Content)
	}
	id := int(toolJSON(t, issue)["id"].(float64))
	tagged, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "add_label",
		Arguments: map[string]any{"id": id, "label": "focus"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if tagged.IsError {
		t.Fatalf("%v", tagged.Content)
	}
	labels, _ := toolJSON(t, tagged)["labels"].([]any)
	if len(labels) != 1 || labels[0] != "focus" {
		t.Fatalf("add_label: %v", toolJSON(t, tagged))
	}
}

func TestMCPLinkedMaps(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return New(st)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0.0.1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	origin, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_issue",
		Arguments: map[string]any{
			"title":  "Origin",
			"labels": []string{"wayfinder:map"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if origin.IsError {
		t.Fatalf("%v", origin.Content)
	}
	originID := int(toolJSON(t, origin)["id"].(float64))

	spawned, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_issue",
		Arguments: map[string]any{
			"title":       "Spawned session",
			"linkedMapId": originID,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if spawned.IsError {
		t.Fatalf("%v", spawned.Content)
	}
	spawnedJSON := toolJSON(t, spawned)
	linked, _ := spawnedJSON["linked"].([]any)
	if len(linked) != 1 {
		t.Fatalf("linked: %v", spawnedJSON)
	}

	cleared, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "set_linked_maps",
		Arguments: map[string]any{
			"id":     originID,
			"mapIds": []any{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if cleared.IsError {
		t.Fatalf("%v", cleared.Content)
	}
	if got, _ := toolJSON(t, cleared)["linked"].([]any); len(got) != 0 {
		t.Fatalf("unlink: %v", toolJSON(t, cleared))
	}
}

func TestMCPCreateMapOnProject(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return New(st)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0.0.1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	proj, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_project",
		Arguments: map[string]any{"title": "Idle Frontier"},
	})
	if err != nil || proj.IsError {
		t.Fatalf("project: %v %v", err, proj)
	}
	pid := int(toolJSON(t, proj)["id"].(float64))
	first, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_issue",
		Arguments: map[string]any{
			"title":     "First session",
			"labels":    []string{"wayfinder:map"},
			"projectId": pid,
		},
	})
	if err != nil || first.IsError {
		t.Fatalf("first: %v %v", err, first)
	}
	second, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_issue",
		Arguments: map[string]any{
			"title":     "Second session",
			"labels":    []string{"wayfinder:map"},
			"projectId": pid,
		},
	})
	if err != nil || second.IsError {
		t.Fatalf("second: %v %v", err, second)
	}
	if int(toolJSON(t, first)["projectId"].(float64)) != pid || int(toolJSON(t, second)["projectId"].(float64)) != pid {
		t.Fatalf("projectId first=%v second=%v", toolJSON(t, first), toolJSON(t, second))
	}
	got, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_project",
		Arguments: map[string]any{"id": pid},
	})
	if err != nil || got.IsError {
		t.Fatalf("get: %v %v", err, got)
	}
	maps, _ := toolJSON(t, got)["maps"].([]any)
	if len(maps) != 2 {
		t.Fatalf("maps: %v", toolJSON(t, got))
	}
}

func TestMCPProjectLifecycle(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return New(st)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0.0.1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	proj, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_project",
		Arguments: map[string]any{"title": "Ship"},
	})
	if err != nil || proj.IsError {
		t.Fatalf("project: %v %v", err, proj)
	}
	pid := int(toolJSON(t, proj)["id"].(float64))
	created, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_issue",
		Arguments: map[string]any{
			"title":     "Map",
			"labels":    []string{"wayfinder:map"},
			"body":      "## Destination\n\nShip.\n",
			"projectId": pid,
		},
	})
	if err != nil || created.IsError {
		t.Fatalf("%v %v", err, created)
	}
	mapID := int(toolJSON(t, created)["id"].(float64))

	ready, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "ready_for_spec",
		Arguments: map[string]any{"id": mapID},
	})
	if err != nil || ready.IsError {
		t.Fatalf("ready: %v %v", err, ready)
	}
	spec, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_spec",
		Arguments: map[string]any{"id": mapID},
	})
	if err != nil || spec.IsError {
		t.Fatalf("spec: %v %v", err, spec)
	}
	specID := int(toolJSON(t, spec)["id"].(float64))
	approved, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "approve_spec",
		Arguments: map[string]any{"id": specID},
	})
	if err != nil || approved.IsError {
		t.Fatalf("approve: %v %v", err, approved)
	}
	plan, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_plan",
		Arguments: map[string]any{"id": specID},
	})
	if err != nil || plan.IsError {
		t.Fatalf("plan: %v %v", err, plan)
	}
	if toolJSON(t, plan)["kind"] != "plan" {
		t.Fatalf("plan: %v", toolJSON(t, plan))
	}
	second, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_issue",
		Arguments: map[string]any{
			"title":     "Second session",
			"labels":    []string{"wayfinder:map"},
			"projectId": pid,
		},
	})
	if err != nil || second.IsError {
		t.Fatalf("second map: %v %v", err, second)
	}
	own, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "advance_to_plan",
		Arguments: map[string]any{"id": int(toolJSON(t, second)["id"].(float64))},
	})
	if err != nil || own.IsError {
		t.Fatalf("advance_to_plan: %v %v", err, own)
	}
	if toolJSON(t, own)["kind"] != "plan" || toolJSON(t, own)["id"] == toolJSON(t, plan)["id"] {
		t.Fatalf("second plan should be new: %v vs %v", toolJSON(t, own), toolJSON(t, plan))
	}
	listed, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_projects", Arguments: map[string]any{}})
	if err != nil || listed.IsError {
		t.Fatalf("list: %v %v", err, listed)
	}

	status, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_project_status",
		Arguments: map[string]any{"query": "Ship"},
	})
	if err != nil || status.IsError {
		t.Fatalf("status: %v %v", err, status)
	}
	gotStatus := toolJSON(t, status)
	if gotStatus["kind"] != "nonlinear.project-status" || gotStatus["stage"] != "ready_for_tickets" {
		t.Fatalf("status: %v", gotStatus)
	}
	if _, ok := gotStatus["progress"].(map[string]any); !ok {
		t.Fatalf("progress: %v", gotStatus)
	}
	action, _ := gotStatus["nextAction"].(map[string]any)
	if action["tool"] != "create_plan" && action["tool"] != "activate_plan" {
		t.Fatalf("nextAction: %v", action)
	}
}

func TestMCPStatusOfP8(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return New(st)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0.0.1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	var last map[string]any
	for i := 1; i <= 8; i++ {
		created, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      "create_project",
			Arguments: map[string]any{"title": fmt.Sprintf("Project %d", i)},
		})
		if err != nil || created.IsError {
			t.Fatalf("create %d: %v %v", i, err, created)
		}
		last = toolJSON(t, created)
	}
	if last["identifier"] != "P-8" {
		t.Fatalf("last: %v", last)
	}

	status, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_project_status",
		Arguments: map[string]any{"project": "P-8"},
	})
	if err != nil || status.IsError {
		t.Fatalf("status of P-8: %v %v", err, status)
	}
	got := toolJSON(t, status)
	if got["kind"] != "nonlinear.project-status" || got["identifier"] != "P-8" || got["title"] != "Project 8" {
		t.Fatalf("P-8 status: %v", got)
	}

	exported, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "export_project",
		Arguments: map[string]any{"project": "P-8"},
	})
	if err != nil || exported.IsError {
		t.Fatalf("export_project: %v %v", err, exported)
	}
	dump := toolJSON(t, exported)
	if dump["kind"] != "nonlinear.project" {
		t.Fatalf("export kind: %v", dump)
	}
	proj, _ := dump["project"].(map[string]any)
	if proj["identifier"] != "P-8" || proj["title"] != "Project 8" {
		t.Fatalf("export project: %v", dump)
	}
}

func TestMCPMoveAndDeleteProject(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return New(st)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0.0.1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	src, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_project",
		Arguments: map[string]any{"title": "Solo"},
	})
	if err != nil || src.IsError {
		t.Fatalf("src: %v %v", err, src)
	}
	srcID := int(toolJSON(t, src)["id"].(float64))
	created, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_issue",
		Arguments: map[string]any{"title": "Solo loop", "labels": []string{"wayfinder:map"}, "projectId": srcID},
	})
	if err != nil || created.IsError {
		t.Fatalf("map: %v %v", err, created)
	}
	dest, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_project",
		Arguments: map[string]any{"title": "Idle Frontier"},
	})
	if err != nil || dest.IsError {
		t.Fatalf("project: %v %v", err, dest)
	}
	destID := int(toolJSON(t, dest)["id"].(float64))
	moved, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "move_to_project",
		Arguments: map[string]any{"fromProjectId": srcID, "projectId": destID},
	})
	if err != nil || moved.IsError {
		t.Fatalf("move: %v %v", err, moved)
	}
	if n, _ := toolJSON(t, moved)["moved"].([]any); len(n) != 1 {
		t.Fatalf("moved: %v", toolJSON(t, moved))
	}
	gone, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "delete_project",
		Arguments: map[string]any{"id": srcID},
	})
	if err != nil || gone.IsError {
		t.Fatalf("delete: %v %v", err, gone)
	}
}

func TestMCPProjectRepo(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return New(st)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0.0.1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	created, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_project",
		Arguments: map[string]any{"title": "Other tree", "repo": root},
	})
	if err != nil || created.IsError {
		t.Fatalf("create: %v %v", err, created)
	}
	got := toolJSON(t, created)
	if got["repo"] != root {
		t.Fatalf("repo: %v", got)
	}
	cleared, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "update_project",
		Arguments: map[string]any{"id": got["id"], "repo": ""},
	})
	if err != nil || cleared.IsError {
		t.Fatalf("update: %v %v", err, cleared)
	}
	if repo := toolJSON(t, cleared)["repo"]; repo != nil && repo != "" {
		t.Fatalf("cleared: %v", toolJSON(t, cleared))
	}
}

func TestMCPBugs(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return New(st)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0.0.1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	proj, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_project",
		Arguments: map[string]any{"title": "Ship"},
	})
	if err != nil || proj.IsError {
		t.Fatalf("project: %v %v", err, proj)
	}

	created, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_bug",
		Arguments: map[string]any{
			"project": "P-1",
			"title":   "Overflow on mobile",
		},
	})
	if err != nil || created.IsError {
		t.Fatalf("create_bug: %v %v", err, created)
	}
	got := toolJSON(t, created)
	if got["identifier"] != "B-1" || got["kind"] != "bug" || got["title"] != "Overflow on mobile" || got["priority"] != "medium" {
		t.Fatalf("bug: %v", got)
	}

	batch, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_bug",
		Arguments: map[string]any{
			"project": "P-1",
			"titles":  []any{"Search misses tags", "Footer wraps"},
		},
	})
	if err != nil || batch.IsError {
		t.Fatalf("titles: %v %v", err, batch)
	}
	listed, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_bugs",
		Arguments: map[string]any{"project": "P-1"},
	})
	if err != nil || listed.IsError {
		t.Fatalf("list_bugs: %v %v", err, listed)
	}
	bugs, _ := toolJSON(t, listed)["bugs"].([]any)
	if len(bugs) != 3 {
		t.Fatalf("listed: %v", toolJSON(t, listed))
	}
	ids := []string{}
	for _, raw := range bugs {
		ids = append(ids, raw.(map[string]any)["identifier"].(string))
	}
	if fmt.Sprint(ids) != "[B-1 B-2 B-3]" {
		t.Fatalf("identifiers: %v", ids)
	}

	open, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_bugs",
		Arguments: map[string]any{"project": "P-1", "state": "open"},
	})
	if err != nil || open.IsError {
		t.Fatalf("open: %v %v", err, open)
	}
	if n := len(toolJSON(t, open)["bugs"].([]any)); n != 3 {
		t.Fatalf("open count %d", n)
	}

	fetched, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_project",
		Arguments: map[string]any{"id": 1},
	})
	if err != nil || fetched.IsError {
		t.Fatalf("get_project: %v %v", err, fetched)
	}
	if n := len(toolJSON(t, fetched)["bugs"].([]any)); n != 3 {
		t.Fatalf("project bugs: %v", toolJSON(t, fetched)["bugs"])
	}

	crit, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_bug",
		Arguments: map[string]any{
			"project":  "P-1",
			"title":    "Crash on boot",
			"priority": "p0",
		},
	})
	if err != nil || crit.IsError {
		t.Fatalf("p0: %v %v", err, crit)
	}
	if toolJSON(t, crit)["priority"] != "critical" {
		t.Fatalf("priority: %v", toolJSON(t, crit))
	}
	ranked, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_bugs",
		Arguments: map[string]any{"project": "P-1"},
	})
	if err != nil || ranked.IsError {
		t.Fatalf("ranked: %v %v", err, ranked)
	}
	first := toolJSON(t, ranked)["bugs"].([]any)[0].(map[string]any)
	if first["identifier"] != "B-4" || first["priority"] != "critical" {
		t.Fatalf("highest first: %v", first)
	}
	if _, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_issue",
		Arguments: map[string]any{
			"id":       int(got["id"].(float64)),
			"priority": "high",
		},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestMCPTests(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return New(st)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0.0.1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	proj, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_project",
		Arguments: map[string]any{"title": "Ship"},
	})
	if err != nil || proj.IsError {
		t.Fatalf("project: %v %v", err, proj)
	}

	created, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_test",
		Arguments: map[string]any{
			"project": "P-1",
			"title":   "Sign in on mobile",
		},
	})
	if err != nil || created.IsError {
		t.Fatalf("create_test: %v %v", err, created)
	}
	got := toolJSON(t, created)
	if got["identifier"] != "T-1" || got["kind"] != "test" || got["title"] != "Sign in on mobile" || got["priority"] != "medium" {
		t.Fatalf("test: %v", got)
	}

	batch, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_test",
		Arguments: map[string]any{
			"project": "P-1",
			"titles":  []any{"Create a project", "Export the project"},
		},
	})
	if err != nil || batch.IsError {
		t.Fatalf("titles: %v %v", err, batch)
	}
	listed, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_tests",
		Arguments: map[string]any{"project": "P-1"},
	})
	if err != nil || listed.IsError {
		t.Fatalf("list_tests: %v %v", err, listed)
	}
	tests, _ := toolJSON(t, listed)["tests"].([]any)
	if len(tests) != 3 {
		t.Fatalf("listed: %v", toolJSON(t, listed))
	}
	ids := []string{}
	for _, raw := range tests {
		item := raw.(map[string]any)
		ids = append(ids, item["identifier"].(string))
		if item["identifier"] == "T-2" || item["identifier"] == "T-3" {
			if blocked, _ := item["blockedBy"].([]any); len(blocked) != 0 {
				t.Fatalf("titles must not auto-chain: %v", item)
			}
		}
	}
	if fmt.Sprint(ids) != "[T-1 T-2 T-3]" {
		t.Fatalf("identifiers: %v", ids)
	}

	ticket, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_issue",
		Arguments: map[string]any{"title": "A ticket"},
	})
	if err != nil || ticket.IsError {
		t.Fatalf("ticket: %v %v", err, ticket)
	}
	ticketID := toolJSON(t, ticket)["id"]
	t1ID := got["id"]
	t2ID := tests[1].(map[string]any)["id"]

	bad, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "set_blocked_by",
		Arguments: map[string]any{
			"id":       t2ID,
			"issueIds": []any{ticketID},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bad.IsError {
		t.Fatalf("expected ticket blocker to fail: %v", toolJSON(t, bad))
	}

	wired, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "set_blocked_by",
		Arguments: map[string]any{
			"id":       t2ID,
			"issueIds": []any{t1ID},
		},
	})
	if err != nil || wired.IsError {
		t.Fatalf("set_blocked_by: %v %v", err, wired)
	}

	refused, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "run_test",
		Arguments: map[string]any{"test": "T-2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !refused.IsError {
		t.Fatal("expected blocked run_test to fail")
	}

	suite, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "run_all_tests",
		Arguments: map[string]any{"project": "P-1"},
	})
	if err != nil || suite.IsError {
		t.Fatalf("run_all_tests: %v %v", err, suite)
	}
	payload := toolJSON(t, suite)
	if payload["kind"] != "nonlinear.test-run" {
		t.Fatalf("suite: %v", payload)
	}
	rows := payload["tests"].([]any)
	if rows[0].(map[string]any)["identifier"] != "T-1" || rows[0].(map[string]any)["runnable"] != true {
		t.Fatalf("order: %v", payload)
	}
	next := payload["next"].(map[string]any)
	if next["identifier"] != "T-1" {
		t.Fatalf("next: %v", next)
	}

	ran, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "run_test",
		Arguments: map[string]any{"test": "T-1"},
	})
	if err != nil || ran.IsError {
		t.Fatalf("run_test: %v %v", err, ran)
	}
	claimed := toolJSON(t, ran)
	if claimed["assignee"] != "cursor" {
		t.Fatalf("claimed: %v", claimed)
	}

	status, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_project_status",
		Arguments: map[string]any{"project": "P-1"},
	})
	if err != nil || status.IsError {
		t.Fatalf("status: %v %v", err, status)
	}
	stJSON := toolJSON(t, status)
	if stJSON["next"] != nil {
		t.Fatalf("tests must not be wayfinding next: %v", stJSON["next"])
	}
	if n := len(stJSON["tests"].([]any)); n != 3 {
		t.Fatalf("status tests: %v", stJSON["tests"])
	}

	fetched, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_project",
		Arguments: map[string]any{"id": 1},
	})
	if err != nil || fetched.IsError {
		t.Fatalf("get_project: %v %v", err, fetched)
	}
	if n := len(toolJSON(t, fetched)["tests"].([]any)); n != 3 {
		t.Fatalf("project tests: %v", toolJSON(t, fetched)["tests"])
	}

	crit, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_test",
		Arguments: map[string]any{
			"project":  "P-1",
			"title":    "Pay with saved card",
			"priority": "p0",
		},
	})
	if err != nil || crit.IsError {
		t.Fatalf("p0: %v %v", err, crit)
	}
	if toolJSON(t, crit)["priority"] != "critical" {
		t.Fatalf("priority: %v", toolJSON(t, crit))
	}
	ranked, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_tests",
		Arguments: map[string]any{"project": "P-1"},
	})
	if err != nil || ranked.IsError {
		t.Fatalf("ranked: %v %v", err, ranked)
	}
	first := toolJSON(t, ranked)["tests"].([]any)[0].(map[string]any)
	if first["identifier"] != "T-4" || first["priority"] != "critical" {
		t.Fatalf("highest first: %v", first)
	}
	if _, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_issue",
		Arguments: map[string]any{
			"id":       int(got["id"].(float64)),
			"priority": "high",
		},
	}); err != nil {
		t.Fatal(err)
	}
}

func toolJSON(t *testing.T, res *mcp.CallToolResult) map[string]any {
	t.Helper()
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("structured content is not an object: %s", raw)
	}
	return out
}
