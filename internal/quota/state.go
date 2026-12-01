package quota

type State int

const (
	StateUnknown State = iota
	StateAvailable
	StateLow
	StateCritical
	StateExhausted
)

const (
	lowBelow      = 25.0
	criticalBelow = 10.0
)

func StateFor(left float64) State {
	switch {
	case left <= 0:
		return StateExhausted
	case left < criticalBelow:
		return StateCritical
	case left < lowBelow:
		return StateLow
	}
	return StateAvailable
}
