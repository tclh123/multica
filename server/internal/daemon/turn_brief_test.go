package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/daemon/execenv"
)

func TestTurnBriefDelivery(t *testing.T) {
	for _, provider := range []string{"codex", "antigravity", "dsh"} {
		for _, mode := range []string{"reply", "wakeup", "multi", "leader", "chat", "autopilot", "quick"} {
			t.Run(provider+"/"+mode, func(t *testing.T) {
				task := issueSkillTask("user request")
				task.Agent.CustomArgs = []string{"--multica-antigravity-acp"}
				switch mode {
				case "wakeup":
					task.WakeupID = "alarm"
					task.HandoffNote = "keep checking"
				case "multi":
					task.CoalescedComments = []CoalescedCommentData{{ID: "earlier", ThreadID: "second", Content: "other request", AuthorType: "member"}}
				case "leader":
					task.LeaderRoleResolved = true
					task.IsLeaderTask = true
				case "chat", "quick", "autopilot":
					task.IssueID = ""
					task.TriggerCommentID = ""
					switch mode {
					case "chat":
						task.ChatSessionID = "chat"
						task.ChatMessage = "hello"
					case "quick":
						task.QuickCreatePrompt = "create this"
					case "autopilot":
						task.AutopilotRunID = "auto"
					}
				}
				ctx := execenv.TaskContextForEnv{
					BriefInPrompt: usesTurnBrief(task, provider), DirectIssueReply: directIssueReply(task, provider),
					IssueID: task.IssueID, AgentInstructions: "owner-rule",
					ProjectDescription: "project-rule", WorkspaceContext: "workspace-rule",
					ChatSessionID: task.ChatSessionID, AutopilotRunID: task.AutopilotRunID,
					QuickCreatePrompt: task.QuickCreatePrompt, IsSquadLeader: task.IsLeaderTask,
				}
				dir := t.TempDir()
				path := filepath.Join(dir, "AGENTS.md")
				const original = "repo rules\r\n"
				if mode != "chat" {
					if err := os.WriteFile(path, []byte(original), 0600); err != nil {
						t.Fatal(err)
					}
				}
				brief, err := execenv.InjectRuntimeConfig(dir, provider, ctx)
				if err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(path)
				if mode == "chat" {
					if !os.IsNotExist(err) {
						t.Fatal("file created")
					}
				} else if err != nil || string(data) != original {
					t.Fatal("repository rules modified")
				}
				prompt, _ := buildRuntimePrompt(task, provider, nil, func(o *promptOpts) { o.turnBrief = brief; o.directIssueReply = ctx.DirectIssueReply })
				for _, rule := range []string{"owner-rule", "workspace-rule", "project-rule", "MULTICA_CLI_PATH"} {
					if strings.Count(prompt, rule) != 1 {
						t.Fatalf("missing or repeated %q in %s", rule, prompt)
					}
				}
				if strings.Contains(prompt, "## Available Commands") || strings.Contains(prompt, "Every issue turn") || len(brief) > 2500 {
					t.Fatalf("unexpected catalog: %s", brief)
				}
				checks := map[string][]string{
					"reply":     {"user request", "final answer here automatically", "multica attachment upload <path>", "Skip platform docs for routine issue", "subcommand's --help", "Consult multica-platform only"},
					"wakeup":    {"[WAKEUP]", "--parent comment-trigger", "keep checking", "issue comment add"},
					"multi":     {"--parent earlier", "--parent comment-trigger", "other request"},
					"leader":    {"no_action"},
					"chat":      {"hello"},
					"quick":     {"exactly one", "Created <identifier-or-id>"},
					"autopilot": {execenv.AutopilotIssueCommandsGuard},
				}
				for _, s := range checks[mode] {
					if !strings.Contains(prompt, s) {
						t.Fatalf("missing %q: %s", s, prompt)
					}
				}
				if strings.Contains(prompt, "final answer here automatically") != (mode == "reply") {
					t.Fatal("wrong delivery mode")
				}
				r := buildContextReceipt(contextReceiptInput{Provider: provider, TaskCtx: ctx, RuntimeBrief: brief, Prompt: prompt, WorkDir: dir})
				if r.BriefDelivery != ReceiptDeliveryPrompt || r.PromptBytes+r.BriefBytes != len(prompt) || r.Sources[0].Load != ReceiptLoadDelivered || r.Sources[0].Path != "" {
					t.Fatal("wrong receipt")
				}
			})
		}
	}
	if usesTurnBrief(Task{}, "antigravity") || usesTurnBrief(Task{}, "claude") {
		t.Fatal("changed another adapter")
	}
}

func TestTurnBriefExplicitSkill(t *testing.T) {
	task := issueSkillTask("[/review](slash://skill/one) review")
	prompt, inv := buildRuntimePrompt(task, "codex", issueSkillDirs(t), func(o *promptOpts) { o.turnBrief = "owner-rule"; o.directIssueReply = true })
	if inv == nil || strings.Count(inv.Prompt, "owner-rule") != 1 || strings.Count(prompt, "owner-rule") != 1 || inv.FallbackPrompt() != prompt {
		t.Fatal("skill lost or repeated owner rules")
	}
}
