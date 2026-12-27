package monitor

import "reflect"

// Settings is the part of a monitor that the operator manages. The source and
// the provider both convert into the same normalized type, so that the desired
// and the live state of a monitor in sync are equal.
type Settings[S any] interface {
	MonitorName() string
	// InSync reports whether the live settings satisfy the desired ones.
	InSync(live S) bool
}

// DesiredMonitor is the desired state of a monitor with the settings S.
type DesiredMonitor[S Settings[S]] struct {
	Settings S      `json:"settings"`
	Memo     string `json:"memo,omitempty"`
	Resource string `json:"resource"`
	Owner    string `json:"owner"`
	Hash     string `json:"hash,omitempty"`
}

func (d DesiredMonitor[S]) Meta() DesiredMeta {
	return DesiredMeta{
		Name:     d.Settings.MonitorName(),
		Memo:     d.Memo,
		Resource: d.Resource,
		Owner:    d.Owner,
		Hash:     d.Hash,
	}
}

// WithHash returns a copy whose hash covers every other field.
func (d DesiredMonitor[S]) WithHash(length int) (DesiredMonitor[S], error) {
	d.Hash = ""
	hash, err := hashJSON(d, length)
	if err != nil {
		return DesiredMonitor[S]{}, err
	}
	d.Hash = hash

	return d, nil
}

// LiveMonitor is a monitor in Mackerel with the settings S.
type LiveMonitor[S Settings[S]] struct {
	ID       string
	Settings S
	Memo     string
}

func (m LiveMonitor[S]) Meta() ActualMeta {
	return ActualMeta{ID: m.ID, Name: m.Settings.MonitorName(), Memo: m.Memo}
}

// CommonSettings holds the settings that every monitor type has.
type CommonSettings struct {
	Name                 string `json:"name"`
	IsMute               bool   `json:"isMute,omitempty"`
	NotificationInterval *int   `json:"notificationInterval,omitempty"`
}

func (s CommonSettings) MonitorName() string { return s.Name }

// Threshold is a condition on a numeric value. A nil threshold is unset, which
// differs from zero.
type Threshold struct {
	Operator string   `json:"operator"`
	Warning  *float64 `json:"warning,omitempty"`
	Critical *float64 `json:"critical,omitempty"`
}

// QuerySettings are the settings of a query monitor.
type QuerySettings struct {
	CommonSettings
	Threshold
	Query                   string `json:"query"`
	Legend                  string `json:"legend,omitempty"`
	EvaluateBackwardMinutes int    `json:"evaluateBackwardMinutes,omitempty"`
}

var _ Settings[QuerySettings] = QuerySettings{}

func (s QuerySettings) InSync(live QuerySettings) bool { return reflect.DeepEqual(s, live) }

// ExpressionSettings are the settings of an expression monitor.
type ExpressionSettings struct {
	CommonSettings
	Threshold
	Expression              string `json:"expression"`
	EvaluateBackwardMinutes int    `json:"evaluateBackwardMinutes,omitempty"`
}

var _ Settings[ExpressionSettings] = ExpressionSettings{}

func (s ExpressionSettings) InSync(live ExpressionSettings) bool { return reflect.DeepEqual(s, live) }

// ServiceMetricSettings are the settings of a service metric monitor.
type ServiceMetricSettings struct {
	CommonSettings
	Threshold
	Service                 string `json:"service"`
	Metric                  string `json:"metric"`
	Duration                int    `json:"duration"`
	MaxCheckAttempts        int    `json:"maxCheckAttempts"`
	MissingDurationWarning  *int   `json:"missingDurationWarning,omitempty"`
	MissingDurationCritical *int   `json:"missingDurationCritical,omitempty"`
}

var _ Settings[ServiceMetricSettings] = ServiceMetricSettings{}

func (s ServiceMetricSettings) InSync(live ServiceMetricSettings) bool {
	return reflect.DeepEqual(s, live)
}
