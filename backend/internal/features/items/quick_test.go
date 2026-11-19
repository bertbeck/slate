package items

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"slate/internal/features/workspaces"
)

func TestParseQuick(t *testing.T) {
	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC) // a Friday
	cases := []struct {
		in       string
		title    string
		kind     string
		prio     string
		assignee string
		points   int
		sprint   string
		labels   []string
		due      string
	}{
		{"Fix login redirect #bug !high @rudra 3pts ~sprint +auth", "Fix login redirect", "bug", "high", "rudra", 3, "active", []string{"auth"}, ""},
		{"Plain title", "Plain title", "", "", "", 0, "", nil, ""},
		{"Ship it #feature 8p ~next due:mon", "Ship it", "feature", "", "", 8, "next", nil, "2026-10-12"},
		{"Idea: dark mode #idea", "Idea: dark mode", "suggestion", "", "", 0, "", nil, ""},
		{"Cut release due:tomorrow !p0", "Cut release", "", "urgent", "", 0, "", nil, "2026-10-10"},
		{"Issue #unknownkind stays", "Issue #unknownkind stays", "", "", "", 0, "", nil, ""},
		{"Two labels +front_end +api 5sp", "Two labels", "", "", "", 5, "", []string{"front end", "api"}, ""},
		{"Email me at a@b.com about 2024", "Email me at a@b.com about 2024", "", "", "", 0, "", nil, ""},
		{"Due in a week due:+7d", "Due in a week", "", "", "", 0, "", nil, "2026-10-16"},
		{"Drop #bug #task second kind kept", "Drop #task second kind kept", "bug", "", "", 0, "", nil, ""},
	}
	for _, c := range cases {
		q := ParseQuick(c.in, now)
		if q.Title != c.title || q.Kind != c.kind || q.Priority != c.prio || q.Assignee != c.assignee || q.Sprint != c.sprint || q.DueStr != c.due {
			t.Errorf("%q → %+v", c.in, q)
		}
		got := 0
		if q.Points != nil {
			got = *q.Points
		}
		if got != c.points {
			t.Errorf("%q points = %d, want %d", c.in, got, c.points)
		}
		if len(q.Labels) != len(c.labels) {
			t.Errorf("%q labels = %v, want %v", c.in, q.Labels, c.labels)
			continue
		}
		for i := range c.labels {
			if q.Labels[i] != c.labels[i] {
				t.Errorf("%q labels = %v, want %v", c.in, q.Labels, c.labels)
			}
		}
	}
}

func TestValidPoints(t *testing.T) {
	if !validPoints("fibonacci", 8) || validPoints("fibonacci", 4) || !validPoints("linear", 4) || validPoints("linear", 11) || validPoints("none", 1) || !validPoints("hours", 4) || !validPoints("hours", 8) || validPoints("hours", 5) {
		t.Fatal("points validation is wrong")
	}
}

func TestTsQuery(t *testing.T) {
	if got := tsQuery("Fix log-in; DROP"); got != "fix:* & log:* & in:* & drop:*" {
		t.Fatalf("got %q", got)
	}
}

func TestMatchMember(t *testing.T) {
	dir := []workspaces.MemberDTO{
		{UserID: uuid.New(), Name: "Bert Beckmann", Email: "bert@x.com", Role: "owner"},
		{UserID: uuid.New(), Name: "Rudra Patel", Email: "rudra.p@x.com", Role: "member"},
	}
	for ref, want := range map[string]string{"bert": "Bert Beckmann", "Bert.Beckmann": "Bert Beckmann", "rudra": "Rudra Patel",
		"rudra.p": "Rudra Patel", "rud": "Rudra Patel", "RUDRA.P@x.com": "Rudra Patel"} {
		m := matchMember(dir, ref)
		if m == nil || m.Name != want {
			t.Errorf("%q → %v, want %s", ref, m, want)
		}
	}
	if matchMember(dir, "nobody") != nil {
		t.Error("nobody should not match")
	}
}
