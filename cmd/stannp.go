package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/idle"
	"github.com/knadh/listmonk/internal/stannp"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
)

// Subscribers opt into physical mail through their attributes (see cmd/address.go).
const (
	attribAddress     = "address"
	stannpMaxPDFBytes = 20 << 20
	stannpSubQuery    = `subscribers.status != 'blocklisted' AND subscriber_lists.status != 'unsubscribed' AND subscribers.attribs->>'delivery' = 'mail'`
)

var postalAddrFields = []string{"company", "address1", "address2", "city", "state", "zipcode", "country"}

type stannpRecipient struct {
	ID      int               `json:"id"`
	UUID    string            `json:"uuid"`
	Email   string            `json:"email"`
	Name    string            `json:"name"`
	Address map[string]string `json:"address"`
	Missing []string          `json:"missing"`
}

type stannpResult struct {
	stannpRecipient
	Status string         `json:"status"` // pending | sent | test | skipped | error | cancelled
	Error  string         `json:"error,omitempty"`
	Letter *stannp.Letter `json:"letter,omitempty"`
}

// stannpJob is one send of a PDF to a campaign's physical-mail subscribers. It runs in the
// background, paced by the client's rate limiter (10 a minute on Stannp's free plan, so 100
// letters take ~10 minutes), and the UI polls it. Jobs live in memory, so a restart (including
// the one after saving settings) stops a running job.
type stannpJob struct {
	sync.Mutex `json:"-"`

	CampaignID int            `json:"campaign_id"`
	Status     string         `json:"status"` // running | finished | cancelled
	Test       bool           `json:"test"`
	Duplex     bool           `json:"duplex"`
	Size       string         `json:"size"`
	FirstClass bool           `json:"first_class"`
	FileName   string         `json:"file_name"`
	StartedAt  time.Time      `json:"started_at"`
	FinishedAt *time.Time     `json:"finished_at"`
	Results    []stannpResult `json:"results"`

	cancel context.CancelFunc
}

// stannpJobs holds the latest job per campaign.
var stannpJobs = struct {
	sync.Mutex
	m map[int]*stannpJob
}{m: map[int]*stannpJob{}}

// GetStannpRecipients returns the campaign's subscribers whose delivery preference is
// physical mail, flagging the ones whose address is incomplete.
func (a *App) GetStannpRecipients(c echo.Context) error {
	id := getID(c)
	if err := a.checkCampaignPerm(auth.PermTypeGet, id, c); err != nil {
		return err
	}

	recips, err := a.getStannpRecipients(id)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, okResp{recips})
}

// GetStannpJob returns the campaign's latest (or running) send, or false when there's none
// (the admin's HTTP client can't take a null data payload).
func (a *App) GetStannpJob(c echo.Context) error {
	id := getID(c)
	if err := a.checkCampaignPerm(auth.PermTypeGet, id, c); err != nil {
		return err
	}

	stannpJobs.Lock()
	j := stannpJobs.m[id]
	stannpJobs.Unlock()
	if j == nil {
		return c.JSON(http.StatusOK, okResp{false})
	}

	return c.JSON(http.StatusOK, okResp{j.snapshot()})
}

// CancelStannpJob stops a running send. Letters already created stay created (cancel them in
// Stannp's dashboard before they're processed).
func (a *App) CancelStannpJob(c echo.Context) error {
	id := getID(c)
	if err := a.checkCampaignPerm(auth.PermTypeManage, id, c); err != nil {
		return err
	}

	stannpJobs.Lock()
	j := stannpJobs.m[id]
	stannpJobs.Unlock()
	if j != nil {
		j.cancel()
	}

	return c.JSON(http.StatusOK, okResp{true})
}

