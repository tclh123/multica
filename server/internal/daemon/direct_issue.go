package daemon

import (
	"fmt"
	"strings"

	"github.com/multica-ai/multica/server/pkg/agent"
)

// File delivery and reply routing are independent. Even an explicit
// wakeup check-in or a multi-thread reply uses the task prompt here.
func usesTurnBrief(task Task, provider string) bool {
	return provider == "codex" || provider == "dsh" ||
		(provider == "antigravity" && task.Agent != nil && agent.AntigravityUsesACP(task.Agent.CustomArgs))
}

// A single completion can reply to one thread. Preserve the explicit CLI
// delivery contracts for fan-out, scheduled check-ins and leader decisions.
func directIssueReply(task Task, provider string) bool {
	if task.IssueID == "" || task.ChatSessionID != "" || task.QuickCreatePrompt != "" ||
		task.AutopilotRunID != "" || task.WakeupID != "" || taskIsSquadLeader(task) ||
		len(commentReplyThreads(task)) > 1 || (len(task.CoalescedCommentIDs) > 0 && len(task.CoalescedComments) == 0) {
		return false
	}
	return usesTurnBrief(task, provider)
}

func writeIssueContext(b *strings.Builder, task Task, resumed, direct bool) {
	id := task.IssueID
	fmt.Fprintf(b, "Multica %s", id)
	if task.IssueStatus != "" {
		fmt.Fprintf(b, " (%s)", task.IssueStatus)
	}
	b.WriteString("\n")
	// An unchanged resume already has the description, and a new assignment
	// may have received it inline. A cold follow-up still needs the issue.
	inline := task.TriggerCommentID == "" && task.IssueDescription != nil
	unchanged := resumed && task.IssueStateDeltaKnown && len(task.IssueChangedFields) == 0 && task.IssueStatus != ""
	if !inline && !unchanged {
		fmt.Fprintf(b, "Read `multica issue get %s --output json`.\n", id)
	} else if inline {
		fmt.Fprintf(b, "For attachments and metadata use `multica issue get %s --output json`.\n", id)
	}
	known := resumed && task.NewCommentsDeltaKnown
	if !known || task.NewCommentCount > 0 {
		flags := "--roots-only --summary"
		if known && task.NewCommentsSince != "" {
			flags = "--since " + task.NewCommentsSince
		}
		fmt.Fprintf(b, "Check `multica issue comment list %s %s --compact --output json` and expand relevant threads with `--thread <id> --tail 30`.\n", id, flags)
	}
	parent := ""
	if task.TriggerCommentID != "" {
		parent = " --parent " + task.TriggerCommentID
		if !resumed || task.TriggerCommentContent == "" {
			fmt.Fprintf(b, "Read the current thread with `multica issue comment list %s --thread %s --tail 30 --compact --output json`.\n", id, task.TriggerCommentID)
		}
	}
	if !direct {
		if targets := commentReplyThreads(task); len(targets) > 1 {
			b.WriteString("Reply separately to each thread. Use these targets for this turn only:\n")
			for _, target := range targets {
				fmt.Fprintf(b, "- Thread %s: --parent %s\n", target.ThreadID, target.ParentID)
			}
		} else if parent != "" {
			fmt.Fprintf(b, "Reply with%s.\n", parent)
		}
		return
	}
	b.WriteString("Reply directly. Multica posts your final answer here automatically. Do not post a separate comment. ")
	fmt.Fprintf(b, "Only for attachments, send the full reply once via `multica issue comment add %s%s --content-file <file> --attachment <path>` instead.\n", id, parent)
}
