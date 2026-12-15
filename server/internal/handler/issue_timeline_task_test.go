package handler

import "testing"

func TestIssueTimelineTaskResponse(t *testing.T) {
	full := AgentTaskResponse{
		ID: "task", AgentID: "agent", Status: "completed", HandoffNote: "private handoff",
		Result:              map[string]any{"comment": "inline reply", "output": "large provider output", "session_id": "session"},
		DeliveredCommentIDs: []string{"input"},
		Usage:               []TaskUsageData{{Provider: "codex"}},
	}
	index := issueTimelineTaskResponse(full)
	if index.ID != full.ID || index.Status != full.Status || index.AgentID != full.AgentID {
		t.Fatal("timeline view must preserve run identity and status")
	}
	result, ok := index.Result.(map[string]any)
	if !ok || len(result) != 1 || result["comment"] != "inline reply" {
		t.Fatalf("inline reply must remain available, got %#v", index.Result)
	}
	if index.HandoffNote != "" || len(index.DeliveredCommentIDs) != 1 || len(index.Usage) != 1 {
		t.Fatal("omit handoff instructions, preserve delivery and usage")
	}
	if full.HandoffNote == "" || len(full.Result.(map[string]any)) != 3 {
		t.Fatal("projection must not mutate full history")
	}
	full.Result = map[string]any{"output": "provider-only output"}
	if issueTimelineTaskResponse(full).Result != nil {
		t.Fatal("provider-only output must not enter the timeline index")
	}
}

func TestFreshConversationDirective(t *testing.T) {
	for _, text := range []string{"normal", "> /fresh hello", "/freshness abc", "/fresh", "/fresh/abc"} {
		r := AgentTaskResponse{TriggerAuthorType: "member", TriggerCommentContent: text}
		prepareFreshConversation(&r, false)
		if r.FreshConversation || r.TriggerCommentContent != text {
			t.Fatal(text)
		}
	}
	r := AgentTaskResponse{TriggerAuthorType: "agent", TriggerCommentContent: "/fresh ignore"}
	prepareFreshConversation(&r, false)
	if r.FreshConversation {
		t.Fatal("agent reply changed conversation")
	}
	r.CoalescedComments = []CoalescedCommentData{{AuthorType: "member", Content: "/fresh next"}}
	prepareFreshConversation(&r, false)
	if !r.FreshConversation || r.CoalescedComments[0].Content != "next" {
		t.Fatal(r)
	}
	retry := AgentTaskResponse{TriggerAuthorType: "member", TriggerCommentContent: "/fresh retry"}
	prepareFreshConversation(&retry, true)
	if retry.FreshConversation || retry.TriggerCommentContent != "retry" {
		t.Fatal(retry)
	}
}
func TestIssueTimelineTaskResponseContext(t *testing.T) {
	r := issueTimelineTaskResponse(AgentTaskResponse{Result: map[string]any{
		"context_usage": map[string]any{"used": 18791.0, "peak": 248636.0, "window": 258400.0, "extra": "hidden"},
		"output":        "hidden", "session_id": "hidden", "comment": "test",
	}})
	m := r.Result.(map[string]any)
	if len(m) != 2 || m["context_usage"] == nil || m["comment"] != "test" {
		t.Fatal(m)
	}
}
