package manager

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/knadh/listmonk/models"
)

func TestPosition(t *testing.T) {
	type result struct {
		subID int
		sent  bool
	}

	for _, tt := range []struct {
		name    string
		queued  []int
		results []result
		want    int
	}{
		{"nothing_queued", nil, nil, 0},
		{"nothing_attempted", []int{10, 11}, nil, 0},
		{"rest_still_queued", []int{10, 11, 12}, []result{{10, true}, {11, true}}, 11},
		{"earlier_still_sending", []int{10, 11, 12}, []result{{10, true}, {12, true}}, 10},
		{"finished_out_of_order", []int{10, 11, 12}, []result{{12, true}, {11, true}, {10, true}}, 12},
		{"all_failed", []int{10, 11}, []result{{10, false}, {11, false}}, 0},
		{"failures_at_the_end", []int{10, 11, 12}, []result{{10, true}, {11, false}, {12, false}}, 10},
		{"failure_then_success", []int{10, 11, 12}, []result{{10, true}, {11, false}, {12, true}}, 12},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var p position
			for _, id := range tt.queued {
				p.add(id)
			}
			for _, r := range tt.results {
				p.finish(r.subID, r.sent)
			}
			if got := p.get(); got != tt.want {
				t.Errorf("checkpoint = %d, want %d", got, tt.want)
			}
		})
	}
}

// memStore is a store with one campaign, mirroring how the queries read and
// update its checkpoint, sent count and status.
type memStore struct {
	Store

	mut        sync.Mutex
	subs       []int
	checkpoint int
	sent       int
	status     string
}

func (s *memStore) NextCampaigns(ids, sent, lastSubIDs []int64) ([]*models.Campaign, error) {
	s.mut.Lock()
	defer s.mut.Unlock()
	for i := range ids {
		s.sent += int(sent[i])
		s.checkpoint = max(s.checkpoint, int(lastSubIDs[i]))
	}
	return nil, nil
}

func (s *memStore) NextSubscribers(_, afterID, limit int) ([]models.Subscriber, error) {
	s.mut.Lock()
	defer s.mut.Unlock()
	var out []models.Subscriber
	for _, id := range s.subs {
		if id > max(afterID, s.checkpoint) && len(out) < limit && s.status == models.CampaignStatusRunning {
			out = append(out, models.Subscriber{Base: models.Base{ID: id}})
		}
	}
	return out, nil
}

func (s *memStore) GetCampaign(int) (*models.Campaign, error) {
	s.mut.Lock()
	defer s.mut.Unlock()
	return &models.Campaign{Status: s.status}, nil
}

func (s *memStore) UpdateCampaignStatus(_ int, status string) error {
	s.mut.Lock()
	defer s.mut.Unlock()
	s.status = status
	return nil
}

func (s *memStore) UpdateCampaignCounts(_, _, sent, lastSubID int) error {
	s.mut.Lock()
	defer s.mut.Unlock()
	s.sent += sent
	if lastSubID >= 0 {
		s.checkpoint = lastSubID
	}
	return nil
}

func (s *memStore) state() (string, int, int) {
	s.mut.Lock()
	defer s.mut.Unlock()
	return s.status, s.checkpoint, s.sent
}

// memMessenger records who was sent to.
type memMessenger struct {
	mut  sync.Mutex
	sent map[int]int
	fail bool
}

func (m *memMessenger) Name() string { return "email" }
func (m *memMessenger) Flush() error { return nil }
func (m *memMessenger) Close() error { return nil }
func (m *memMessenger) Push(msg models.Message) error {
	m.mut.Lock()
	defer m.mut.Unlock()
	if m.fail {
		return errors.New("552 Message too big")
	}
	m.sent[msg.Subscriber.ID]++
	return nil
}

func (m *memMessenger) count() int {
	m.mut.Lock()
	defer m.mut.Unlock()
	return len(m.sent)
}

