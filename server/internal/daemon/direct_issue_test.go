package daemon

import (
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/daemon/execenv"
)

func TestDirectIssueReply(t *testing.T) {
	body := "Why are images missing?\n\nKeep the examples."
	task := Task{IssueID: "issue", ThreadName: "Images", IssueDescription: &body, Agent: &AgentData{CustomArgs: []string{"--multica-antigravity-acp"}}}
	for _, provider := range []string{"codex", "antigravity", "dsh"} {
		if !directIssueReply(task, provider) {
			t.Fatalf("%s not enabled", provider)
		}
	}
	opt := func(o *promptOpts) { o.directIssueReply = true }
	prompt := BuildPrompt(task, "codex", opt, WithWorktreeBranch("agent/task", "abc"))
	if !strings.HasPrefix(prompt, "Images\n\n"+body) || !strings.Contains(prompt, "final answer here automatically") || !strings.Contains(prompt, "agent/task") || !strings.Contains(prompt, "abc") {
		t.Fatal(prompt)
	}
	task.TriggerCommentID = "reply"
	task.TriggerCommentContent = "Please explain the cause."
	task.TriggerAuthorType = "member"
	task.PriorSessionID = "prev"
	task.IssueStateDeltaKnown = true
	task.IssueStatus = "in_review"
	task.NewCommentsDeltaKnown = true
	prompt = BuildPrompt(task, "codex", opt)
	if !strings.HasPrefix(prompt, task.TriggerCommentContent) || !strings.Contains(prompt, "multica attachment upload <path>") || strings.Contains(prompt, "comment add") || strings.Contains(prompt, "--parent") || strings.Contains(prompt, "reply.md") || strings.Contains(prompt, "issue get") || strings.Contains(prompt, "issue comment list") {
		t.Fatal(prompt)
	}
	task.PriorSessionResumeUnavailable = true
	if cold := BuildPrompt(task, "codex", opt); !strings.Contains(cold, "issue get issue") || !strings.Contains(cold, "--thread reply") {
		t.Fatal(cold)
	}
	task.CoalescedComments = []CoalescedCommentData{{ID: "other", ThreadID: "other"}}
	if directIssueReply(task, "codex") {
		t.Fatal("multiple threads need explicit routing")
	}
	for _, other := range []Task{{IssueID: "i", WakeupID: "w"}, {ChatSessionID: "chat"}, {IssueID: "i", LeaderRoleResolved: true, IsLeaderTask: true}} {
		if directIssueReply(other, "codex") {
			t.Fatalf("unexpected direct reply: %+v", other)
		}
	}
}

func TestDirectIssueBrief(t *testing.T) {
	ctx := execenv.TaskContextForEnv{IssueID: "issue", AgentID: "agent", AgentName: "agent", AgentInstructions: "Agent rule", WorkspaceContext: "Workspace rule", ProjectID: "project", ProjectDescription: "Project rule"}
	dir := t.TempDir()
	before, err := execenv.InjectRuntimeConfig(dir, "codex", ctx)
	if err != nil {
		t.Fatal(err)
	}
	ctx.BriefInPrompt = true
	ctx.DirectIssueReply = true
	brief, err := execenv.InjectRuntimeConfig(dir, "codex", ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Multica brief, bytes: %d -> %d", len(before), len(brief))
	if len(brief)*3 >= len(before) {
		t.Fatal("unexpectedly large brief")
	}
	for _, s := range []string{"Agent rule", "Workspace rule", "Project rule", "in_progress", "in_review", "multica-platform", "MULTICA_CLI_PATH"} {
		if !strings.Contains(brief, s) {
			t.Fatalf("missing %s", s)
		}
	}
	for _, s := range []string{"reply.md", "state the outcome", "comment add", "coding agent", "Every issue turn", "Available Commands"} {
		if strings.Contains(brief, s) {
			t.Fatalf("unwanted instruction: %s", s)
		}
	}
}
