package manager

import "sync"

// position tracks how far a campaign run has really got, so that the checkpoint
// saved in the DB never moves past a subscriber who is still waiting to be sent to.
//
// Messages are queued in ascending subscriber ID order but finish out of order, as
// many workers send concurrently. The checkpoint is therefore the last subscriber
// that was sent to with nobody before them still outstanding.
type position struct {
	mut        sync.Mutex
	pending    []pendingMsg
	checkpoint int
}

type pendingMsg struct {
	subID int
	done  bool
	sent  bool
}

// add registers a subscriber whose message is about to be queued.
func (p *position) add(subID int) {
	p.mut.Lock()
	p.pending = append(p.pending, pendingMsg{subID: subID})
	p.mut.Unlock()
}

// finish records the outcome of a send attempt. It must not be called for messages
// that were discarded without an attempt, so that they hold the checkpoint back.
//
// A failed message doesn't move the checkpoint by itself, so a run of failures at
// the end (eg: the ones that got the campaign paused) is retried on resuming. A
// failure followed by a successful send is skipped, as going back to it would send
// duplicates to everyone after it.
func (p *position) finish(subID int, sent bool) {
	p.mut.Lock()
	defer p.mut.Unlock()

	for i := range p.pending {
		if p.pending[i].subID == subID {
			p.pending[i].done = true
			p.pending[i].sent = sent
			break
		}
	}

	n := 0
	for n < len(p.pending) && p.pending[n].done {
		if p.pending[n].sent {
			p.checkpoint = p.pending[n].subID
		}
		n++
	}
	p.pending = p.pending[n:]
}

// get returns the subscriber ID to resume after, or 0 if nothing was sent in this run.
func (p *position) get() int {
	p.mut.Lock()
	defer p.mut.Unlock()

	return p.checkpoint
}
