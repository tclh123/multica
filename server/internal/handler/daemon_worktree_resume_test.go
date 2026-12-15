package handler

import (
	"net/http"
	"testing"

	"github.com/multica-ai/multica/server/internal/testutil"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

func TestClaimTaskAntigravityWorktreeResumeSource(t *testing.T) {
	checkWorktreeResumeSource(t, "antigravity", "agent/latest-branch", false)
}

func TestClaimTaskCodexReadOnlyWorktreeResumeSource(t *testing.T) {
	checkWorktreeResumeSource(t, "codex", "", false)
}

func TestFreshConversationWorktree(t *testing.T) {
	t.Run("codex", func(t *testing.T) { checkWorktreeResumeSource(t, "codex", "", true) })
	t.Run("acp", func(t *testing.T) { checkWorktreeResumeSource(t, "antigravity", "agent/latest-branch", true) })
}
func checkWorktreeResumeSource(t *testing.T, provider, branch string, fresh bool) {
	t.Helper()
	daemonID := provider + "-worktree-resume-daemon"
	const repo = "/local/project"
	const cwd = "/workspaces/project/first-task/worktree"
	const session = "resumable-acp-session"

	runtimeID := dbfx.Runtime(t, "Antigravity ACP", testutil.Cols{
		"daemon_id": daemonID, "provider": provider, "runtime_mode": "local",
	})
	otherRuntime := dbfx.Runtime(t, "Other Antigravity", testutil.Cols{
		"provider": "antigravity",
	})
	args := `[]`
	if provider == "antigravity" {
		args = `["--multica-antigravity-acp"]`
	}
	agentID := dbfx.Agent(t, provider+" Worktree Resume", runtimeID, testutil.Cols{
		"runtime_mode": "local", "custom_args": args,
	})
	projectID := dbfx.Project(t, "Antigravity Worktree Resume")
	dbfx.Insert(t, "project_resource", testutil.Cols{
		"project_id": projectID, "workspace_id": testWorkspaceID, "resource_type": "local_directory",
		"resource_ref": `{"daemon_id":"` + daemonID + `","local_path":"` + repo + `","execution_mode":"worktree"}`,
	})
	issueID := dbfx.Issue(t, "Antigravity Worktree Resume", testutil.Cols{"project_id": projectID})
	otherIssue := dbfx.Issue(t, "Other Antigravity Worktree")
	addHistory := func(runtime, issue, durablePath, branch string, created testutil.Raw) string {
		t.Helper()
		return dbfx.Task(t, agentID, testutil.Cols{
			"runtime_id": runtime, "issue_id": issue, "status": "completed",
			"started_at": created, "completed_at": created, "created_at": created,
			"session_id": session, "work_dir": cwd, "durable_work_dir": durablePath,
			"branch_name": branch,
		})
	}
	addHistory(otherRuntime, issueID, "/wrong/runtime", "wrong", "now() - interval '3 hours'")
	addHistory(runtimeID, otherIssue, "/wrong/issue", "wrong", "now() - interval '3 hours'")
	first := addHistory(runtimeID, issueID, repo, "agent/old-name", "now() - interval '2 hours'")
	addHistory(runtimeID, issueID, repo, branch, "now() - interval '1 hour'")
	fields := testutil.Cols{"runtime_id": runtimeID, "issue_id": issueID, "priority": 1000}
	wantSession := session
	if fresh {
		fields["trigger_comment_id"] = dbfx.Comment(t, issueID, "/fresh\n\nReview this change")
		wantSession = ""
	}
	dbfx.Task(t, agentID, fields)

	req := newOwnerDaemonRequest(http.MethodPost, "/api/daemon/runtimes/"+runtimeID+"/claim", nil)
	req = testutil.WithURLParams(req, "runtimeId", runtimeID)
	req.Header.Set("X-Client-Capabilities", protocol.DaemonCapabilityLocalWorktreeV1)
	var resp struct {
		Task *AgentTaskResponse `json:"task"`
	}
	testutil.Call(t, testHandler.ClaimTaskByRuntime, req).Want(http.StatusOK).JSON(&resp)
	if resp.Task == nil || resp.Task.PriorSessionID != wantSession || resp.Task.PriorWorkDir != cwd {
		t.Fatalf("claim did not select the expected session/cwd pair: %+v", resp.Task)
	}
	if fresh && (!resp.Task.FreshConversation || resp.Task.TriggerCommentContent != "Review this change" || resp.Task.NewCommentsSince != "") {
		t.Fatalf("unexpected fresh brief: %+v", resp.Task)
	}
	want := protocol.LocalWorktreeResumeSource{RootTaskID: first, LocalPath: repo, Branch: branch}
	if source := resp.Task.LocalWorktreeResumeSource; source == nil || *source != want {
		t.Fatalf("resume source = %+v, want %+v", source, want)
	}
}
