package daemon

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/multica-ai/multica/server/pkg/agent"
)

func TestTerminalReportContextUsage(t *testing.T) {
	sample := agent.ContextUsage{Used: 200, Window: 1000, Peak: 800}
	record, err := persistedTerminalReport(terminalTaskReport{taskID: "id", kind: terminalTaskReportComplete, contextUsage: &sample}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(record)
	var stored persistedTerminalTaskReport
	if err = json.Unmarshal(b, &stored); err != nil {
		t.Fatal(err)
	}
	r, err := stored.terminalReport()
	if err != nil || r.contextUsage == nil || *r.contextUsage != sample {
		t.Fatal(r, err)
	}
}
