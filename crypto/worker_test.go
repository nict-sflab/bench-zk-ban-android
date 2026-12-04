package crypto

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	zkban "github.com/akakou/zk-ban"
	"github.com/akakou/zk-ban-system/core/signer"
	"github.com/akakou/zk-ban-system/utils"
	"github.com/akakou/zk-ban-system/utils/codec"
	"github.com/akakou/zk-ban/witness"
)

func TestWorkerPeriodCount(t *testing.T) {
	path := t.TempDir()
	// Match the production cache envelope, including the ignored identity hash.
	snapshot := struct {
		Key   [32]byte
		State signer.SyncState
	}{State: signer.SyncState{Cache: map[int64]map[uint64]*zkban.SyncProof{
		10: {1: {}, 2: {}},
		20: {1: {}},
	}}}
	encoded, err := codec.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "sync-cache.gob"), encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	periods, err := WorkerPeriodCount(path)
	if err != nil || periods != 2 {
		t.Fatalf("T must count distinct periods, not proof versions: T=%d, err=%v", periods, err)
	}
}

func TestSynchronizeWorkerClock(t *testing.T) {
	previousPeriod, previousUnit := utils.Period, utils.PeriodUnit
	t.Cleanup(func() { utils.Period, utils.PeriodUnit = previousPeriod, previousUnit })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", time.Unix(120000, 0).UTC().Format(http.TimeFormat))
		w.Write([]byte("public key"))
	}))
	defer server.Close()
	utils.PeriodUnit = 120 * time.Second
	if _, err := SynchronizeWorkerClock(server.URL); err != nil {
		t.Fatal(err)
	}
	if period := utils.Period(); period != 1000 {
		t.Fatalf("period did not follow the GM clock: %d", period)
	}
}

func TestOfflineWorkerCredential(t *testing.T) {
	previousPeriod := utils.Period
	utils.Period = func() int64 { return 1000 }
	t.Cleanup(func() { utils.Period = previousPeriod })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/debug/issue-credential" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		days, err := strconv.ParseInt(r.URL.Query().Get("D"), 10, 64)
		if err != nil {
			t.Error(err)
		}
		encoded, err := codec.Marshal(signer.State{Period: 1000 - days,
			Credential: &witness.Credential{Signature: []byte{1}}})
		if err != nil {
			t.Error(err)
		}
		w.Write(encoded)
	}))
	defer server.Close()
	for _, days := range []int64{1, 90} {
		encoded, err := RequestOfflineWorkerCredential(server.URL, days)
		if err != nil {
			t.Fatal(err)
		}
		period, err := WorkerCredentialPeriod(encoded)
		if err != nil || period != 1000-days {
			t.Fatalf("D=%d: period=%d, err=%v", days, period, err)
		}
	}
	if _, err := RequestOfflineWorkerCredential(server.URL, 0); err == nil {
		t.Fatal("accepted a current credential as an offline recovery sample")
	}
	utils.Period = func() int64 { return 1001 }
	if _, err := RequestOfflineWorkerCredential(server.URL, 90); err == nil {
		t.Fatal("accepted a credential whose actual age differs from the requested age")
	}
}

func TestWorkerCredentialPeriodActivatesPersistedNextCredential(t *testing.T) {
	previousPeriod := utils.Period
	utils.Period = func() int64 { return 1000 }
	t.Cleanup(func() { utils.Period = previousPeriod })
	encoded, err := codec.Marshal(signer.State{Period: 999,
		Credential:     &witness.Credential{Signature: []byte{1}},
		NextCredential: &witness.Credential{Signature: []byte{2}}})
	if err != nil {
		t.Fatal(err)
	}
	period, err := WorkerCredentialPeriod(encoded)
	if err != nil || period != 1000 {
		t.Fatalf("persisted recovery was not recognized: period=%d, err=%v", period, err)
	}
	if _, err := WorkerCredentialPeriod([]byte("invalid signer")); err == nil {
		t.Fatal("accepted corrupt credential data")
	}
}

func TestResetWorkerCache(t *testing.T) {
	path := t.TempDir()
	cache := filepath.Join(path, "sync-cache.gob")
	credential := filepath.Join(path, "credential")
	for _, file := range []string{cache, credential} {
		if err := os.WriteFile(file, []byte("previous sample"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := ResetWorkerCache(path); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(cache); !os.IsNotExist(err) {
			t.Fatalf("sync cache still exists: %v", err)
		}
		if _, err := os.Stat(credential); err != nil {
			t.Fatalf("credential was removed: %v", err)
		}
	}
}
