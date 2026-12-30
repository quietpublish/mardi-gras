package app

// The kinds of background read whose results are ordered. Reads that are
// per-issue (comments, detail, molecule) take the issue ID as a second key.
const (
	readInbox    = "inbox"
	readConvoys  = "convoys"
	readCosts    = "costs"
	readVitals   = "vitals"
	readActivity = "activity"
	readComments = "comments"
	readDetail   = "detail"
	readMolecule = "molecule"
	readStatus   = "status"
	readAgents   = "agents"
	readDoctor   = "doctor"
	readFormulas = "formulas"
)

// readSeq orders the background reads of each kind. Every read takes a number
// when its Cmd is built, and a result is shown only if no later read has been
// shown already. Reads run concurrently and finish in any order, so without
// this a slow read started before the user's last action could land after the
// reload that action caused, and put the old reading back on screen.
//
// Nothing waits on a read, so a slow or failed one never holds up the next:
// a failed result is simply never accepted, and a newer read is accepted
// whatever happened to the older ones.
//
// It is a pointer on the Model because the fetch Cmds are built from copies
// of it. The methods are nil-safe: a nil tracker numbers nothing (0) and
// accepts everything.
type readSeq struct {
	issued  map[string]uint64
	applied map[string]uint64
}

func newReadSeq() *readSeq {
	return &readSeq{issued: map[string]uint64{}, applied: map[string]uint64{}}
}

func readKey(kind string, id []string) string {
	if len(id) == 0 {
		return kind
	}
	return kind + "\x00" + id[0]
}

// next numbers a read that is about to start.
func (r *readSeq) next(kind string, id ...string) uint64 {
	if r == nil {
		return 0
	}
	key := readKey(kind, id)
	r.issued[key]++
	return r.issued[key]
}

// accept reports whether a successful result should be shown, and if so
// records that nothing older may replace it. Unnumbered results (0) always
// pass.
func (r *readSeq) accept(seq uint64, kind string, id ...string) bool {
	if r.overtaken(seq, kind, id...) {
		return false
	}
	if r != nil && seq != 0 {
		r.applied[readKey(kind, id)] = seq
	}
	return true
}

// overtaken reports whether a later read has been shown already.
func (r *readSeq) overtaken(seq uint64, kind string, id ...string) bool {
	return r != nil && seq != 0 && seq < r.applied[readKey(kind, id)]
}

// superseded reports whether a later read has been started, for a result that
// answers one request and must not answer the next one too.
func (r *readSeq) superseded(seq uint64, kind string, id ...string) bool {
	return r != nil && seq != 0 && seq < r.issued[readKey(kind, id)]
}
