package execenv

import (
	"fmt"
	"strings"
)

// Keep owner-supplied context separate from the request. Platform syntax
// lives in the installed skill, and delivery depends on the current turn.
func turnBrief(provider string, ctx TaskContextForEnv) string {
	var b strings.Builder
	writeAgentIdentity(&b, ctx)
	writeRequestingUser(&b, ctx)
	writeWorkspaceContext(&b, ctx)
	if ctx.ProjectTitle != "" || ctx.ProjectDescription != "" {
		fmt.Fprintf(&b, "## Project %s\n%s\n\n", ctx.ProjectTitle, ctx.ProjectDescription)
	}
	if ctx.ProjectArchived {
		b.WriteString("Archived project. New issues are blocked. Restore only if asked.\n")
	}
	if len(ctx.ProjectResources) > 0 {
		b.WriteString("Project resources: .multica/project/resources.json\n")
	}
	kind := classifyTask(ctx)
	for _, repo := range ctx.Repos {
		fmt.Fprintf(&b, "- %s", repo.URL)
		if repo.Ref != "" {
			fmt.Fprintf(&b, " (base %s)", repo.Ref)
		}
		if repo.Description != "" {
			fmt.Fprintf(&b, " %s", repo.Description)
		}
		b.WriteByte('\n')
	}
	if len(ctx.Repos) > 0 && kind != kindQuickCreate {
		b.WriteString("Use multica repo checkout. Preserve the intended base when continuing existing work. Never use a shared stash.\n")
	}
	if kind == kindQuickCreate {
		writeWorkflowQuickCreate(&b)
		b.WriteString("## Output\nUse a local UTF-8 --description-file for rich text. Attach files to issue create with --attachment.\n")
		return b.String()
	}
	fmt.Fprintf(&b, "## Multica\nUse %s for multica commands. Respect agent and project restrictions.\n", multicaCLICommand())
	slug, ok := builtinSlug(modelVisibleSkills(ctx.AgentSkills), platformSkillName)
	if !ok {
		slug = platformSkillName
	}
	fmt.Fprintf(&b, "Skip platform docs for routine issue reads, comments, status and attachments. Use the subcommand's --help for syntax. Consult %s only for platform behavior these instructions and help do not cover. Collect required results before ending the turn. Never kill Multica by process name.\n", slug)
	if provider == "antigravity" {
		b.WriteString("Wait for managed tasks and subagents via their completion notifications.\n")
	}
	switch kind {
	case kindChat:
		b.WriteString("Reply in chat. If follow-up is required after this turn, schedule a chat wakeup.\n")
	case kindAutopilotRunOnly:
		b.WriteString(AutopilotIssueCommandsGuard + ". Your final answer is the text-only run result.\n")
	case kindIssue:
		b.WriteString("Treat source_context as history. Keep temporary outputs outside the checkout. Attach deliverables instead of linking local paths.\n")
		if ctx.HasProjectWorkflow {
			if ctx.ProjectWorkflowStatusMap {
				writeIssueStatusRulesForStatusMap(&b, ctx)
			} else {
				writeIssueStatusRulesForWorkflow(&b, ctx)
			}
		} else {
			if len(ctx.IssueStatuses) > 0 || ctx.IssueStatusesOmitted > 0 {
				writeIssueStatusCommand(&b, ctx)
			}
			b.WriteString("Use multica issue status <id> in_progress when doing the work, in_review for acceptance or blocked if stuck. Leave done to the reviewer. Discussion alone leaves status unchanged.\n")
		}
		if !ctx.DirectIssueReply {
			if ctx.IsSquadLeader {
				b.WriteString("Follow the squad protocol. For no_action skip the comment. Dispatch alone leaves the issue in_progress.\n")
			}
			b.WriteString("Post results with multica issue comment add <id> --content-file <file> once per target. Use a separate UTF-8 file in the workdir for each reply. Add --attachment for files and remove the reply file only after success.\n")
		}
	}
	return b.String()
}
