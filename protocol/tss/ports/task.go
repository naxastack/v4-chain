package ports

import "errors"

// TaskState describes local execution, never governance approval.
type TaskState uint8

const (
	Discovered TaskState = iota + 1
	Running
	Prepared
	Uncertain
	Completed
)

// ValidTaskTransition deliberately has no route from an uncertain execution
// back to Running. Prepared recovery requires independent certificate checks;
// this structural predicate is not authorization to import or activate shares.
func ValidTaskTransition(from, to TaskState) bool {
	switch from {
	case Discovered:
		return to == Running
	case Running:
		return to == Prepared || to == Uncertain
	case Uncertain:
		return to == Prepared
	case Prepared:
		return to == Completed
	default:
		return false
	}
}

// NextEpoch rejects root recreation and unsigned overflow.
func NextEpoch(old uint64, initial bool) (uint64, error) {
	if (initial && old != 0) || (!initial && old == 0) || old == ^uint64(0) {
		return 0, errors.New("invalid TSS epoch transition")
	}
	return old + 1, nil
}
