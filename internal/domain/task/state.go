package task

// State is the persisted lifecycle of one planning run.
type State string

const (
	Queued           State = "Queued"
	Planning         State = "Planning"
	Failed           State = "Failed"
	AwaitingApproval State = "AwaitingApproval"
)

// Claim returns the next state only for a queued task. An interrupted or
// failed attempt must never become eligible for automatic retry.
func (s State) Claim() (State, bool) {
	if s != Queued {
		return s, false
	}
	return Planning, true
}
