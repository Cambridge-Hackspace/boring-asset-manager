package store

import (
	"strings"
	"testing"
	"time"
)

// The day a warranty or a contract is announced on is the space's day
// (#424). At two in the morning UTC on 1 April it is still 31 March in
// New York: a warranty ending the 31st has not ended, and a contract
// ending the 31st ends today.
func TestScheduledNoticesGoByTheSpacesDay(t *testing.T) {
	st := setupTestStore(t)
	defer st.Close()
	now := time.Date(2027, 4, 1, 2, 0, 0, 0, time.UTC)
	if _, err := st.CreateAssetWithPurchase("Drill", nil, nil, nil, nil, "", &PurchaseInput{WarrantyEnd: "2027-03-31"}); err != nil {
		t.Fatal(err)
	}
	acme, err := st.CreateVendor(VendorInput{Name: "Acme"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateContract(ContractInput{VendorID: acme.ID, Kind: "lease", Name: "Lease", EndDate: "2027-03-31"}); err != nil {
		t.Fatal(err)
	}
	// In UTC the 31st is over: nothing is announced.
	if n, err := st.RecordExpiringWarranties(now, 30); err != nil || n != 0 {
		t.Fatalf("UTC, warranty: %d %v", n, err)
	}
	if n, err := st.RecordContractReminders(now, 30); err != nil || n != 0 {
		t.Fatalf("UTC, contract: %d %v", n, err)
	}
	if _, err := st.SetTimeZone("America/New_York"); err != nil {
		t.Fatal(err)
	}
	if n, err := st.RecordExpiringWarranties(now, 30); err != nil || n != 1 {
		t.Errorf("New York, warranty: %d %v", n, err)
	}
	if _, err := st.RecordContractReminders(now, 30); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(remindersOf(t, st), " "); !strings.Contains(got, "contract.expired:Lease@2027-03-31") {
		t.Errorf("New York, contract: %s", got)
	}
}
