package tabs

import (
	"testing"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/failures"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	connection, err := database.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	return NewService(connection)
}

func identifiersOf(tabs []Tab) []string {
	identifiers := []string{}
	for _, tab := range tabs {
		identifiers = append(identifiers, tab.Identifier)
	}
	return identifiers
}

func sameList(left []string, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func TestSaveAndLoadKeepsOrderAndDrafts(t *testing.T) {
	service := newTestService(t)
	tabs := []Tab{
		{Identifier: "c", Kind: KindRequest, CollectionIdentifier: "collection", RelativePath: "users/list.yml", Focused: true, ViewState: `{"pane":"body"}`, LastSendIdentifier: "send-1"},
		{Identifier: "a", Kind: KindScratch, ScratchIdentifier: "scratch-1", Preview: true},
		{Identifier: "b", Kind: KindCollection, CollectionIdentifier: "collection"},
	}
	if err := service.Save(tabs); err != nil {
		t.Fatal(err)
	}
	draft := domain.Request{Name: "List users", Method: "GET", URL: "https://example.com/users"}
	if err := service.SaveDraft("c", draft, "fingerprint-1"); err != nil {
		t.Fatal(err)
	}
	session, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !sameList(identifiersOf(session.Tabs), []string{"c", "a", "b"}) {
		t.Fatalf("tabs came back as %v", identifiersOf(session.Tabs))
	}
	if session.Tabs[0] != tabs[0] {
		t.Fatalf("first tab is %+v, expected %+v", session.Tabs[0], tabs[0])
	}
	if session.Tabs[1].ViewState != "{}" || !session.Tabs[1].Preview || session.Tabs[1].ScratchIdentifier != "scratch-1" {
		t.Fatalf("second tab is %+v", session.Tabs[1])
	}
	if len(session.Drafts) != 1 || session.Drafts[0].TabIdentifier != "c" || session.Drafts[0].BaseFingerprint != "fingerprint-1" ||
		session.Drafts[0].Request.URL != draft.URL || session.Drafts[0].Request.Name != draft.Name {
		t.Fatalf("drafts are %+v", session.Drafts)
	}

	// Reordering keeps the draft, and a second draft save replaces the first.
	if err := service.Save([]Tab{tabs[2], tabs[0], tabs[1]}); err != nil {
		t.Fatal(err)
	}
	draft.URL = "https://example.com/users?page=2"
	if err := service.SaveDraft("c", draft, "fingerprint-2"); err != nil {
		t.Fatal(err)
	}
	session, err = service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !sameList(identifiersOf(session.Tabs), []string{"b", "c", "a"}) {
		t.Fatalf("reordered tabs came back as %v", identifiersOf(session.Tabs))
	}
	if len(session.Drafts) != 1 || session.Drafts[0].Request.URL != draft.URL || session.Drafts[0].BaseFingerprint != "fingerprint-2" {
		t.Fatalf("drafts are %+v", session.Drafts)
	}

	if err := service.DiscardDraft("c"); err != nil {
		t.Fatal(err)
	}
	session, _ = service.Load()
	if len(session.Drafts) != 0 {
		t.Fatal("the discarded draft is still there")
	}
}

func TestDraftOfAnUnsavedTabCreatesTheTab(t *testing.T) {
	service := newTestService(t)
	if err := service.Save([]Tab{{Identifier: "first", Kind: KindRequest}}); err != nil {
		t.Fatal(err)
	}
	if err := service.SaveDraft("new", domain.Request{Name: "New"}, ""); err != nil {
		t.Fatal(err)
	}
	session, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !sameList(identifiersOf(session.Tabs), []string{"first", "new"}) || session.Tabs[1].Kind != KindRequest {
		t.Fatalf("tabs are %+v", session.Tabs)
	}
	if len(session.Drafts) != 1 || session.Drafts[0].TabIdentifier != "new" {
		t.Fatalf("drafts are %+v", session.Drafts)
	}
}

func TestClosedTabsLoseTheirDrafts(t *testing.T) {
	service := newTestService(t)
	if err := service.Save([]Tab{{Identifier: "kept", Kind: KindRequest}, {Identifier: "closed", Kind: KindRequest}}); err != nil {
		t.Fatal(err)
	}
	for _, identifier := range []string{"kept", "closed"} {
		if err := service.SaveDraft(identifier, domain.Request{Name: identifier}, "fingerprint"); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.Save([]Tab{{Identifier: "kept", Kind: KindRequest}}); err != nil {
		t.Fatal(err)
	}
	session, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !sameList(identifiersOf(session.Tabs), []string{"kept"}) {
		t.Fatalf("tabs are %v", identifiersOf(session.Tabs))
	}
	if len(session.Drafts) != 1 || session.Drafts[0].TabIdentifier != "kept" {
		t.Fatalf("drafts are %+v", session.Drafts)
	}
	if err := service.Save(nil); err != nil {
		t.Fatal(err)
	}
	session, _ = service.Load()
	if len(session.Tabs) != 0 || len(session.Drafts) != 0 {
		t.Fatalf("closing every tab left %+v", session)
	}
}

func TestScratchRequests(t *testing.T) {
	service := newTestService(t)
	request := domain.Request{Name: "Ping", Method: "GET", URL: "https://example.com/ping"}
	identifier, err := service.CreateScratch(request)
	if err != nil {
		t.Fatal(err)
	}
	if identifier == "" {
		t.Fatal("no identifier")
	}
	read, err := service.Scratch(identifier)
	if err != nil || read.URL != request.URL || read.Name != request.Name {
		t.Fatalf("read %+v, %v", read, err)
	}
	request.Method = "POST"
	if err := service.SaveScratch(identifier, request); err != nil {
		t.Fatal(err)
	}
	read, _ = service.Scratch(identifier)
	if read.Method != "POST" {
		t.Fatalf("the update was lost: %+v", read)
	}
	session, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(session.Scratch) != 1 || session.Scratch[0].Identifier != identifier || session.Scratch[0].Request.Method != "POST" {
		t.Fatalf("session scratch is %+v", session.Scratch)
	}
	if err := service.DeleteScratch(identifier); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Scratch(identifier); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("a deleted scratch request gives %v", err)
	}
}

func TestRenamePathFollowsFolders(t *testing.T) {
	service := newTestService(t)
	tabs := []Tab{
		{Identifier: "exact", Kind: KindRequest, CollectionIdentifier: "one", RelativePath: "users"},
		{Identifier: "inside", Kind: KindRequest, CollectionIdentifier: "one", RelativePath: "users/list.yml"},
		{Identifier: "deeper", Kind: KindRequest, CollectionIdentifier: "one", RelativePath: "users/admin/create.yml"},
		{Identifier: "lookalike", Kind: KindRequest, CollectionIdentifier: "one", RelativePath: "users-old/list.yml"},
		{Identifier: "other", Kind: KindRequest, CollectionIdentifier: "two", RelativePath: "users/list.yml"},
	}
	if err := service.Save(tabs); err != nil {
		t.Fatal(err)
	}
	service.RenamePath("one", "users", "people", "three")
	session, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string][2]string{
		"exact":     {"three", "people"},
		"inside":    {"three", "people/list.yml"},
		"deeper":    {"three", "people/admin/create.yml"},
		"lookalike": {"one", "users-old/list.yml"},
		"other":     {"two", "users/list.yml"},
	}
	for _, tab := range session.Tabs {
		want := expected[tab.Identifier]
		if tab.CollectionIdentifier != want[0] || tab.RelativePath != want[1] {
			t.Errorf("tab %s is at %s/%s, expected %s/%s", tab.Identifier, tab.CollectionIdentifier, tab.RelativePath, want[0], want[1])
		}
	}
}

func TestRenamePathTakesTheFolderNameLiterally(t *testing.T) {
	service := newTestService(t)
	tabs := []Tab{
		{Identifier: "match", Kind: KindRequest, CollectionIdentifier: "one", RelativePath: "a_b/list.yml"},
		{Identifier: "wildcard", Kind: KindRequest, CollectionIdentifier: "one", RelativePath: "aXb/list.yml"},
		{Identifier: "case", Kind: KindRequest, CollectionIdentifier: "one", RelativePath: "A_B/list.yml"},
		{Identifier: "accent", Kind: KindRequest, CollectionIdentifier: "one", RelativePath: "café/menu.yml"},
	}
	if err := service.Save(tabs); err != nil {
		t.Fatal(err)
	}
	service.RenamePath("one", "a_b", "renamed", "one")
	service.RenamePath("one", "café", "bistro", "one")
	session, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{"match": "renamed/list.yml", "wildcard": "aXb/list.yml", "case": "A_B/list.yml", "accent": "bistro/menu.yml"}
	for _, tab := range session.Tabs {
		if tab.RelativePath != expected[tab.Identifier] {
			t.Errorf("tab %s is at %s, expected %s", tab.Identifier, tab.RelativePath, expected[tab.Identifier])
		}
	}
}
