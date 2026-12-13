package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
	"github.com/multica-ai/multica/server/pkg/protocol"
	"github.com/multica-ai/multica/server/pkg/redact"
)

// Keep the same delivery and redaction rules with and without files.
func issueCompletionBody(ctx context.Context, q *db.Queries, task db.AgentTaskQueue, result []byte, hasFiles bool) (string, bool, error) {
	if HasWakeupCheckin(task) {
		return "", false, nil
	}
	noAction, err := HasSquadLeaderNoActionEvaluationForTask(ctx, q, task)
	if err != nil || noAction {
		return "", false, err
	}
	posted, err := q.HasAgentCommentedSince(ctx, db.HasAgentCommentedSinceParams{
		TaskID: task.ID, IssueID: task.IssueID, AuthorID: task.AgentID, Since: task.StartedAt,
	})
	if err != nil || posted {
		return "", false, err
	}
	var payload protocol.TaskCompletedPayload
	if err := json.Unmarshal(result, &payload); err != nil {
		return "", false, err
	}
	body := payload.Output
	if !payload.NativeAnswer {
		body = util.DecodeEscapedAgentOutput(body)
		if task.TriggerCommentID.Valid && isTrivialDoneOutput(body) {
			body = ""
		}
	}
	body = redact.Text(body)
	if !payload.NativeAnswer {
		body = truncateFallbackCommentBody(body, maxSynthesizedFallbackCommentRunes)
	}
	return body, body != "" || hasFiles, nil
}

type attachedIssueReply struct {
	issue   db.Issue
	created db.CreateCommentRow
	files   []db.Attachment
}

// Called inside the successful status transition. A failed binding rolls the
// transition back, so replaying the terminal report cannot duplicate a reply.
func writeAttachedIssueReply(ctx context.Context, q *db.Queries, t db.AgentTaskQueue, result []byte) (*attachedIssueReply, error) {
	ids, err := q.LockIssueReplyAttachments(ctx, db.LockIssueReplyAttachmentsParams{
		IssueID: t.IssueID, TaskID: t.ID, AgentID: t.AgentID,
	})
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	body, post, err := issueCompletionBody(ctx, q, t, result, true)
	if err != nil || !post {
		return nil, err
	}
	issue, err := q.GetIssue(ctx, t.IssueID)
	if err != nil {
		return nil, err
	}
	created, err := q.CreateComment(ctx, db.CreateCommentParams{
		ID: dbid.NewV7(), IssueID: issue.ID, WorkspaceID: issue.WorkspaceID,
		AuthorType: "agent", AuthorID: t.AgentID, Content: body, Type: "comment",
		ParentID: t.TriggerCommentID, SourceTaskID: t.ID,
	})
	if err != nil {
		return nil, err
	}
	count, err := q.BindIssueReplyAttachments(ctx, db.BindIssueReplyAttachmentsParams{
		IssueID: issue.ID, CommentID: created.ID, WorkspaceID: issue.WorkspaceID,
		TaskID: t.ID, AgentID: t.AgentID, AttachmentIds: ids,
	})
	if err != nil {
		return nil, err
	}
	if count != int64(len(ids)) {
		return nil, fmt.Errorf("bound %d of %d reply attachments", count, len(ids))
	}
	files, err := q.ListAttachmentsByComment(ctx, db.ListAttachmentsByCommentParams{
		WorkspaceID: issue.WorkspaceID, CommentID: created.ID,
	})
	if err != nil {
		return nil, err
	}
	return &attachedIssueReply{issue: issue, created: created, files: files}, nil
}
