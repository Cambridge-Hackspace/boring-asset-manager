package notify

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// newYork is a zone west of UTC, written out here and not taken from the
// store, so an instant early in UTC's day is the day before in it.
func newYork(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// An instant is said in the space's zone (#424): a loan due at two in the
// morning UTC was due the evening before in Cambridge, Massachusetts. In
// the space's own zone the day carries no "(UTC)".
func TestANotificationSaysAnInstantInTheSpacesZone(t *testing.T) {
	loc := newYork(t)
	due := time.Date(2026, 10, 14, 2, 0, 0, 0, time.UTC)
	overdue := Notification{Location: loc, Event: models.Event{Kind: models.EventAssetOverdue, Payload: models.EventPayload{
		Asset: &models.EventAsset{ID: "a1", Name: "Drill"}, Trigger: models.TriggerSchedule,
		Borrower: &models.EventActor{ID: "u1", Name: "Bo"}, DueAt: &due,
	}}}
	if got := discordPayload(overdue).Embeds[0].Description; got != "Lent to Bo, due back 13 October 2026." {
		t.Errorf("overdue: %q", got)
	}
	review := Notification{Location: loc, Event: models.Event{Kind: models.EventAssetReviewDue, Payload: models.EventPayload{
		Asset: &models.EventAsset{ID: "a1", Name: "Saw"}, Trigger: models.TriggerSchedule, DueAt: &due,
	}}}
	if got := discordPayload(review).Embeds[0].Description; !strings.Contains(got, "by 13 October 2026.") {
		t.Errorf("review due: %q", got)
	}
	until := time.Date(2026, 7, 2, 1, 15, 0, 0, time.UTC)
	held := Notification{Location: loc, Event: models.Event{Kind: models.EventAuthThrottled, Payload: models.EventPayload{
		Trigger: models.TriggerThreshold, Throttle: &models.EventThrottle{Kind: models.ThrottleAccount, User: &models.EventActor{ID: "u1", Name: "Ada"}, Until: until},
	}}}
	if got := discordPayload(held).Embeds[0].Description; !strings.Contains(got, "waits until 21:15 on 1 July 2026 (EDT),") {
		t.Errorf("held back: %q", got)
	}
}

// A date written as a date is no instant, and is said as written whatever
// the zone: a warranty ending 31 March does not end on the 30th west of
// UTC. This is what stops the zone being put on every date in a message.
func TestANotificationSaysAWrittenDateAsWritten(t *testing.T) {
	loc := newYork(t)
	day := time.Date(2027, 3, 31, 0, 0, 0, 0, time.UTC)
	warranty := Notification{Location: loc, Event: models.Event{Kind: models.EventWarrantyExpiring, Payload: models.EventPayload{
		Asset: &models.EventAsset{ID: "a1", Name: "Drill"}, Trigger: models.TriggerSchedule, DueAt: &day,
	}}}
	if got := discordPayload(warranty).Embeds[0].Description; got != "Its warranty ends on 31 March 2027." {
		t.Errorf("warranty: %q", got)
	}
	left := Notification{Location: loc, Event: models.Event{Kind: models.EventFlowOverdue, Payload: models.EventPayload{
		Asset: &models.EventAsset{ID: "a1", Name: "Oak"}, Trigger: models.TriggerSchedule, Flow: &models.EventFlow{Slug: "leave", Name: "Leave"}, DueAt: &day,
	}}}
	if got := discordPayload(left).Embeds[0].Description; got != "Left through Leave, to be collected by 31 March 2027." {
		t.Errorf("left: %q", got)
	}
	contract := Notification{Location: loc, Event: models.Event{Kind: models.EventContractExpiring, Payload: models.EventPayload{
		Trigger: models.TriggerSchedule, DueAt: &day,
		Contract: &models.EventContract{ID: "c1", Name: "Lease", Kind: "lease", EndDate: "2027-03-31"},
	}}}
	if got := discordPayload(contract).Embeds[0].Description; !strings.Contains(got, "31 March 2027") || strings.Contains(got, "30 March") {
		t.Errorf("contract: %q", got)
	}
}

// The worker gives each notification the zone the store holds.
func TestTheWorkerSendsInTheSpacesZone(t *testing.T) {
	f := newFixture(t)
	if _, err := f.st.SetTimeZone("America/New_York"); err != nil {
		t.Fatal(err)
	}
	f.channel(t, "low", true, models.EventRunningLow)
	f.flag(t, true)
	f.clock.catchUp()
	if n := f.runOnce(t, f.worker()); n != 1 || f.driver.count() != 1 {
		t.Fatalf("sent %d", n)
	}
	if got := f.driver.sent[0].Location; got == nil || got.String() != "America/New_York" {
		t.Errorf("sent in %v", got)
	}
}

// A loan reminder names its days in the space's zone.
func TestALoanReminderNamesDaysInTheSpacesZone(t *testing.T) {
	st := openStore(t)
	if _, err := st.SetTimeZone("America/New_York"); err != nil {
		t.Fatal(err)
	}
	// Two in the morning UTC, a few days on: the evening before in New York.
	day := time.Now().UTC().AddDate(0, 0, 3)
	due := time.Date(day.Year(), day.Month(), day.Day(), 2, 0, 0, 0, time.UTC)
	lendDrill(t, st, due)
	if err := st.SetLoanReminders(store.LoanReminderSettings{On: true, DaysBefore: 1, OverdueTimes: 1}); err != nil {
		t.Fatal(err)
	}
	mailer := &lockedMailer{}
	w := &Worker{Store: st, BaseURL: "https://bam.example/", Mailer: mailer, Now: func() time.Time { return due.Add(-time.Hour) }}
	if n, err := w.SendLoanReminders(context.Background()); err != nil || n != 1 {
		t.Fatalf("sent %d, %v", n, err)
	}
	want := "Drill is due back " + due.AddDate(0, 0, -1).Format("Monday, January 2, 2006")
	if got := mailer.subjects()[0]; got != want {
		t.Errorf("subject %q, want %q", got, want)
	}
}