// startRun starts a new manager, as on app startup, and runs the campaign on it.
func startRun(t *testing.T, st *memStore, msgr *memMessenger, cfg Config) *Manager {
	t.Helper()
	cfg.Concurrency, cfg.MessageRate = 10, 100
	m := newTestManager(st)
	m2 := New(cfg, st, nil, m.log)
	m2.fnNotify = m.fnNotify
	if err := m2.AddMessenger(msgr); err != nil {
		t.Fatal(err)
	}
	go m2.Run()

	c := &models.Campaign{Base: models.Base{ID: 1}, Name: "test", Messenger: "email", ContentType: "plain",
		TemplateBody: `{{ template "content" . }}`, Body: "hi"}
	p, err := m2.newPipe(c)
	if err != nil {
		t.Fatal(err)
	}
	m2.nextPipes <- p
	return m2
}

func waitFor(t *testing.T, what string, fn func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if fn() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func newMemStore(n int) *memStore {
	st := &memStore{status: models.CampaignStatusRunning}
	for i := 1; i <= n; i++ {
		st.subs = append(st.subs, i)
	}
	return st
}

// The app is stopped while a campaign waits on the sliding window. The rest of
// the batch has to be sent after the restart, with nobody sent to twice.
func TestRestartDuringSlidingWindow(t *testing.T) {
	st := newMemStore(39)
	msgr := &memMessenger{sent: map[int]int{}}

	m := startRun(t, st, msgr, Config{SlidingWindow: true, SlidingWindowRate: 36, SlidingWindowDuration: time.Hour})
	waitFor(t, "36 sends", func() bool { return msgr.count() == 36 })

	// Scan ticks save the progress while the campaign is waiting.
	waitFor(t, "saved progress", func() bool {
		_, _ = st.NextCampaigns(m.getCurrentCampaigns())
		_, checkpoint, sent := st.state()
		return checkpoint == 36 && sent == 36
	})

	// The first manager is abandoned mid-wait, as when the container is killed.
	startRun(t, st, msgr, Config{})
	waitFor(t, "finish", func() bool { s, _, _ := st.state(); return s == models.CampaignStatusFinished })

	if _, _, sent := st.state(); sent != 39 {
		t.Errorf("sent = %d, want 39", sent)
	}
	msgr.mut.Lock()
	defer msgr.mut.Unlock()
	for _, id := range st.subs {
		if msgr.sent[id] != 1 {
			t.Errorf("subscriber %d was sent to %d times, want 1", id, msgr.sent[id])
		}
	}
}

// A campaign paused because every send failed starts over when resumed.
func TestResumeAfterErrors(t *testing.T) {
	st := newMemStore(39)
	msgr := &memMessenger{sent: map[int]int{}, fail: true}

	startRun(t, st, msgr, Config{MaxSendErrors: 5})
	waitFor(t, "pause", func() bool { s, _, _ := st.state(); return s == models.CampaignStatusPaused })
	if _, checkpoint, _ := st.state(); checkpoint != 0 {
		t.Fatalf("checkpoint = %d, want 0", checkpoint)
	}

	msgr.mut.Lock()
	msgr.fail = false
	msgr.mut.Unlock()
	_ = st.UpdateCampaignStatus(1, models.CampaignStatusRunning)
	startRun(t, st, msgr, Config{MaxSendErrors: 5})
	waitFor(t, "finish", func() bool { s, _, _ := st.state(); return s == models.CampaignStatusFinished })
	if n := msgr.count(); n != 39 {
		t.Errorf("sent to %d subscribers, want 39", n)
	}
}

// Batches advance within a run even though fetching doesn't move the checkpoint.
func TestMultipleBatches(t *testing.T) {
	st := newMemStore(25)
	msgr := &memMessenger{sent: map[int]int{}}

	startRun(t, st, msgr, Config{BatchSize: 4})
	waitFor(t, "finish", func() bool { s, _, _ := st.state(); return s == models.CampaignStatusFinished })
	if _, checkpoint, sent := st.state(); checkpoint != 25 || sent != 25 {
		t.Errorf("checkpoint, sent = %d, %d, want 25, 25", checkpoint, sent)
	}
}
