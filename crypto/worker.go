package crypto

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/akakou/zk-ban-system/core/signer"
	"github.com/akakou/zk-ban-system/utils"
	"github.com/akakou/zk-ban-system/utils/codec"
)

// WorkerPeriodCount reads T after timing has stopped. Each sample starts with
// an empty cache, so its distinct periods are exactly those synchronized.
func WorkerPeriodCount(cachePath string) (int64, error) {
	encoded, err := os.ReadFile(filepath.Join(cachePath, "sync-cache.gob"))
	if err != nil {
		return 0, err
	}
	var snapshot struct{ State signer.SyncState }
	if err := codec.Unmarshal(encoded, &snapshot); err != nil {
		return 0, err
	}
	return int64(len(snapshot.State.Cache)), nil
}

// SynchronizeWorkerClock aligns accelerated periods with the GM without
// changing the device clock. Duration measurements still use CLOCK_BOOTTIME.
func SynchronizeWorkerClock(gmURL string) (int64, error) {
	start := time.Now()
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Get(strings.TrimRight(gmURL, "/") + "/group-public-key")
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("GM clock: HTTP %d", response.StatusCode)
	}
	serverTime, err := http.ParseTime(response.Header.Get("Date"))
	if err != nil {
		return 0, fmt.Errorf("GM clock: %w", err)
	}
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		return 0, err
	}
	// HTTP Date has one-second precision; use the centre of that second.
	offset := serverTime.Add(500 * time.Millisecond).Sub(start.Add(time.Since(start) / 2))
	utils.Period = func() int64 {
		return time.Now().Add(offset).UnixNano() / int64(utils.PeriodUnit)
	}
	return offset.Milliseconds(), nil
}

// RequestOfflineWorkerCredential uses the debug GM's historical issuance API.
// One accelerated GM period represents one offline day in this experiment.
func RequestOfflineWorkerCredential(gmURL string, offlineDays int64) ([]byte, error) {
	if offlineDays != 1 && offlineDays != 90 {
		return nil, fmt.Errorf("offline days must be 1 or 90")
	}
	url := fmt.Sprintf("%s/debug/issue-credential?D=%d", strings.TrimRight(gmURL, "/"), offlineDays)
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Post(url, "application/octet-stream", nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("offline credential: HTTP %d", response.StatusCode)
	}
	encoded, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	period, err := WorkerCredentialPeriod(encoded)
	if err != nil {
		return nil, err
	}
	if actual := utils.Period() - period; actual != offlineDays {
		return nil, fmt.Errorf("expected %d offline periods, got %d; check GM clock and period_ms", offlineDays, actual)
	}
	return encoded, nil
}

// WorkerCredentialPeriod includes activation of an already-issued credential.
func WorkerCredentialPeriod(encoded []byte) (int64, error) {
	state, err := signer.LoadState(encoded, utils.Period())
	if err != nil {
		return 0, err
	}
	if state.Credential == nil || len(state.Credential.Signature) == 0 {
		return 0, errors.New("missing worker credential")
	}
	return state.Period, nil
}

// ResetWorkerCache prepares an independent sample before the worker is started.
// The production binding reloads its Sync state from this file on every call.
func ResetWorkerCache(cachePath string) error {
	if err := os.Remove(filepath.Join(cachePath, "sync-cache.gob")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	http.DefaultClient.CloseIdleConnections()
	return nil
}
