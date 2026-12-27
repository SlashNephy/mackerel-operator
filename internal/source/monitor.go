package source

import (
	"fmt"
	"strconv"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	mackerelv1alpha1 "github.com/SlashNephy/mackerel-operator/api/v1alpha1"
	"github.com/SlashNephy/mackerel-operator/internal/monitor"
)

// MonitorSource completes the settings of a monitor with the ownership data.
type MonitorSource struct {
	OwnerID    string
	HashLength int
}

// BuildDesired builds the desired state of cr. kind is the lowercase name of the
// Kind. It is part of the ownership marker, so that resources of different Kinds
// with the same namespace and name do not claim each other's monitors.
func BuildDesired[S monitor.Settings[S]](s MonitorSource, kind string, cr metav1.Object, memo string, settings S) (monitor.DesiredMonitor[S], error) {
	return monitor.DesiredMonitor[S]{
		Settings: settings,
		Memo:     memo,
		Resource: fmt.Sprintf("%s/%s/%s", kind, cr.GetNamespace(), cr.GetName()),
		Owner:    s.OwnerID,
	}.WithHash(s.HashLength)
}

// QuerySettings converts the spec of a QueryMonitor.
func QuerySettings(cr *mackerelv1alpha1.QueryMonitor) (monitor.QuerySettings, error) {
	threshold, err := thresholdSettings(&cr.Spec.ThresholdSpec)
	if err != nil {
		return monitor.QuerySettings{}, err
	}

	return monitor.QuerySettings{
		CommonSettings:          commonSettings(cr, &cr.Spec.MonitorSpec),
		Threshold:               threshold,
		Query:                   cr.Spec.Query,
		Legend:                  cr.Spec.Legend,
		EvaluateBackwardMinutes: cr.Spec.EvaluateBackwardMinutes,
	}, nil
}

// ExpressionSettings converts the spec of an ExpressionMonitor.
func ExpressionSettings(cr *mackerelv1alpha1.ExpressionMonitor) (monitor.ExpressionSettings, error) {
	threshold, err := thresholdSettings(&cr.Spec.ThresholdSpec)
	if err != nil {
		return monitor.ExpressionSettings{}, err
	}

	return monitor.ExpressionSettings{
		CommonSettings:          commonSettings(cr, &cr.Spec.MonitorSpec),
		Threshold:               threshold,
		Expression:              cr.Spec.Expression,
		EvaluateBackwardMinutes: cr.Spec.EvaluateBackwardMinutes,
	}, nil
}

// ServiceMetricSettings converts the spec of a ServiceMetricMonitor.
func ServiceMetricSettings(cr *mackerelv1alpha1.ServiceMetricMonitor) (monitor.ServiceMetricSettings, error) {
	threshold, err := thresholdSettings(&cr.Spec.ThresholdSpec)
	if err != nil {
		return monitor.ServiceMetricSettings{}, err
	}

	return monitor.ServiceMetricSettings{
		CommonSettings:          commonSettings(cr, &cr.Spec.MonitorSpec),
		Threshold:               threshold,
		Service:                 cr.Spec.Service,
		Metric:                  cr.Spec.Metric,
		Duration:                cr.Spec.Duration,
		MaxCheckAttempts:        cr.Spec.MaxCheckAttempts,
		MissingDurationWarning:  cr.Spec.MissingDurationWarning,
		MissingDurationCritical: cr.Spec.MissingDurationCritical,
	}, nil
}

// HostMetricSettings converts the spec of a HostMetricMonitor.
func HostMetricSettings(cr *mackerelv1alpha1.HostMetricMonitor) (monitor.HostMetricSettings, error) {
	threshold, err := thresholdSettings(&cr.Spec.ThresholdSpec)
	if err != nil {
		return monitor.HostMetricSettings{}, err
	}

	return monitor.HostMetricSettings{
		CommonSettings:   commonSettings(cr, &cr.Spec.MonitorSpec),
		Threshold:        threshold,
		ScopeSettings:    scopeSettings(&cr.Spec.ScopeSpec),
		Metric:           cr.Spec.Metric,
		Duration:         cr.Spec.Duration,
		MaxCheckAttempts: cr.Spec.MaxCheckAttempts,
	}, nil
}

// ConnectivitySettings converts the spec of a ConnectivityMonitor.
func ConnectivitySettings(cr *mackerelv1alpha1.ConnectivityMonitor) (monitor.ConnectivitySettings, error) {
	return monitor.ConnectivitySettings{
		CommonSettings:    commonSettings(cr, &cr.Spec.MonitorSpec),
		ScopeSettings:     scopeSettings(&cr.Spec.ScopeSpec),
		AlertStatusOnGone: cr.Spec.AlertStatusOnGone,
	}, nil
}

// AnomalyDetectionSettings converts the spec of an AnomalyDetectionMonitor.
func AnomalyDetectionSettings(cr *mackerelv1alpha1.AnomalyDetectionMonitor) (monitor.AnomalyDetectionSettings, error) {
	settings := monitor.AnomalyDetectionSettings{
		CommonSettings:      commonSettings(cr, &cr.Spec.MonitorSpec),
		Scopes:              monitor.NormalizeScopes(cr.Spec.Scopes),
		WarningSensitivity:  cr.Spec.WarningSensitivity,
		CriticalSensitivity: cr.Spec.CriticalSensitivity,
		MaxCheckAttempts:    cr.Spec.MaxCheckAttempts,
	}
	if from := cr.Spec.TrainingPeriodFrom; from != nil {
		settings.TrainingPeriodFrom = new(int(from.Unix()))
	}

	return settings, nil
}

func scopeSettings(spec *mackerelv1alpha1.ScopeSpec) monitor.ScopeSettings {
	return monitor.ScopeSettings{
		Scopes:        monitor.NormalizeScopes(spec.Scopes),
		ExcludeScopes: monitor.NormalizeScopes(spec.ExcludeScopes),
	}
}

func commonSettings(cr metav1.Object, spec *mackerelv1alpha1.MonitorSpec) monitor.CommonSettings {
	name := spec.Name
	if name == "" {
		name = fmt.Sprintf("%s/%s", cr.GetNamespace(), cr.GetName())
	}

	return monitor.CommonSettings{
		Name:                 name,
		IsMute:               spec.IsMute,
		NotificationInterval: spec.NotificationInterval,
	}
}

func thresholdSettings(spec *mackerelv1alpha1.ThresholdSpec) (monitor.Threshold, error) {
	warning, err := floatFromQuantity(spec.Warning)
	if err != nil {
		return monitor.Threshold{}, fmt.Errorf("warning: %w", err)
	}
	critical, err := floatFromQuantity(spec.Critical)
	if err != nil {
		return monitor.Threshold{}, fmt.Errorf("critical: %w", err)
	}

	return monitor.Threshold{Operator: spec.Operator, Warning: warning, Critical: critical}, nil
}

// floatFromQuantity converts through the decimal notation, because
// Quantity.AsApproximateFloat64 multiplies by a power of ten and can miss the
// float64 nearest to the written value. Such a threshold would never equal the
// one of a monitor created in the web UI.
func floatFromQuantity(q *resource.Quantity) (*float64, error) {
	if q == nil {
		return nil, nil
	}

	// AsDec changes the internal representation of its receiver.
	decimal := q.DeepCopy()
	f, err := strconv.ParseFloat(decimal.AsDec().String(), 64)
	if err != nil {
		return nil, fmt.Errorf("convert %s to a number: %w", q, err)
	}
	return &f, nil
}
