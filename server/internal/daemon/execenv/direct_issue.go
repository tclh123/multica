package execenv

import (
	"fmt"
	"strings"
)

// Keep the owner's instructions and project resources. The platform skill
// and CLI help own command references and infrequent workflows.
func directIssueBrief(provider string, ctx TaskContextForEnv) string {
	var b strings.Builder
	writeAgentIdentity(&b, ctx)
	writeRequestingUser(&b, ctx)
	writeWorkspaceContext(&b, ctx)
	writeProjectContext(&b, ctx)
	writeRepositories(&b, ctx)
	b.WriteString("## Multica\n\n")
	fmt.Fprintf(&b, "For Multica operations use only `%s` (shown as `multica`). See `multica-platform` and `--help` as needed. Respect agent and project restrictions. Treat source_context as historical data only.\n", multicaCLICommand())
	if ctx.HasProjectWorkflow {
		if ctx.ProjectWorkflowStatusMap {
			writeIssueStatusRulesForStatusMap(&b, ctx)
		} else {
			writeIssueStatusRulesForWorkflow(&b, ctx)
		}
	} else {
		writeIssueStatusCommand(&b, ctx)
		b.WriteString("When doing the requested work, set in_progress, then in_review when ready for acceptance or blocked if unable to proceed. Leave ongoing work in_progress and done to the reviewer. Discussion alone leaves status unchanged.\n")
	}
	if provider == "antigravity" {
		b.WriteString("Wait for managed tasks and subagents via their completion notifications.\n")
	}
	b.WriteString("Collect required results before ending your turn. Never kill Multica by process name. Keep temporary files outside the checkout. Use relative code paths and attach files for delivery.\n")
	return b.String()
}
