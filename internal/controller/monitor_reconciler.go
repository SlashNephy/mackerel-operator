/*
Copyright 2026 SlashNephy.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"errors"
	"fmt"
	"time"

	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/SlashNephy/mackerel-operator/internal/monitor"
	"github.com/SlashNephy/mackerel-operator/internal/ownership"
	"github.com/SlashNephy/mackerel-operator/internal/planner"
	"github.com/SlashNephy/mackerel-operator/internal/provider"
	operatorstatus "github.com/SlashNephy/mackerel-operator/internal/status"
)

const (
	defaultRequeueAfter = time.Minute
	defaultHashLength   = 7
	defaultOwnerID      = "default"
	defaultPolicy       = "upsert-only"
)

// ReconcilerOptions holds the settings shared by the reconcilers of every
// monitor Kind.
type ReconcilerOptions struct {
	client.Client
	// APIReader reads past the informer cache. It refreshes a resource after a
	// conflict, where a cached read may still return the very version that caused
	// it, and it reads the Secrets referenced by header values, which are
	// deliberately not cached. Falls back to Client when nil.
	APIReader  client.Reader
	Scheme     *runtime.Scheme
	OwnerID    string
	Policy     string
	HashLength int
}

func (o *ReconcilerOptions) apiReader() client.Reader {
	if o.APIReader == nil {
		return o.Client
	}
	return o.APIReader
}

func (o *ReconcilerOptions) ownerID() string {
	if o.OwnerID == "" {
		return defaultOwnerID
	}
	return o.OwnerID
}

func (o *ReconcilerOptions) policy() string {
	if o.Policy == "" {
		return defaultPolicy
	}
	return o.Policy
}

func (o *ReconcilerOptions) hashLength() int {
	if o.HashLength == 0 {
		return defaultHashLength
	}
	return o.HashLength
}

// monitorObject is a resource of any monitor Kind.
type monitorObject interface {
	client.Object
	operatorstatus.Object
}

// monitorAdapter supplies everything that differs between monitor types. T is
// the pointer type of the Kind, D its desired state, and A the live monitor.
type monitorAdapter[T monitorObject, D monitor.Desired, A monitor.Actual] interface {
	// Label names the monitor type in messages, such as "external monitor".
	Label() string
	Finalizer() string
	NewObject() T

	// Desired builds the desired state. An error is reported as InvalidSpec
	// unless it is an inputError.
	Desired(ctx context.Context, cr T) (D, error)
	// DesiredForDeletion builds the desired state used while finalizing. Only
	// Name, Owner and Resource have to be set. It must not depend on anything
	// that may be gone by then, because an error drops the finalizer and leaves
	// the monitor behind in Mackerel.
	DesiredForDeletion(cr T) (D, error)
	Plan(desired D, actual *A) planner.Decision
	// SetStatus writes the status fields that only this Kind has.
	SetStatus(cr T, synced *A)

	// Get and List must only return monitors of the type of this adapter, so
	// that a monitor of another type with the same name is never adopted.
	Get(ctx context.Context, id string) (*A, error)
	List(ctx context.Context) ([]A, error)
	Create(ctx context.Context, desired D, memo string) (*A, error)
	Update(ctx context.Context, id string, desired D, memo string) (*A, error)
	Delete(ctx context.Context, id string) error
}

// inputError reports that something the desired state is built from, other than
// the spec itself, could not be read.
type inputError struct {
	// reason is the reason of the Ready condition.
	reason string
	// blocked is set when only a user edit can resolve the error. The resource
	// then waits for the next resync instead of being retried with backoff.
	blocked bool
	err     error
}

func (e *inputError) Error() string { return e.err.Error() }

func (e *inputError) Unwrap() error { return e.err }

// monitorReconciler is the reconcile logic shared by every monitor Kind.
type monitorReconciler[T monitorObject, D monitor.Desired, A monitor.Actual] struct {
	*ReconcilerOptions
	adapter monitorAdapter[T, D, A]
}

func (r *monitorReconciler[T, D, A]) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	cr := r.adapter.NewObject()
	if err := r.Get(ctx, req.NamespacedName, cr); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	if !cr.GetDeletionTimestamp().IsZero() {
		return r.reconcileDelete(ctx, cr)
	}

	desired, err := r.adapter.Desired(ctx, cr)
	if err != nil {
		return r.handleDesiredError(ctx, cr, err)
	}
	meta := desired.Meta()

	if !controllerutil.ContainsFinalizer(cr, r.adapter.Finalizer()) {
		if err := r.addFinalizer(ctx, cr); err != nil {
			return ctrl.Result{}, err
		}
	}

	actual, err := r.findActual(ctx, cr.GetMonitorStatus().MonitorID, meta)
	if err != nil {
		return ctrl.Result{}, r.markError(ctx, cr, operatorstatus.ReasonProviderError, err)
	}

	decision := r.adapter.Plan(desired, actual)
	log.V(1).Info("planned monitor reconciliation", "action", decision.Action, "reason", decision.Reason)

	marker := ownership.Marker{
		Resource: meta.Resource,
		Owner:    meta.Owner,
		Hash:     meta.Hash,
	}

	var synced *A
	var applied bool
	switch decision.Action {
	case planner.ActionCreate:
		synced, err = r.adapter.Create(ctx, desired, ownership.ApplyMarker(meta.Memo, marker))
		applied = true
	case planner.ActionUpdate, planner.ActionRestoreMarker:
		if actual == nil {
			return ctrl.Result{}, fmt.Errorf("planner selected %s without actual monitor", decision.Action)
		}
		live := (*actual).Meta()
		synced, err = r.adapter.Update(ctx, live.ID, desired, ownership.ApplyMarker(live.Memo, marker))
		applied = true
	case planner.ActionNoop:
		synced = actual
	case planner.ActionOwnershipLost:
		if err := r.patchStatus(ctx, cr, func() {
			operatorstatus.MarkOwnershipLost(cr, decision.Reason)
		}); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: defaultRequeueAfter}, nil
	default:
		return ctrl.Result{}, fmt.Errorf("unsupported planner action: %s", decision.Action)
	}

	if err != nil {
		if statusErr := r.patchStatus(ctx, cr, func() {
			operatorstatus.MarkError(cr, operatorstatus.ReasonProviderError, err.Error())
		}); statusErr != nil {
			return ctrl.Result{}, errors.Join(err, statusErr)
		}
		if errors.Is(err, provider.ErrRateLimited) {
			return ctrl.Result{RequeueAfter: defaultRequeueAfter}, nil
		}
		return ctrl.Result{}, err
	}
	if synced == nil {
		return ctrl.Result{}, fmt.Errorf("provider returned nil %s", r.adapter.Label())
	}

	// RequeueAfter is ignored whenever the error is non-nil, so the two must not be
	// returned together: controller-runtime logs a warning for that combination.
	if err := r.patchStatus(ctx, cr, func() {
		live := (*synced).Meta()
		operatorstatus.MarkReady(cr, operatorstatus.SyncResult{
			Label:     r.adapter.Label(),
			MonitorID: live.ID,
			Hash:      meta.Hash,
			Name:      live.Name,
			Applied:   applied,
		})
		r.adapter.SetStatus(cr, synced)
	}); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: defaultRequeueAfter}, nil
}

func (r *monitorReconciler[T, D, A]) handleDesiredError(ctx context.Context, cr T, err error) (ctrl.Result, error) {
	var inputErr *inputError
	if !errors.As(err, &inputErr) {
		return ctrl.Result{}, r.patchStatus(ctx, cr, func() {
			operatorstatus.MarkInvalidSpec(cr, err.Error())
		})
	}

	if !inputErr.blocked {
		return ctrl.Result{}, r.markError(ctx, cr, inputErr.reason, err)
	}

	logf.FromContext(ctx).V(1).Info("blocked on an unresolvable input", "error", err.Error())
	if err := r.patchStatus(ctx, cr, func() {
		operatorstatus.MarkError(cr, inputErr.reason, inputErr.Error())
	}); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{RequeueAfter: defaultRequeueAfter}, nil
}

// markError records err in the status and returns it, so that the resource is
// retried with backoff.
func (r *monitorReconciler[T, D, A]) markError(ctx context.Context, cr T, reason string, err error) error {
	if statusErr := r.patchStatus(ctx, cr, func() {
		operatorstatus.MarkError(cr, reason, err.Error())
	}); statusErr != nil {
		return errors.Join(err, statusErr)
	}
	return err
}

func (r *monitorReconciler[T, D, A]) findActual(ctx context.Context, monitorID string, desired monitor.DesiredMeta) (*A, error) {
	if monitorID != "" {
		actual, err := r.adapter.Get(ctx, monitorID)
		if err == nil && actual != nil {
			return actual, nil
		}
		if err != nil && !errors.Is(err, provider.ErrNotFound) {
			return nil, err
		}
	}

	actuals, err := r.adapter.List(ctx)
	if err != nil {
		return nil, err
	}
	var nameMatch *A
	for i := range actuals {
		live := actuals[i].Meta()
		if marker, ok := ownership.ParseMarker(live.Memo); ok &&
			marker.Owner == desired.Owner &&
			marker.Resource == desired.Resource {
			return &actuals[i], nil
		}
		if live.Name != desired.Name {
			continue
		}
		if nameMatch != nil {
			return nil, fmt.Errorf("ambiguous %s candidates", r.adapter.Label())
		}
		nameMatch = &actuals[i]
	}

	return nameMatch, nil
}

func (r *monitorReconciler[T, D, A]) reconcileDelete(ctx context.Context, cr T) (ctrl.Result, error) {
	desired, err := r.adapter.DesiredForDeletion(cr)
	if err != nil {
		return ctrl.Result{}, r.removeFinalizer(ctx, cr)
	}
	meta := desired.Meta()
	actual, err := r.findActual(ctx, cr.GetMonitorStatus().MonitorID, meta)
	if err != nil {
		return ctrl.Result{}, err
	}

	decision := planner.PlanDelete(actual, meta.Owner, meta.Resource, r.policy())
	switch decision.Action {
	case planner.ActionDelete:
		if err := r.adapter.Delete(ctx, (*actual).Meta().ID); err != nil && !errors.Is(err, provider.ErrNotFound) {
			return ctrl.Result{}, err
		}
	case planner.ActionSkipDelete:
	default:
		return ctrl.Result{}, fmt.Errorf("unsupported delete planner action: %s", decision.Action)
	}

	return ctrl.Result{}, r.removeFinalizer(ctx, cr)
}

// patchStatus applies mark to cr and persists only the resulting status diff as a
// merge patch. Unlike Update, a merge patch carries no resourceVersion precondition,
// so a spec change landing while the provider call is in flight does not turn into a
// conflict error.
//
// Reconcile runs on a timer, so most invocations find nothing to change. Skipping the
// API call in that case keeps a steady-state resource from being rewritten once per
// resync interval.
func (r *monitorReconciler[T, D, A]) patchStatus(ctx context.Context, cr T, mark func()) error {
	before := cr.DeepCopyObject().(T)
	patch := client.MergeFrom(before)
	mark()
	// mark only touches the status, so comparing the whole object is equivalent
	// to comparing the status, whose type differs between Kinds.
	if apiequality.Semantic.DeepEqual(before, cr) {
		return nil
	}
	return r.Status().Patch(ctx, cr, patch)
}

func (r *monitorReconciler[T, D, A]) addFinalizer(ctx context.Context, cr T) error {
	return r.patchFinalizers(ctx, cr, func() {
		controllerutil.AddFinalizer(cr, r.adapter.Finalizer())
	})
}

func (r *monitorReconciler[T, D, A]) removeFinalizer(ctx context.Context, cr T) error {
	// A resource that has already vanished carries no finalizer, which is the goal here.
	// The same tolerance must not be granted to addFinalizer: continuing to reconcile a
	// resource that no longer exists would leave a monitor behind in Mackerel.
	return client.IgnoreNotFound(r.patchFinalizers(ctx, cr, func() {
		controllerutil.RemoveFinalizer(cr, r.adapter.Finalizer())
	}))
}

// patchFinalizers persists a finalizer change as a minimal patch instead of sending
// the whole object. The optimistic lock is deliberate: a merge patch replaces
// metadata.finalizers wholesale, so without it a finalizer added concurrently by
// another controller would be dropped.
//
// That lock also means the patch is rejected once the resourceVersion read at the
// beginning of Reconcile has moved on. On the deletion path the provider call sits
// between that read and this write, so the window is wide enough to matter. Conflicts
// are therefore resolved here rather than deferred to the next reconciliation: the
// resource is re-read past the cache, which could otherwise hand back the very version
// that just lost, and the patch is rebuilt on top of the current one. mutate must stay
// idempotent because it is replayed on every attempt.
func (r *monitorReconciler[T, D, A]) patchFinalizers(ctx context.Context, cr T, mutate func()) error {
	var attempted bool
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if attempted {
			if err := r.apiReader().Get(ctx, client.ObjectKeyFromObject(cr), cr); err != nil {
				return err
			}
		}
		attempted = true

		patch := client.MergeFromWithOptions(cr.DeepCopyObject().(T), client.MergeFromWithOptimisticLock{})
		mutate()
		return r.Patch(ctx, cr, patch)
	})
}
