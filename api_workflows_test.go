package doodlebook

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"doodlebook/hooks"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func seedWorkflowApp(t testing.TB) *tests.TestApp {
	app := setupMigratedTestApp(t)

	workflowsCol, err := app.FindCollectionByNameOrId("workflows")
	if err != nil {
		t.Fatal(err)
	}

	// manual workflow with Goja JS + Condition + Task Action
	wfManual := core.NewRecord(workflowsCol)
	wfManual.Set("id", "wfmanual0000001")
	wfManual.Set("project", "98k12q3whuqz6bh")
	wfManual.Set("name", "Manual Goja Condition")
	wfManual.Set("active", true)
	wfManual.Set("triggerType", "manual")
	wfManual.Set("nodes", []map[string]any{
		{"id": "n1", "type": "trigger_manual", "label": "Manual", "position": map[string]any{"x": 0, "y": 0}, "config": map[string]any{}},
		{"id": "n2", "type": "node_js_code", "label": "JS Transform", "position": map[string]any{"x": 200, "y": 0}, "config": map[string]any{
			"code": "({ title: 'FromJS: ' + ($input.title || ''), shouldCreate: 'yes', project: $input.project })",
		}},
		{"id": "n3", "type": "node_condition", "label": "Check", "position": map[string]any{"x": 400, "y": 0}, "config": map[string]any{
			"field": "shouldCreate", "operator": "==", "value": "yes",
		}},
		{"id": "n4", "type": "node_task_action", "label": "Create Task", "position": map[string]any{"x": 600, "y": 0}, "config": map[string]any{
			"action": "create", "title": "{{$input.title}}", "type": "task", "status": "todo", "priority": "high",
		}},
	})
	wfManual.Set("edges", []map[string]any{
		{"id": "e1", "source": "n1", "sourcePort": "out", "target": "n2"},
		{"id": "e2", "source": "n2", "sourcePort": "out", "target": "n3"},
		{"id": "e3", "source": "n3", "sourcePort": "true", "target": "n4"},
	})
	if err := app.Save(wfManual); err != nil {
		t.Fatal(err)
	}

	// webhook workflow with secret
	wfWebhook := core.NewRecord(workflowsCol)
	wfWebhook.Set("id", "wfwebhook000001")
	wfWebhook.Set("project", "98k12q3whuqz6bh")
	wfWebhook.Set("name", "Webhook Test")
	wfWebhook.Set("active", true)
	wfWebhook.Set("triggerType", "webhook")
	wfWebhook.Set("webhookSecret", "topsecret123")
	wfWebhook.Set("nodes", []map[string]any{
		{"id": "n1", "type": "trigger_webhook", "label": "Webhook", "position": map[string]any{"x": 0, "y": 0}, "config": map[string]any{}},
	})
	wfWebhook.Set("edges", []map[string]any{})
	if err := app.Save(wfWebhook); err != nil {
		t.Fatal(err)
	}

	return app
}

func TestWorkflowEndpointsAndGojaExecution(t *testing.T) {
	t.Parallel()

	scenarios := []tests.ApiScenario{
		{
			Name:            "guest cannot run manual workflow",
			Method:          http.MethodPost,
			URL:             "/api/workflows/run/wfmanual0000001",
			Body:            strings.NewReader(`{"title":"hello"}`),
			TestAppFactory:  seedWorkflowApp,
			ExpectedStatus:  403,
			ExpectedContent: []string{`"data":{}`},
		},
		{
			Name:   "maintainer can run manual workflow with Goja and condition",
			Method: http.MethodPost,
			URL:    "/api/workflows/run/wfmanual0000001",
			Body:   strings.NewReader(`{"title":"SprintItem","project":"98k12q3whuqz6bh"}`),
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "test@example.com"),
			},
			TestAppFactory: seedWorkflowApp,
			ExpectedStatus: 200,
			ExpectedContent: []string{
				`"status":"success"`,
				`"FromJS: SprintItem"`,
			},
		},
		{
			Name:            "webhook rejects invalid secret",
			Method:          http.MethodPost,
			URL:             "/api/workflows/webhook/wfwebhook000001",
			Body:            strings.NewReader(`{"ping":"pong"}`),
			Headers:         map[string]string{"Content-Type": "application/json", "X-Webhook-Secret": "wrong"},
			TestAppFactory:  seedWorkflowApp,
			ExpectedStatus:  403,
			ExpectedContent: []string{`"data":{}`},
		},
		{
			Name:            "webhook accepts valid secret",
			Method:          http.MethodPost,
			URL:             "/api/workflows/webhook/wfwebhook000001",
			Body:            strings.NewReader(`{"ping":"pong"}`),
			Headers:         map[string]string{"Content-Type": "application/json", "X-Webhook-Secret": "topsecret123"},
			TestAppFactory:  seedWorkflowApp,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"status":"success"`},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}
}

func TestWorkflowProjectIsolation(t *testing.T) {
	t.Parallel()

	app := setupMigratedTestApp(t)
	defer app.Cleanup()

	workflowsCol, _ := app.FindCollectionByNameOrId("workflows")

	wfA := core.NewRecord(workflowsCol)
	wfA.Set("project", "98k12q3whuqz6bh")
	wfA.Set("name", "Project A workflow")
	wfA.Set("active", true)
	wfA.Set("triggerType", "task_created")
	wfA.Set("nodes", []map[string]any{{"id": "n1", "type": "trigger_task_event", "label": "Task", "position": map[string]any{"x": 0, "y": 0}, "config": map[string]any{}}})
	wfA.Set("edges", []map[string]any{})
	if err := app.Save(wfA); err != nil {
		t.Fatal(err)
	}

	wfB := core.NewRecord(workflowsCol)
	wfB.Set("project", "kbsa9ch7hwyx0ck")
	wfB.Set("name", "Project B workflow")
	wfB.Set("active", true)
	wfB.Set("triggerType", "task_created")
	wfB.Set("nodes", []map[string]any{{"id": "n1", "type": "trigger_task_event", "label": "Task", "position": map[string]any{"x": 0, "y": 0}, "config": map[string]any{}}})
	wfB.Set("edges", []map[string]any{})
	if err := app.Save(wfB); err != nil {
		t.Fatal(err)
	}

	hooks.EmitWorkflowEvent(app, "task_created", map[string]any{
		"project": "98k12q3whuqz6bh",
		"title":   "Only A",
	})

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		countA, _ := app.CountRecords("workflowExecutions", dbx.HashExp{"workflow": wfA.Id})
		if countA > 0 {
			time.Sleep(150 * time.Millisecond)
			countB, _ := app.CountRecords("workflowExecutions", dbx.HashExp{"workflow": wfB.Id})
			if countB != 0 {
				t.Fatalf("expected 0 executions for Project B, got %d", countB)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("expected execution for Project A workflow")
}
