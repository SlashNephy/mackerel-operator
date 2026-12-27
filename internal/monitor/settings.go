package monitor

import (
	"reflect"
	"slices"
	"strings"
)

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

// ScopeSettings limit a monitor to the hosts of services and roles. Both lists
// hold what NormalizeScopes returns.
type ScopeSettings struct {
	Scopes        []string `json:"scopes,omitempty"`
	ExcludeScopes []string `json:"excludeScopes,omitempty"`
}

// NormalizeScopes returns the scopes in the form in which they are compared.
// Mackerel does not keep their order, and it returns "service: role" for both
// "service: role" and "service:role".
func NormalizeScopes(scopes []string) []string {
	normalized := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		normalized = append(normalized, strings.ReplaceAll(scope, " ", ""))
	}
	slices.Sort(normalized)

	return normalized
}

// HostMetricSettings are the settings of a host metric monitor.
type HostMetricSettings struct {
	CommonSettings
	Threshold
	ScopeSettings
	Metric           string `json:"metric"`
	Duration         int    `json:"duration"`
	MaxCheckAttempts int    `json:"maxCheckAttempts"`
}

var _ Settings[HostMetricSettings] = HostMetricSettings{}

func (s HostMetricSettings) InSync(live HostMetricSettings) bool { return reflect.DeepEqual(s, live) }

// ConnectivitySettings are the settings of a connectivity monitor.
type ConnectivitySettings struct {
	CommonSettings
	ScopeSettings
	AlertStatusOnGone string `json:"alertStatusOnGone"`
}

var _ Settings[ConnectivitySettings] = ConnectivitySettings{}

func (s ConnectivitySettings) InSync(live ConnectivitySettings) bool {
	return reflect.DeepEqual(s, live)
}

// AnomalyDetectionSettings are the settings of an anomaly detection monitor.
type AnomalyDetectionSettings struct {
	CommonSettings
	// Scopes holds what NormalizeScopes returns.
	Scopes              []string `json:"scopes"`
	WarningSensitivity  string   `json:"warningSensitivity,omitempty"`
	CriticalSensitivity string   `json:"criticalSensitivity,omitempty"`
	MaxCheckAttempts    int      `json:"maxCheckAttempts"`
	// TrainingPeriodFrom is in epoch seconds. The operator does not manage it when
	// it is nil in the desired settings.
	TrainingPeriodFrom *int `json:"trainingPeriodFrom,omitempty"`
}

var _ Settings[AnomalyDetectionSettings] = AnomalyDetectionSettings{}

func (s AnomalyDetectionSettings) InSync(live AnomalyDetectionSettings) bool {
	if s.TrainingPeriodFrom == nil {
		live.TrainingPeriodFrom = nil
	}
	return reflect.DeepEqual(s, live)
}
