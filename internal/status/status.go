package status

import (
	"fmt"

	mackerelv1alpha1 "github.com/SlashNephy/mackerel-operator/api/v1alpha1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	ConditionReady = "Ready"

	ReasonSynced        = "Synced"
	ReasonOwnershipLost = "OwnershipLost"
	ReasonInvalidSpec   = "InvalidSpec"
	// ReasonProviderError reports a failed Mackerel API request or an ambiguous
	// lookup.
	ReasonProviderError = "ProviderError"
	// ReasonSecretNotFound reports a header whose Secret or key does not exist.
	// Only a user edit can resolve it, so the reconciliation waits for the
	// Secret watch instead of retrying with backoff.
	ReasonSecretNotFound = "SecretNotFound"
	// ReasonSecretError reports a failure to read a referenced Secret, such as
	// the operator lacking the RBAC permission to do so.
	ReasonSecretError = "SecretError"
)

// Object is a resource of any monitor Kind.
type Object interface {
	metav1.Object
	GetMonitorStatus() *mackerelv1alpha1.MonitorStatus
}

type SyncResult struct {
	// Label names the monitor type in the condition message, such as
	// "external monitor".
	Label     string
	MonitorID string
	Hash      string
	Name      string
	// Applied reports whether this reconciliation actually wrote to Mackerel.
	// LastSyncedAt only moves forward when it did, so a resync that finds the
	// monitor already in sync leaves the status untouched.
	Applied bool
}

func MarkReady(cr Object, result SyncResult) {
	status := cr.GetMonitorStatus()
	status.MonitorID = result.MonitorID
	status.ObservedGeneration = cr.GetGeneration()
	if result.Applied {
		now := metav1.Now()
		status.LastSyncedAt = &now
	}
	status.LastAppliedHash = result.Hash
	status.MackerelMonitorName = result.Name
	setCondition(cr, metav1.Condition{
		Type:               ConditionReady,
		Status:             metav1.ConditionTrue,
		Reason:             ReasonSynced,
		Message:            fmt.Sprintf("Mackerel %s is synchronized", result.Label),
		ObservedGeneration: cr.GetGeneration(),
	})
}

func MarkOwnershipLost(cr Object, message string) {
	cr.GetMonitorStatus().ObservedGeneration = cr.GetGeneration()
	setCondition(cr, metav1.Condition{
		Type:               ConditionReady,
		Status:             metav1.ConditionFalse,
		Reason:             ReasonOwnershipLost,
		Message:            message,
		ObservedGeneration: cr.GetGeneration(),
	})
}

func MarkInvalidSpec(cr Object, message string) {
	cr.GetMonitorStatus().ObservedGeneration = cr.GetGeneration()
	setCondition(cr, metav1.Condition{
		Type:               ConditionReady,
		Status:             metav1.ConditionFalse,
		Reason:             ReasonInvalidSpec,
		Message:            message,
		ObservedGeneration: cr.GetGeneration(),
	})
}

func MarkError(cr Object, reason, message string) {
	cr.GetMonitorStatus().ObservedGeneration = cr.GetGeneration()
	setCondition(cr, metav1.Condition{
		Type:               ConditionReady,
		Status:             metav1.ConditionFalse,
		Reason:             reason,
		Message:            message,
		ObservedGeneration: cr.GetGeneration(),
	})
}

func setCondition(cr Object, condition metav1.Condition) {
	meta.SetStatusCondition(&cr.GetMonitorStatus().Conditions, condition)
}
