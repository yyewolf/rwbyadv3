package bugs

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestReportFormSaysItIsPublic: the notice comes before anything to fill in,
// and both fields are still there under the names the handler reads.
func TestReportFormSaysItIsPublic(t *testing.T) {
	raw, err := json.Marshal(reportForm("bug"))
	if err != nil {
		t.Fatal(err)
	}
	form := string(raw)
	notice, title := strings.Index(form, publicNotice), strings.Index(form, `"custom_id":"title"`)
	if notice < 0 || title < 0 || notice > title {
		t.Errorf("the notice must come before the title field: %s", form)
	}
	if !strings.Contains(form, `"custom_id":"description"`) || !strings.Contains(form, modalBugId) {
		t.Errorf("the form lost a field or its id: %s", form)
	}
}

func TestIssueTitle(t *testing.T) {
	if got := issueTitle("bug", "the forge ate my card"); got != "New bug: the forge ate my card" {
		t.Errorf("got %q", got)
	}
}
