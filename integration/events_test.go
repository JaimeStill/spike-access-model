//go:build integration

package integration_test

import (
	"testing"

	"github.com/JaimeStill/spike-access-model/events"
)

const follow = "warden events: "

func TestWarden_OnlyAServiceWideManagerFollowsTheEvents(t *testing.T) {
	w := openDemo(t)
	for _, caller := range []string{carol, hana, bob} {
		w.as(caller).refused(t, follow+"403 Forbidden: "+mayNotManage, "events", "--limit", "1")
		w.as(caller).refused(t, follow+"403 Forbidden: "+mayNotManage, "events", "--type", "spike.unit.created", "--after", "1:0", "--limit", "1")
	}
}

func TestWarden_AFollowFromACursorTheStreamDoesNotKnowIsRefused(t *testing.T) {
	w := openDemo(t)
	unknown := follow + "400 Bad Request: " + events.ErrUnknownCursor.Error() + ": "
	w.as(ivan).refused(t, unknown+`"1:0" was taken in a stream since recreated`, "events", "--after", "1:0", "--limit", "1")
	w.as(ivan).refused(t, unknown+`"nope" is not <created>:<sequence>`, "events", "--after", "nope", "--limit", "1")
	w.as(ivan).refused(t, unknown+`"01:0" is not <created>:<sequence>`, "events", "--type", "spike.unit.created", "--after", "01:0", "--limit", "1")
}
