package handler

import "testing"

func TestTaskCreatorMayPush(t *testing.T) {
	matching := &AttributionUser{ID: "creator"}
	other := &AttributionUser{ID: "different"}
	for _, tc := range []struct {
		name string
		attr *TaskAttribution
		want bool
	}{
		{"creator", &TaskAttribution{Source: "direct_human", Precise: true, Originator: matching}, true},
		{"other member", &TaskAttribution{Source: "direct_human", Precise: true, Originator: other}, false},
		{"imprecise", &TaskAttribution{Source: "direct_human", Originator: matching}, false},
		{"delegated", &TaskAttribution{Source: "delegation", Precise: true, Originator: matching}, false},
		{"unset", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := taskCreatorMayPush("creator", tc.attr); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
