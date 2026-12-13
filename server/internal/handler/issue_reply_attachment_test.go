package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/events"
	"github.com/multica-ai/multica/server/internal/testutil"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

func TestIssueReplyAttachments(t *testing.T) {
	if testPool == nil {
		t.Skip("test database not available")
	}
	orig := testHandler.Storage
	testHandler.Storage = &mockStorage{}
	defer func() { testHandler.Storage = orig }()
	agent := dbfx.Agent(t, "Reply files", testRuntimeID)
	issue := dbfx.Issue(t, "Reply files")
	parent := dbfx.Comment(t, issue, "Please show the result")
	task := func() string {
		return dbfx.Task(t, agent, testutil.Cols{"runtime_id": testRuntimeID, "status": "running", "issue_id": issue, "started_at": testutil.Raw("now()"), "trigger_comment_id": parent})
	}
	upload := func(id string) string {
		t.Helper()
		w := uploadWithTaskID(t, agent, id, id)
		if w.Code != http.StatusOK {
			t.Fatalf("upload: %d %s", w.Code, w.Body.String())
		}
		var file AttachmentResponse
		if err := json.Unmarshal(w.Body.Bytes(), &file); err != nil {
			t.Fatal(err)
		}
		if file.ID == "" || file.IssueID != nil || file.CommentID != nil || file.ChatSessionID != nil {
			t.Fatalf("not a draft: %+v", file)
		}
		dbfx.Cleanup(t, "DELETE FROM attachment WHERE id=$1", file.ID)
		return file.ID
	}
	complete := func(id, body string) {
		t.Helper()
		output, _ := json.Marshal(protocol.TaskCompletedPayload{Output: body, NativeAnswer: true})
		if _, err := testHandler.TaskService.CompleteTask(t.Context(), parseUUID(id), output, "", "", "", false, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	id := task()
	first, second := upload(id), upload(id)
	var count int
	dbfx.QueryRow(t, "select count(*) from comment where source_task_id=$1", id).Scan(&count)
	if count != 0 {
		t.Fatal("upload published a comment")
	}
	req := withURLParam(asUser(newRequest(http.MethodGet, "/api/attachments/"+first, nil), testUserID), "id", first)
	testutil.Call(t, testHandler.GetAttachmentForDownload, req).Want(http.StatusNotFound)
	body := "## Result\n\n" + strings.Repeat("hello ", 1800) + "\n\n`a\\nb`"
	var live []CommentResponse
	testHandler.TaskService.Bus.Subscribe(protocol.EventCommentCreated, func(e events.Event) {
		if e.ActorID != agent {
			return
		}
		data, _ := json.Marshal(e.Payload)
		var event struct {
			Comment CommentResponse `json:"comment"`
		}
		if json.Unmarshal(data, &event) == nil && event.Comment.IssueID == issue {
			live = append(live, event.Comment)
		}
	})
	complete(id, body)
	complete(id, "duplicate")
	if len(live) != 1 || live[0].Content != body || len(live[0].Attachments) != 2 || live[0].Attachments[0].ID != first || live[0].Attachments[1].ID != second {
		t.Fatalf("unexpected live reply, events=%d", len(live))
	}
	dbfx.QueryRow(t, `SELECT count(*) FROM attachment a JOIN comment c ON c.id=a.comment_id AND c.issue_id=a.issue_id
 WHERE c.source_task_id=$1 AND c.parent_id=$2 AND c.content=$3 AND a.task_id IS NULL AND a.id IN ($4,$5)`, id, parent, body, first, second).Scan(&count)
	if count != 2 {
		t.Fatalf("bound %d of 2 files", count)
	}
	if w := uploadWithTaskID(t, agent, id, id); w.Code != http.StatusBadRequest {
		t.Fatalf("upload after completion: %d", w.Code)
	}

	assigned := createHandlerTestTaskForAgentOnIssue(t, agent, issue)
	upload(assigned)
	upload(assigned)
	complete(assigned, "The two previews are attached.")
	dbfx.QueryRow(t, `SELECT count(*) FROM attachment a JOIN comment c ON c.id=a.comment_id
	    WHERE c.source_task_id=$1 AND c.parent_id IS NULL AND c.content=$2`, assigned, "The two previews are attached.").Scan(&count)
	if count != 2 {
		t.Fatal("missing top-level attachments")
	}

	manual := task()
	upload(manual)
	dbfx.Comment(t, issue, "Already delivered", testutil.Cols{"source_task_id": manual, "author_type": "agent", "author_id": agent, "parent_id": parent})
	complete(manual, "duplicate")
	dbfx.QueryRow(t, "SELECT count(*) FROM comment WHERE source_task_id=$1", manual).Scan(&count)
	if count != 1 {
		t.Fatal("manual reply duplicated")
	}

	failed := task()
	orphan := upload(failed)
	if _, err := testHandler.TaskService.FailTask(t.Context(), parseUUID(failed), "failed", "", "", "", "", false, "", ""); err != nil {
		t.Fatal(err)
	}
	next := task()
	upload(next)
	complete(next, "")
	dbfx.QueryRow(t, `SELECT count(*) FROM attachment a JOIN comment c ON c.id=a.comment_id WHERE c.source_task_id=$1 AND a.id<>$2`, next, orphan).Scan(&count)
	if count != 1 {
		t.Fatal("missing file-only reply")
	}
	dbfx.QueryRow(t, "select count(*) from attachment where id=$1 and comment_id is null and issue_id is null", orphan).Scan(&count)
	if count != 1 {
		t.Fatal("failed run leaked its draft")
	}
}
