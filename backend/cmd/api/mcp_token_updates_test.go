package main

import (
	"fmt"
	"testing"
)

func TestMCPTokenPatchLeavesAreaRowsAloneWhenOmitted(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	area := a.add(session, "/api/areas", `{"name":"Work","icon":"circle","color":"blue"}`)
	id, _ := a.aiToken(session, aiAccess{kinds: []string{"notes"}, areas: []string{area}})
	ctx := t.Context()
	xmin := func() string {
		t.Helper()
		var revision string
		err := a.pool.QueryRow(ctx, `SELECT xmin::text FROM ai_token_areas
			WHERE token_id = $1 AND area_id = $2 AND user_id = (SELECT id FROM users WHERE google_id = 'owner')`, id, area).Scan(&revision)
		if err != nil {
			t.Fatal(err)
		}
		return revision
	}
	before := xmin()
	path := "/api/ai/tokens/" + id
	got := a.call("PATCH", path, session, `{"name":"Renamed"}`, 200)
	if fmt.Sprint(got["areaIds"]) != "["+area+"]" || xmin() != before {
		t.Fatal("a name-only patch rewrote the area's grant")
	}
	got = a.call("PATCH", path, session, `{"areaIds":[]}`, 200)
	if fmt.Sprint(got["areaIds"]) != "[]" {
		t.Fatal("explicitly clearing areaIds did not clear the grant")
	}
}