// StartStannpJob starts sending the uploaded PDF as a letter to each of the campaign's
// physical-mail subscribers.
func (a *App) StartStannpJob(c echo.Context) error {
	id := getID(c)
	if err := a.checkCampaignPerm(auth.PermTypeManage, id, c); err != nil {
		return err
	}

	set, err := a.core.GetSettings()
	if err != nil {
		return err
	}
	st := set.Stannp
	if !st.Enabled || st.APIKey == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "Stannp is not enabled or has no API key. Configure it in Settings -> Stannp.")
	}

	// The PDF.
	fh, err := c.FormFile("file")
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "A PDF file is required.")
	}
	if fh.Size > stannpMaxPDFBytes {
		return echo.NewHTTPError(http.StatusBadRequest, "The PDF is too large (max 20 MB).")
	}
	f, err := fh.Open()
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	pdf, err := io.ReadAll(io.LimitReader(f, stannpMaxPDFBytes+1))
	f.Close()
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		return echo.NewHTTPError(http.StatusBadRequest, "The file doesn't look like a PDF.")
	}

	// Test mode in settings is a hard safety switch. Otherwise the request decides.
	isTest := st.TestMode || c.FormValue("test") == "true"
	size := strings.TrimSpace(c.FormValue("size"))
	switch size {
	case "", "US-LETTER", "US-LETTER-XL-WINDOW", "A4":
	default:
		return echo.NewHTTPError(http.StatusBadRequest, "Unknown letter size.")
	}
	opts := stannp.LetterOpts{
		Test:   isTest,
		Duplex: c.FormValue("duplex") != "false",
		Size:   size,
		Tags:   fmt.Sprintf("listmonk,campaign-%d", id),
	}
	// First Class unless the request asks for the account's default class.
	opts.FirstClass = c.FormValue("mailing_class") != "standard"

	recips, err := a.getStannpRecipients(id)
	if err != nil {
		return err
	}
	if len(recips) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "No subscribers on this campaign's lists prefer physical mail.")
	}

	ctx, cancel := context.WithCancel(context.Background())
	job := &stannpJob{
		CampaignID: id,
		Status:     "running",
		Test:       isTest,
		Duplex:     opts.Duplex,
		Size:       opts.Size,
		FirstClass: opts.FirstClass,
		FileName:   fh.Filename,
		StartedAt:  time.Now(),
		Results:    make([]stannpResult, len(recips)),
		cancel:     cancel,
	}
	for i, r := range recips {
		job.Results[i] = stannpResult{stannpRecipient: r, Status: "pending"}
	}

	stannpJobs.Lock()
	if cur := stannpJobs.m[id]; cur != nil {
		cur.Lock()
		running := cur.Status == "running"
		cur.Unlock()
		if running {
			stannpJobs.Unlock()
			cancel()
			return echo.NewHTTPError(http.StatusConflict, "A Stannp send is already running for this campaign.")
		}
	}
	stannpJobs.m[id] = job
	stannpJobs.Unlock()

	go a.runStannpJob(ctx, job, stannp.New(st.APIKey, st.Region, st.RateLimit), pdf, opts)

	return c.JSON(http.StatusOK, okResp{job.snapshot()})
}

func (a *App) runStannpJob(ctx context.Context, job *stannpJob, cl *stannp.Client, pdf []byte, opts stannp.LetterOpts) {
	defer job.cancel()

	for i := range job.Results {
		// A send is work on someone's behalf: keep idle gating from treating the app as unused
		// while it runs, however long the rate limit stretches it.
		idle.Touch()

		job.Lock()
		r := job.Results[i].stannpRecipient
		job.Unlock()

		if ctx.Err() != nil {
			job.setResult(i, "cancelled", "", nil)
			continue
		}
		if len(r.Missing) > 0 {
			job.setResult(i, "skipped", "incomplete address: missing "+strings.Join(r.Missing, ", "), nil)
			continue
		}

		first, last := splitName(r.Name)
		l, err := cl.CreateLetter(ctx, pdf, job.FileName, stannp.Recipient{
			FirstName: first,
			LastName:  last,
			Company:   r.Address["company"],
			Address1:  r.Address["address1"],
			Address2:  r.Address["address2"],
			City:      r.Address["city"],
			State:     r.Address["state"],
			Zipcode:   r.Address["zipcode"],
			Country:   r.Address["country"],
		}, opts)
		switch {
		case err == nil && opts.Test:
			job.setResult(i, "test", "", &l)
		case err == nil:
			job.setResult(i, "sent", "", &l)
		case ctx.Err() != nil:
			job.setResult(i, "cancelled", "", nil)
		default:
			a.log.Printf("stannp: error sending letter to subscriber %d for campaign %d: %v", r.ID, job.CampaignID, err)
			job.setResult(i, "error", err.Error(), nil)
		}
	}

	now := time.Now()
	job.Lock()
	job.FinishedAt = &now
	job.Status = "finished"
	if ctx.Err() != nil {
		job.Status = "cancelled"
	}
	job.Unlock()
	idle.Touch()
}

