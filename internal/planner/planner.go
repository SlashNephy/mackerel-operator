package planner

import (
	"reflect"
	"slices"
	"strings"

	"github.com/SlashNephy/mackerel-operator/internal/monitor"
	"github.com/SlashNephy/mackerel-operator/internal/ownership"
)

type Action string

const (
	ActionCreate        Action = "Create"
	ActionUpdate        Action = "Update"
	ActionNoop          Action = "Noop"
	ActionRestoreMarker Action = "RestoreMarker"
	ActionOwnershipLost Action = "OwnershipLost"
	ActionDelete        Action = "Delete"
	ActionSkipDelete    Action = "SkipDelete"
)

type PlanInput struct {
	Desired monitor.DesiredExternalMonitor
	Actual  *monitor.ActualExternalMonitor
}

type Decision struct {
	Action Action
	Reason string
}

// Plan decides what to do with an external monitor.
func Plan(input PlanInput) Decision {
	return decide(input.Desired, input.Actual, actualMatchesDesired)
}

// PlanSettings decides what to do with a monitor of any other type.
func PlanSettings[S monitor.Settings[S]](desired monitor.DesiredMonitor[S], actual *monitor.LiveMonitor[S]) Decision {
	return decide(desired, actual, func(d monitor.DesiredMonitor[S], a monitor.LiveMonitor[S]) bool {
		return d.Settings.InSync(a.Settings)
	})
}

// decide holds the ownership rules shared by every monitor type. Only the
// comparison of the settings, matches, depends on the type.
func decide[D monitor.Desired, A monitor.Actual](desired D, actual *A, matches func(D, A) bool) Decision {
	if actual == nil {
		return Decision{Action: ActionCreate, Reason: "actual monitor is missing"}
	}

	meta := desired.Meta()
	marker, ok := ownership.ParseMarker((*actual).Meta().Memo)
	if !ok {
		if matches(desired, *actual) {
			return Decision{Action: ActionRestoreMarker, Reason: "ownership marker is missing but monitor matches desired state"}
		}
		return Decision{Action: ActionOwnershipLost, Reason: "ownership marker is missing and monitor differs from desired state"}
	}

	if marker.Owner != meta.Owner || marker.Resource != meta.Resource {
		return Decision{Action: ActionOwnershipLost, Reason: "ownership marker belongs to another owner or resource"}
	}

	if marker.Hash == meta.Hash && matches(desired, *actual) {
		return Decision{Action: ActionNoop, Reason: "actual monitor matches desired state"}
	}

	return Decision{Action: ActionUpdate, Reason: "owned monitor differs from desired state"}
}

// PlanDelete decides whether a live monitor of any type is deleted together
// with its resource.
func PlanDelete[A monitor.Actual](actual *A, owner, resource, policy string) Decision {
	if actual == nil {
		return Decision{Action: ActionSkipDelete, Reason: "actual monitor is missing"}
	}

	if policy != "sync" {
		return Decision{Action: ActionSkipDelete, Reason: "policy is not sync"}
	}

	marker, ok := ownership.ParseMarker((*actual).Meta().Memo)
	if !ok || marker.Owner != owner || marker.Resource != resource {
		return Decision{Action: ActionSkipDelete, Reason: "monitor is not owned by this controller"}
	}

	return Decision{Action: ActionDelete, Reason: "policy is sync and monitor is owned"}
}

func actualMatchesDesired(desired monitor.DesiredExternalMonitor, actual monitor.ActualExternalMonitor) bool {
	return desired.Name == actual.Name &&
		desired.Service == actual.Service &&
		desired.URL == actual.URL &&
		desired.Method == actual.Method &&
		reflect.DeepEqual(desired.NotificationInterval, actual.NotificationInterval) &&
		reflect.DeepEqual(desired.ExpectedStatusCode, actual.ExpectedStatusCode) &&
		desired.ContainsString == actual.ContainsString &&
		reflect.DeepEqual(desired.ResponseTimeDuration, actual.ResponseTimeDuration) &&
		reflect.DeepEqual(desired.ResponseTimeWarning, actual.ResponseTimeWarning) &&
		reflect.DeepEqual(desired.ResponseTimeCritical, actual.ResponseTimeCritical) &&
		reflect.DeepEqual(desired.CertificationExpirationWarning, actual.CertificationExpirationWarning) &&
		reflect.DeepEqual(desired.CertificationExpirationCritical, actual.CertificationExpirationCritical) &&
		desired.IsMute == actual.IsMute &&
		desired.FollowRedirect == actual.FollowRedirect &&
		desired.SkipCertificateVerification == actual.SkipCertificateVerification &&
		desired.MaxCheckAttempts == actual.MaxCheckAttempts &&
		desired.RequestBody == actual.RequestBody &&
		monitor.NormalizeDualstack(desired.Dualstack) == monitor.NormalizeDualstack(actual.Dualstack) &&
		headersInSync(desired.Headers, actual.Headers)
}

// headersInSync reports whether the live headers satisfy the desired state.
// Nil desired headers mean the CR does not manage headers, so whatever
// Mackerel holds - including the Cache-Control: no-cache it injects on
// creation - is in sync by definition. Comparing it against an empty list
// instead would report drift on every reconcile.
func headersInSync(desired *[]monitor.HeaderField, actual []monitor.HeaderField) bool {
	if desired == nil {
		return true
	}

	return headersMatch(*desired, actual)
}

// headersMatch compares headers as an unordered set keyed by name. Mackerel
// preserves the submission order rather than normalising it, so comparing the
// slices positionally would report drift for a monitor that is in sync.
// The comparator uses a name-then-value total order. The CRD's listType=map
// prevents duplicate names on the desired side, so the value tiebreak is
// unreachable in practice, but a total order removes the need for the reader
// to reconstruct that reachability argument.
func headersMatch(desired, actual []monitor.HeaderField) bool {
	if len(desired) != len(actual) {
		return false
	}

	byName := func(a, b monitor.HeaderField) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.Value, b.Value)
	}

	sortedDesired := slices.Clone(desired)
	slices.SortFunc(sortedDesired, byName)
	sortedActual := slices.Clone(actual)
	slices.SortFunc(sortedActual, byName)

	return slices.Equal(sortedDesired, sortedActual)
}
