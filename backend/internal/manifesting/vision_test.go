package manifesting_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Fabverse0/viastra/backend/internal/manifesting"
)

const visionPath = "/api/vision-items"

func (p *person) envision(t *testing.T, body string) string {
	t.Helper()
	return p.create(t, visionPath, body)
}

func (p *person) wantBoard(t *testing.T, query string, want ...string) {
	t.Helper()
	body := decode[struct{ Items []manifesting.VisionItem }](t, p.send(t, http.MethodGet, visionPath+query, "", 200))
	if body.Items == nil {
		t.Fatal("items must be an array")
	}
	got := make([]string, 0, len(want))
	for _, item := range body.Items {
		got = append(got, item.Title)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s: titles = %q, want %q", query, got, want)
	}
}

func order(ids ...string) string {
	return `{"ids":["` + strings.Join(ids, `","`) + `"]}`
}

func TestVisionItemFields(t *testing.T) {
	a := newApp(t)
	p, other := a.signIn(t, "owner"), a.signIn(t, "other")
	p.wantBoard(t, "")
	id := p.envision(t, `{"title":" House ","description":"**Near** the sea","areaId":"`+p.area+`","imageUrl":"https://img.example/a.jpg"}`)
	path := visionPath + "/" + id
	got := decode[manifesting.VisionItem](t, p.send(t, http.MethodGet, path, "", 200))
	if got.Title != "House" || got.Description != "**Near** the sea" || got.AreaID.String() != p.area ||
		got.ImageURL.String != "https://img.example/a.jpg" || got.ArchivedAt != nil {
		t.Fatalf("item = %+v", got)
	}
	p.envision(t, `{"title":"Plain"}`)
	p.wantBoard(t, "?areaId="+p.area, "House")
	cleared := decode[manifesting.VisionItem](t, p.patch(t, path, `{"areaId":null,"imageUrl":null}`))
	if cleared.AreaID.Valid || cleared.ImageURL.Valid || cleared.Title != "House" {
		t.Fatalf("cleared = %+v", cleared)
	}
	if same := decode[manifesting.VisionItem](t, p.patch(t, path, `{}`)); !same.UpdatedAt.Equal(cleared.UpdatedAt) {
		t.Fatal("an empty edit changed the item")
	}

	for body, want := range map[string]struct {
		status int
		code   string
	}{
		`"title":" "`:                                  {422, "invalid_title"},
		`"description":"\u0000"`:                       {422, "invalid_description"},
		`"areaId":"nope"`:                              {422, "invalid_area_id"},
		`"areaId":"` + missingID + `"`:                 {404, "not_found"},
		`"areaId":"` + other.area + `"`:                {404, "not_found"},
		`"imageUrl":"data:image/png;base64,AA"`:        {422, "invalid_image_url"},
		`"imageUrl":"file:///c:/a.png"`:                {422, "invalid_image_url"},
		`"imageUrl":"https://me:secret@img.example/a"`: {422, "invalid_image_url"},
		`"imageUrl":"//img.example/a.png"`:             {422, "invalid_image_url"},
		`"imageUrl":5`:                                 {400, "invalid_json"},
		`"position":1`:                                 {400, "invalid_json"},
	} {
		p.refuse(t, http.MethodPatch, path, `{`+body+`}`, want.status, want.code)
		if want.code != "invalid_title" {
			body = `"title":"x",` + body
		}
		p.refuse(t, http.MethodPost, visionPath, `{`+body+`}`, want.status, want.code)
	}
	p.refuse(t, http.MethodGet, visionPath+"?areaId=nope", "", 422, "invalid_area_id")
	p.refuse(t, http.MethodGet, visionPath+"?archived=1", "", 422, "invalid_archived")
	for _, target := range []string{path, visionPath + "/" + missingID, visionPath + "/nope"} {
		other.refuse(t, http.MethodGet, target, "", 404, "not_found")
		other.refuse(t, http.MethodPatch, target, `{"title":"stolen"}`, 404, "not_found")
	}
	other.wantBoard(t, "?areaId="+p.area)

	// A stored link to an area that was archived later does not block an edit.
	second := p.create(t, "/api/areas", `{"name":"Second","color":"blue","icon":"circle"}`)
	p.patch(t, path, `{"areaId":"`+second+`"}`)
	p.patch(t, "/api/areas/"+second, `{"archived":true}`)
	p.patch(t, path, `{"title":"Kept","areaId":"`+second+`"}`)
	p.refuse(t, http.MethodPost, visionPath, `{"title":"x","areaId":"`+second+`"}`, 409, "area_archived")
	p.wantBoard(t, "", "Kept", "Plain")
}

func TestVisionBoardOrder(t *testing.T) {
	a := newApp(t)
	p, other := a.signIn(t, "owner"), a.signIn(t, "other")
	foreign := other.envision(t, `{"title":"Foreign"}`)
	ids := map[string]string{}
	for _, title := range []string{"A", "B", "C"} {
		ids[title] = p.envision(t, `{"title":"`+title+`"}`)
	}
	p.wantBoard(t, "", "A", "B", "C")
	p.send(t, http.MethodPut, visionPath+"/order", order(ids["C"], ids["A"], ids["B"]), 204)
	p.wantBoard(t, "", "C", "A", "B")
	for _, body := range []string{
		order(ids["A"], ids["B"]), order(ids["A"], ids["B"], ids["B"]), order(ids["A"], ids["B"], foreign),
		order(ids["A"], ids["B"], ids["C"], foreign), order(ids["A"], ids["B"], "nope"), `{"ids":[]}`,
	} {
		p.refuse(t, http.MethodPut, visionPath+"/order", body, 409, "order_outdated")
	}
	for _, body := range []string{`{}`, `{"ids":null}`, `{"ids":[null]}`} {
		p.refuse(t, http.MethodPut, visionPath+"/order", body, 400, "invalid_json")
	}
	p.wantBoard(t, "", "C", "A", "B")

	p.patch(t, visionPath+"/"+ids["C"], `{"archived":true}`)
	p.wantBoard(t, "", "A", "B")
	p.wantBoard(t, "?archived=true", "C")
	p.send(t, http.MethodPut, visionPath+"/order", order(ids["B"], ids["A"]), 204)
	p.patch(t, visionPath+"/"+ids["C"], `{"archived":false}`)
	p.wantBoard(t, "", "B", "A", "C")
	// Restoring one that was never archived keeps its place.
	p.patch(t, visionPath+"/"+ids["B"], `{"archived":false}`)
	p.wantBoard(t, "", "B", "A", "C")
}