func (j *stannpJob) setResult(i int, status, errMsg string, l *stannp.Letter) {
	j.Lock()
	j.Results[i].Status = status
	j.Results[i].Error = errMsg
	j.Results[i].Letter = l
	j.Unlock()
}

// snapshot marshals the job under its lock, so the poller never reads a half-updated result.
func (j *stannpJob) snapshot() json.RawMessage {
	j.Lock()
	defer j.Unlock()
	b, err := json.Marshal(j)
	if err != nil {
		return json.RawMessage("false")
	}
	return b
}

func (a *App) getStannpRecipients(campID int) ([]stannpRecipient, error) {
	camp, err := a.core.GetCampaign(campID, "", "")
	if err != nil {
		return nil, err
	}

	var lists []struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(camp.Lists, &lists); err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError, "error reading campaign lists: "+err.Error())
	}
	listIDs := make([]int, 0, len(lists))
	for _, l := range lists {
		if l.ID > 0 {
			listIDs = append(listIDs, l.ID)
		}
	}
	if len(listIDs) == 0 {
		return []stannpRecipient{}, nil
	}

	subs, _, err := a.core.QuerySubscribers("", stannpSubQuery, listIDs, "", "asc", "", 0, 0)
	if err != nil {
		return nil, err
	}

	// A subscriber on several of the campaign's lists comes back once per list.
	seen := make(map[int]bool, len(subs))
	out := make([]stannpRecipient, 0, len(subs))
	for _, s := range subs {
		if seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		out = append(out, toStannpRecipient(s))
	}

	return out, nil
}

func toStannpRecipient(s models.Subscriber) stannpRecipient {
	addr := make(map[string]string, len(postalAddrFields))
	if m, ok := s.Attribs[attribAddress].(map[string]any); ok {
		for _, k := range postalAddrFields {
			if v, ok := m[k]; ok && v != nil {
				addr[k] = strings.TrimSpace(fmt.Sprint(v))
			}
		}
	}
	if addr["country"] == "" {
		addr["country"] = "US"
	}
	addr["country"] = strings.ToUpper(addr["country"])

	return stannpRecipient{
		ID:      s.ID,
		UUID:    s.UUID,
		Email:   s.Email,
		Name:    s.Name,
		Address: addr,
		Missing: missingAddressFields(s.Name, addr),
	}
}

// missingAddressFields mirrors the check in frontend/src/views/SubscriberForm.vue.
func missingAddressFields(name string, addr map[string]string) []string {
	out := []string{}
	if strings.TrimSpace(name) == "" && addr["company"] == "" {
		out = append(out, "name")
	}
	req := []string{"address1", "city", "zipcode"}
	if addr["country"] == "" || addr["country"] == "US" {
		req = append(req, "state")
	}
	for _, k := range req {
		if strings.TrimSpace(addr[k]) == "" {
			out = append(out, k)
		}
	}
	return out
}

// splitName splits "Jane Q Doe" into ("Jane", "Q Doe").
func splitName(name string) (string, string) {
	parts := strings.Fields(name)
	switch len(parts) {
	case 0:
		return "", ""
	case 1:
		return parts[0], ""
	}
	return parts[0], strings.Join(parts[1:], " ")
}
