package api

import (
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/flows"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/kiosk"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// terminal is bam kiosk's terminal, as a test sits at it: what it draws,
// a screen at a time, and what is typed.
type terminal struct {
	t      *testing.T
	frames chan string
	keys   *io.PipeWriter
	done   chan error
	stop   context.CancelFunc
	once   sync.Once
}

// frameWriter passes each screen drawn, which is one write, to the test.
type frameWriter struct{ frames chan string }

func (w frameWriter) Write(p []byte) (int, error) {
	w.frames <- string(p)
	return len(p), nil
}

// sitAt runs a kiosk against a served BAM!, as whoever the Authorization
// header is, on a screen 80 by 24 with a clear the test can see.
func sitAt(t *testing.T, srv *Server, authorization string, o kiosk.Options) *terminal {
	t.Helper()
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return sitAtURL(t, ts.URL, authorization, o)
}

func sitAtURL(t *testing.T, base, authorization string, o kiosk.Options) *terminal {
	t.Helper()
	r, w := io.Pipe()
	term := &terminal{t: t, frames: make(chan string, 64), keys: w, done: make(chan error, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	term.stop = cancel
	k := &kiosk.Kiosk{
		Client:  &kiosk.Client{Base: base, Authorization: authorization},
		Screen:  &kiosk.Screen{Out: frameWriter{term.frames}, Width: 80, Height: 24, Clear: "\f"},
		Input:   kiosk.NewInput(r, nil),
		Options: o,
	}
	go func() { term.done <- k.Run(ctx) }()
	t.Cleanup(term.leave)
	return term
}

// leave ends the kiosk, as the terminal going away does.
func (term *terminal) leave() {
	term.once.Do(func() {
		term.keys.Close()
		select {
		case <-term.done:
		case <-time.After(10 * time.Second):
			term.t.Error("the kiosk did not end when its terminal went away")
		}
		term.stop()
	})
}

// screen waits for the next screen drawn, and gives it without its clear.
func (term *terminal) screen() string {
	term.t.Helper()
	select {
	case f := <-term.frames:
		if !strings.HasPrefix(f, "\f") {
			term.t.Fatalf("a screen was drawn without clearing the one before:\n%s", f)
		}
		return strings.TrimPrefix(f, "\f")
	case <-time.After(15 * time.Second):
		term.t.Fatal("the kiosk drew nothing")
		return ""
	}
}

// types types a line, and gives the screen drawn in answer.
func (term *terminal) types(line string) string {
	term.t.Helper()
	if _, err := io.WriteString(term.keys, line+"\n"); err != nil {
		term.t.Fatal(err)
	}
	return term.screen()
}

// shows fails unless a screen has each of these, in this order.
func shows(t *testing.T, screen string, want ...string) {
	t.Helper()
	at := 0
	for _, w := range want {
		i := strings.Index(screen[at:], w)
		if i < 0 {
			t.Fatalf("the screen does not show %q (after what came before it):\n%s", w, screen)
		}
		at += i + len(w)
	}
}

// deskToken is a person's own API token, as bam kiosk --token-env
// presents it.
func deskToken(t *testing.T, srv *Server, userID string) string {
	t.Helper()
	_, secret, err := srv.store.CreatePersonalToken(userID, "At a desk", nil)
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + secret
}

// The home screen, pinned as it is drawn at 80 by 24: who the kiosk is,
// the flows it may run by number, each with its line of instructions, and
// one line that takes what is typed or scanned.
func TestTheKiosksHomeScreen(t *testing.T) {
	w := newWoodShop(t)
	w.leaveAndCollect(t)
	leave, err := w.srv.store.GetFlow("leave")
	if err != nil {
		t.Fatal(err)
	}
	leave.Definition.Description = "Leave something here, with your name on it."
	if _, err := w.srv.store.UpdateFlow(leave.ID, store.FlowInput{Slug: leave.Slug, Name: leave.Name, Enabled: true, Definition: leave.Definition}); err != nil {
		t.Fatal(err)
	}
	// A flow that needs a camera, and one that only searches: each is
	// said to need a browser, and has no number.
	w.saveFlow(t, "photo", "Leave it, with a photo", flows.Definition{Version: flows.Version, CategoryIDs: []string{w.short.ID}, Steps: []flows.Step{
		{ID: "about", Kind: flows.KindForm, Questions: []flows.Question{{Key: "photo", Label: "A photo", Type: flows.QuestionPhoto, Required: true}}},
		{ID: "set", Kind: flows.KindSetFields, Fields: []flows.FieldValue{{Field: "owner", Value: "{user}"}}, Photo: "{photo}"},
		{ID: "file", Kind: flows.KindCreate, Name: "Board"},
		{ID: "done", Kind: flows.KindDone},
	}})
	w.saveFlow(t, "look", "Look something up", flows.Definition{Version: flows.Version, CategoryIDs: []string{w.short.ID}, Steps: []flows.Step{{ID: "search", Kind: flows.KindSearch}}})

	term := sitAt(t, w.srv, deskToken(t, w.srv, w.sam.ID), kiosk.Options{})
	got := term.screen()
	want := "BAM!" + strings.Repeat(" ", 73) + "Sam\n" +
		strings.Repeat("-", 80) + "\n" +
		"Scan something, or type a number and press Enter.\n" +
		"\n" +
		"   1  Collect it\n" +
		"   2  Leave something: Leave something here, with your name on it.\n" +
		"\n" +
		"Leave it, with a photo needs a photo: run it in a browser.\n" +
		"\n" +
		"Look something up needs a search page: open it in a browser.\n" +
		"\n" +
		"> "
	if got != want {
		t.Errorf("the home screen:\n%s\nwant:\n%s", got, want)
	}
	for i, line := range strings.Split(got, "\n") {
		if len([]rune(line)) > 80 {
			t.Errorf("line %d is %d wide", i+1, len([]rune(line)))
		}
	}
	if n := strings.Count(got, "\n") + 1; n > 24 {
		t.Errorf("the home screen is %d rows", n)
	}
	// Enter alone, and a number that is no flow's, start nothing.
	if again := term.types(""); again != want {
		t.Errorf("after Enter alone:\n%s", again)
	}
	shows(t, term.types("9"), "Not found", "Nothing here has the code 9.")
}

// A paired machine holding the kiosk job runs a flow from the terminal, as
// itself: it leaves something, with each answer held to what its question
// takes before the next is asked; and what it filed is found again by
// scanning it, which offers the flow that starts from it and no other.
func TestTheKioskLeavesAndCollectsAsAMachine(t *testing.T) {
	w := newWoodShop(t)
	srv, st := w.srv, w.srv.store
	w.withGrain(t)
	leave := w.saveFlow(t, "leave", "Leave something", flows.Definition{Version: flows.Version, CategoryIDs: []string{w.short.ID, w.long.ID}, Steps: []flows.Step{
		{ID: "kind", Kind: flows.KindChooseCategory, Title: "What are you leaving?"},
		{ID: "about", Kind: flows.KindForm, Title: "About it", Questions: []flows.Question{
			{Key: "name", Label: "What is it?", Required: true},
			{Key: "whose", Label: "Whose is it?", Default: "{user}", Required: true, Help: "So we know who to ask."},
			{Key: "boards", Label: "How many boards?", Type: flows.QuestionNumber},
			{Key: "back", Label: "Back by", Type: flows.QuestionDate},
			{Key: "wood", Label: "Which wood?", Type: flows.QuestionChoice, Options: []flows.Option{{Value: "oak", Label: "Oak"}, {Value: "pine", Label: "Pine"}}},
			{Key: "fragile", Label: "Fragile?", Type: flows.QuestionYesNo, Default: "no"},
			{Key: "photo", Label: "A photo", Type: flows.QuestionPhoto},
		}},
		{ID: "confirm", Kind: flows.KindConfirm, Title: "Is this right?"},
		{ID: "set", Kind: flows.KindSetFields, Fields: []flows.FieldValue{{Field: "owner", Value: "{whose}"}, {Field: "grain", Value: "{wood}"}}},
		{ID: "file", Kind: flows.KindCreate, Name: "{name}"},
		{ID: "done", Kind: flows.KindDone, Title: "Filed", Text: "Put {asset}'s label on it."},
	}})
	w.saveFlow(t, "collect", "Collect it", flows.Definition{Version: flows.Version, CategoryIDs: []string{w.short.ID, w.long.ID}, Steps: []flows.Step{
		{ID: "find", Kind: flows.KindFind, FindBy: []string{flows.FindScan, flows.FindList}, FiledBy: leave.ID},
		{ID: "gone", Kind: flows.KindChange, Changes: []flows.Change{{Kind: flows.ChangeArchive}}},
		{ID: "done", Kind: flows.KindDone},
	}})
	id, credential := pairedMachine(t, srv, "wood-shop")
	if rec := giveKiosk(t, srv, sessionCookie(t, srv, w.admin.ID), id, w.members.ID, w.scope.ID); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	term := sitAt(t, srv, kiosk.MachineScheme+" "+credential, kiosk.Options{})
	shows(t, term.screen(), "BAM!", "wood-shop\n", "   1  Collect it", "   2  Leave something", "> ")

	// Choosing a category: by its number, and nothing else.
	shows(t, term.types("2"), "Leave something", "step 1 of 3", "What are you leaving?", "   1  Short boards", "   2  Long boards", "Type a number. > ")
	shows(t, term.types("7"), "! Type the number of one of these.", "   1  Short boards")
	// The form, a question at a time; one needed says so.
	shows(t, term.types("1"), "step 2 of 3", "About it", "What is it?", "\n\n > ")
	shows(t, term.types(""), "What is it?", "! This one is needed.")
	// Its default is the kiosk's name, kept by Enter alone or typed over.
	shows(t, term.types("Oak"), "Whose is it?", "So we know who to ask.", "[wood-shop] > ")
	shows(t, term.types(""), "How many boards?", "A number > ")
	shows(t, term.types("two"), "How many boards?", "! How many boards? is a number.")
	shows(t, term.types("2"), "Back by", "A date, as 2026-10-30 > ")
	shows(t, term.types("Friday"), "! Back by is a date, as 2026-10-30.")
	shows(t, term.types("2027-01-08"), "Which wood?", "   1  Oak", "   2  Pine", "Type a number > ")
	shows(t, term.types("teak"), "! Type the number of one of these.")
	shows(t, term.types("2"), "Fragile?", "y or n [no] > ")
	shows(t, term.types("maybe"), "! Type y or n.")
	// The photo is not asked for: a terminal takes none, and it is not
	// required. Confirm says what will happen.
	confirm := term.types("")
	shows(t, confirm, "step 3 of 3", "Is this right?", "File Oak in Short boards.", "Press Enter to go on, or Esc and Enter to give up. ")
	if strings.Contains(confirm, "photo") {
		t.Errorf("the photo was asked for:\n%s", confirm)
	}
	done := term.types("")
	shows(t, done, "Leave something", "wood-shop\n", "Filed", "Put Oak's label on it.", "Filed Oak in Short boards.", "Press Enter for the next person. ")
	all, _ := st.ListAssets(w.short.ID, "")
	// Enter alone kept each default: the kiosk's name, and no.
	if len(all) != 1 || all[0].Asset.Name != "Oak" || all[0].FieldValues["owner"] != "wood-shop" || all[0].FieldValues["grain"] != "pine" {
		t.Fatalf("filed: %+v", all)
	}
	oak := all[0]
	if _, err := st.UpdateAsset(oak.Asset.ID, oak.Asset.Name, nil, []models.AssetGeneratorKey{{GeneratorType: "code128", AssignedCode: "WM-0001"}}, nil); err != nil {
		t.Fatal(err)
	}

	// Back at the home screen, its label is scanned: what it is, and the
	// one flow that starts from it.
	shows(t, term.types(""), "Scan something, or type a number")
	found := term.types("WM-0001")
	shows(t, found, "Oak", "In Short boards", "Code: WM-0001", "Grain: pine", "Owner: wood-shop", "   1  Collect it", "Type a number, scan something else, or press Enter to go back. > ")
	if strings.Contains(found, "Leave something") {
		t.Errorf("a flow that does not start from it is offered:\n%s", found)
	}
	// A number that is none of its flows' is the next thing looked up,
	// and starts nothing.
	shows(t, term.types("5"), "Not found", "Nothing here has the code 5.")
	shows(t, term.types(""), "Scan something, or type a number")
	if a, _ := st.GetAssetByID(oak.Asset.ID); a.Asset.ArchivedAt != nil {
		t.Fatal("a number that is no flow's collected it")
	}
	shows(t, term.types("WM-0001"), "Oak", "   1  Collect it")
	shows(t, term.types("1"), "Collect it", "Archived Oak.", "Press Enter for the next person. ")
	if a, _ := st.GetAssetByID(oak.Asset.ID); a.Asset.ArchivedAt == nil {
		t.Error("collected at the kiosk, it is not archived")
	}
	// History says the kiosk did both, through each flow.
	events, _ := st.EventsSince(time.Now().Add(-time.Hour), 1000)
	said := map[string]bool{}
	for _, e := range events {
		if a := e.Payload.Actor; a != nil && e.Payload.Asset != nil && e.Payload.Asset.ID == oak.Asset.ID && a.Machine && a.Name == "wood-shop" {
			said[a.Via] = true
		}
	}
	if !said["flow “Leave something”"] || !said["flow “Collect it”"] {
		t.Errorf("history says the kiosk acted via %v", said)
	}
}

// Scanning what is none of the kiosk's flows' business shows what it is,
// and offers nothing; a code nothing has says so; a scanned address of an
// asset on this server is that asset, and another server's is not.
func TestTheKioskOffersOnlyTheFlowsTheServerLists(t *testing.T) {
	w := newWoodShop(t)
	srv, st := w.srv, w.srv.store
	w.leaveAndCollect(t)
	// Everything Sam may see: the wood shop, and, here, the kitchen too.
	all, _ := st.CreateRole(store.RoleInput{Name: "Everywhere", Permissions: []string{rbac.PermAssetsRead, rbac.PermAssetsScan, rbac.PermFlowsRun, rbac.PermAssetsWrite, rbac.PermAssetsDelete}})
	if err := st.SetUserRoleAssignments(w.sam.ID, []models.RoleAssignment{{RoleID: all.ID}}); err != nil {
		t.Fatal(err)
	}
	kettle, _ := st.CreateAsset("Kettle", []string{w.kitchen.ID}, []models.AssetGeneratorKey{{GeneratorType: "qr", AssignedCode: "K-1"}}, nil)
	if _, _, err := st.SetAssetCondition(kettle.Asset.ID, "needs_maintenance", "Leaks"); err != nil {
		t.Fatal(err)
	}
	// A board in the wood shop that no flow filed: Collect it does not
	// start from it either.
	board, _ := st.CreateAsset("Walnut", []string{w.short.ID}, []models.AssetGeneratorKey{{GeneratorType: "qr", AssignedCode: "W-1"}}, map[string]string{"owner": "Alex"})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	term := sitAtURL(t, ts.URL, deskToken(t, srv, w.sam.ID), kiosk.Options{})
	shows(t, term.screen(), "   1  Collect it")

	found := term.types("K-1")
	shows(t, found, "Kettle", "In Kitchen", "Condition: needs maintenance (Leaks)", "Code: K-1", "Scan something else, or press Enter to go back. > ")
	if strings.Contains(found, "   1  ") || strings.Contains(found, "Type a number") {
		t.Errorf("a flow is offered on what is none of theirs:\n%s", found)
	}
	// A number typed there is the next thing looked up, and starts nothing.
	shows(t, term.types("1"), "Not found", "Nothing here has the code 1.")
	shows(t, term.types(""), "Scan something, or type a number")
	// The next thing scanned is looked up from where it was shown.
	shows(t, term.types("K-1"), "Kettle")
	walnut := term.types("W-1")
	shows(t, walnut, "Walnut", "Owner: Alex", "Scan something else, or press Enter to go back. > ")
	if strings.Contains(walnut, "Collect it") {
		t.Errorf("Collect it is offered on what no flow filed:\n%s", walnut)
	}
	shows(t, term.types(""), "Scan something, or type a number")
	shows(t, term.types("NOPE-1"), "Not found", "Nothing here has the code NOPE-1.", "Press Enter. ")
	shows(t, term.types(""), "Scan something, or type a number")

	// A label that carries the asset's address: this server's is the asset.
	shows(t, term.types(ts.URL+"/assets/"+kettle.Asset.ID), "Kettle", "In Kitchen")
	shows(t, term.types(ts.URL+"/scan/"+board.Asset.ID), "Walnut")
	// Another server's is nothing here.
	shows(t, term.types("https://bam.elsewhere.org/assets/"+kettle.Asset.ID), "Not found")
	shows(t, term.types(""), "Scan something, or type a number")

	// Nothing was changed by any of it.
	if a, _ := st.GetAssetByID(kettle.Asset.ID); a.Asset.ArchivedAt != nil || a.Asset.ConditionNote != "Leaks" {
		t.Errorf("the kettle changed: %+v", a.Asset)
	}
	if b, _ := st.GetAssetByID(board.Asset.ID); b.Asset.ArchivedAt != nil || b.FieldValues["owner"] != "Alex" {
		t.Errorf("the board changed: %+v", b)
	}
}

// Left alone, a run under way is given up and the home screen returns,
// for the next person; Esc gives one up at once; and a refusal is shown
// as the server gave it, with the run still on its step.
func TestTheKioskGivesUpARunLeftAlone(t *testing.T) {
	w := newWoodShop(t)
	srv, st := w.srv, w.srv.store
	w.leaveAndCollect(t)
	runs := func() int {
		var n int
		if err := st.QueryRow("SELECT COUNT(*) FROM flow_runs").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	term := sitAt(t, srv, deskToken(t, srv, w.sam.ID), kiosk.Options{Idle: 400 * time.Millisecond})
	shows(t, term.screen(), "   2  Leave something")
	shows(t, term.types("2"), "What is it?")
	if runs() != 1 {
		t.Fatalf("%d runs under way, want the one just begun", runs())
	}
	// Nothing typed: the home screen comes back by itself, cleared.
	started := time.Now()
	home := term.screen()
	shows(t, home, "Scan something, or type a number", "   2  Leave something", "> ")
	if strings.Contains(home, "What is it?") || time.Since(started) < 300*time.Millisecond {
		t.Errorf("after %s:\n%s", time.Since(started), home)
	}
	if runs() != 0 {
		t.Errorf("%d runs left under way by a kiosk left alone", runs())
	}
	// Esc, then Enter: given up at once.
	shows(t, term.types("2"), "What is it?")
	shows(t, term.types("\x1b"), "Scan something, or type a number")
	if runs() != 0 {
		t.Errorf("%d runs left under way after Esc", runs())
	}
	// A refusal is shown as the server gave it, and the run stays on its
	// step: a code that finds nothing the flow may collect.
	shows(t, term.types("1"), "Collect it", "Scan it. > ")
	refused := term.types("NOPE-9")
	shows(t, refused, "Collect it", "! ", "NOPE-9", "Scan it. > ")
	if runs() != 1 {
		t.Errorf("%d runs under way after a refusal, want the one still on its step", runs())
	}
	shows(t, term.types("\x1b"), "Scan something, or type a number")
	if runs() != 0 {
		t.Errorf("%d runs left under way", runs())
	}
}

// With BAM! not answering, the kiosk says so and keeps asking, and shows
// the home screen once it answers.
func TestTheKioskWaitsForAServerThatIsNotAnswering(t *testing.T) {
	w := newWoodShop(t)
	w.leaveAndCollect(t)
	ts := httptest.NewUnstartedServer(w.srv.Handler())
	base := "http://" + ts.Listener.Addr().String()
	// Nothing is serving yet: connections are taken and never answered,
	// so the kiosk's request fails as one to a dead server does.
	client := kiosk.Client{Base: "http://127.0.0.1:1"}
	if _, err := client.Me(context.Background()); err == nil || !strings.Contains(err.Error(), kiosk.ErrUnreachable.Error()) {
		t.Fatalf("asking a server that is not there: %v", err)
	}
	term := sitAtURL(t, "http://127.0.0.1:1", deskToken(t, w.srv, w.sam.ID), kiosk.Options{Retry: 50 * time.Millisecond})
	shows(t, term.screen(), "BAM! is not answering at http://127.0.0.1:1. Trying again shortly.")
	shows(t, term.screen(), "BAM! is not answering")
	term.leave()
	ts.Start()
	t.Cleanup(ts.Close)
	back := sitAtURL(t, base, deskToken(t, w.srv, w.sam.ID), kiosk.Options{})
	shows(t, back.screen(), "Scan something, or type a number")
}

// At the terminal a Find takes a number from its list, or some of a name
// where it may search, which narrows the list; and a Link takes the same,
// any number of times, with something new filed by name, and Enter when
// done.
func TestTheKioskFindsFromAListAndLinks(t *testing.T) {
	k := newKitRoom(t)
	srv, st := k.srv, k.srv.store
	if _, err := st.CreateAsset("Plank", []string{k.short.ID}, nil, map[string]string{"owner": "Sam"}); err != nil {
		t.Fatal(err)
	}
	k.saveFlow(t, "kit", "Add to a kit", flows.Definition{Version: flows.Version, CategoryIDs: []string{k.wood.ID}, Steps: []flows.Step{
		{ID: "find", Kind: flows.KindFind, Title: "What are you putting away?", FindBy: []string{flows.FindList, flows.FindSearch}},
		{ID: "link", Kind: flows.KindLink, Title: "What does it need?", RelationType: k.needs, Outgoing: true, Repeat: true,
			Find: &flows.LinkFind{FindBy: []string{flows.FindList}, Categories: []string{k.kits.ID}}, AllowCreate: true, CreateCategory: k.kits.ID},
		{ID: "done", Kind: flows.KindDone, Text: "{asset} needs {linked}."},
	}})
	// Sam may file kits too, to add one not listed.
	term := sitAt(t, srv, deskToken(t, srv, k.sam.ID), kiosk.Options{})
	shows(t, term.screen(), "   1  Add to a kit")
	find := term.types("1")
	shows(t, find, "Add to a kit", "What are you putting away?", "   1  ", "   2  ", "Type a number, or type some of its name. > ")
	// Some of its name narrows the list to it; nothing by a name says so.
	shows(t, term.types("zebra"), "! Nothing here is named zebra.")
	narrowed := term.types("boa")
	shows(t, narrowed, "   1  Board")
	if strings.Contains(narrowed, "Plank") {
		t.Errorf("the list was not narrowed:\n%s", narrowed)
	}
	link := term.types("1")
	shows(t, link, "What does it need?", "Board depends on:", "Type a number. Or type + and a name, to add it to Kits. Press Enter when done. > ")
	// One linked, it is listed, and the step stays for another, offering
	// what is left.
	linked := term.types(numberOf(t, link, "Kit 2"))
	shows(t, linked, "Board depends on:", "  - Kit 2", "Kit 1")
	if strings.Contains(linked[strings.Index(linked, "  - Kit 2")+9:], "Kit 2") {
		t.Errorf("what is linked is still offered:\n%s", linked)
	}
	shows(t, term.types("+"), "! Type + and its name.")
	shows(t, term.types("+ Kit 3"), "  - Kit 2", "  - Kit 3")
	shows(t, term.types("9"), "! Type the number of one of these.")
	done := term.types("")
	shows(t, done, "Board needs Kit 2, Kit 3.", "Press Enter for the next person. ")
	if got := k.linksOf(t, k.board.Asset.ID, k.needs); len(got) != 2 {
		t.Errorf("the board is linked to %v, want Kit 2 and the new Kit 3", got)
	}
	if kits, _ := st.ListAssets(k.kits.ID, ""); len(kits) != 3 {
		t.Errorf("%d kits, want the two there were and the one added", len(kits))
	}
}

// numberOf is the number a screen lists something under.
func numberOf(t *testing.T, screen, name string) string {
	t.Helper()
	for _, line := range strings.Split(screen, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.HasSuffix(line, "  "+name) {
			return fields[0]
		}
	}
	t.Fatalf("the screen lists nothing as %q:\n%s", name, screen)
	return ""
}
