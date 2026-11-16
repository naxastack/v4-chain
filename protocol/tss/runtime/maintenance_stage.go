package runtime

// MaintenanceStageError exposes a fixed public phase, without SDK error data.
type MaintenanceStageError struct {
	Stage string
	Err   error
}

func (e *MaintenanceStageError) Error() string { return "maintenance failed at " + e.Stage }
func (e *MaintenanceStageError) Unwrap() error { return e.Err }
