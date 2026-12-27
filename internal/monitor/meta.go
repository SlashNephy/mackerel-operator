package monitor

// DesiredMeta is the part of a desired state that has the same meaning for
// every monitor type.
type DesiredMeta struct {
	Name     string
	Memo     string
	Resource string
	Owner    string
	Hash     string
}

// ActualMeta is the part of a live monitor that has the same meaning for every
// monitor type.
type ActualMeta struct {
	ID   string
	Name string
	Memo string
}

// Desired is the desired state of any monitor type. The common fields are
// exposed through a method instead of an embedded struct, because embedding
// would reorder the JSON that the hash is computed from.
type Desired interface {
	Meta() DesiredMeta
}

// Actual is a live monitor of any type.
type Actual interface {
	Meta() ActualMeta
}
