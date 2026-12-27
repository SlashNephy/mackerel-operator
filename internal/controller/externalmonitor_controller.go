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

	corev1 "k8s.io/api/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	mackerelv1alpha1 "github.com/SlashNephy/mackerel-operator/api/v1alpha1"
	"github.com/SlashNephy/mackerel-operator/internal/monitor"
	"github.com/SlashNephy/mackerel-operator/internal/planner"
	"github.com/SlashNephy/mackerel-operator/internal/provider"
	"github.com/SlashNephy/mackerel-operator/internal/source"
	operatorstatus "github.com/SlashNephy/mackerel-operator/internal/status"
)

const externalMonitorFinalizer = "externalmonitor.mackerel.starry.blue/finalizer"

// ExternalMonitorReconciler reconciles a ExternalMonitor object
type ExternalMonitorReconciler struct {
	ReconcilerOptions
	Provider           provider.ExternalMonitorProvider
	DisableSecretWatch bool
}

var errProviderNil = errors.New("external monitor provider is nil")

// +kubebuilder:rbac:groups=mackerel.starry.blue,resources=externalmonitors,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=mackerel.starry.blue,resources=externalmonitors/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=mackerel.starry.blue,resources=externalmonitors/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch

func (r *ExternalMonitorReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	if r.Provider == nil {
		return ctrl.Result{}, errProviderNil
	}

	reconciler := &monitorReconciler[
		*mackerelv1alpha1.ExternalMonitor,
		monitor.DesiredExternalMonitor,
		monitor.ActualExternalMonitor,
	]{
		ReconcilerOptions: &r.ReconcilerOptions,
		adapter:           &externalMonitorAdapter{reconciler: r},
	}
	return reconciler.Reconcile(ctx, req)
}

// SetupWithManager sets up the controller with the Manager.
func (r *ExternalMonitorReconciler) SetupWithManager(ctx context.Context, mgr ctrl.Manager) error {
	if err := mgr.GetFieldIndexer().IndexField(ctx, &mackerelv1alpha1.ExternalMonitor{}, secretRefIndexKey, func(obj client.Object) []string {
		cr, ok := obj.(*mackerelv1alpha1.ExternalMonitor)
		if !ok {
			return nil
		}
		return secretNamesForExternalMonitor(cr)
	}); err != nil {
		return fmt.Errorf("index external monitors by referenced secret: %w", err)
	}

	b := ctrl.NewControllerManagedBy(mgr).
		For(&mackerelv1alpha1.ExternalMonitor{}).
		Named("externalmonitor")
	if !r.DisableSecretWatch {
		// Cache metadata only; resolve referenced values through APIReader.
		b = b.Watches(&corev1.Secret{}, handler.EnqueueRequestsFromMapFunc(r.externalMonitorsForSecret), builder.OnlyMetadata)
	}
	return b.Complete(r)
}

// externalMonitorsForSecret maps a Secret event to the ExternalMonitors that
// read a header value from it. Secret references are namespace-local, so the
// lookup is scoped to the namespace of the Secret.
func (r *ExternalMonitorReconciler) externalMonitorsForSecret(ctx context.Context, secret client.Object) []ctrl.Request {
	var list mackerelv1alpha1.ExternalMonitorList
	if err := r.List(ctx, &list,
		client.InNamespace(secret.GetNamespace()),
		client.MatchingFields{secretRefIndexKey: secret.GetName()},
	); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to list external monitors referencing a secret",
			"namespace", secret.GetNamespace(), "secret", secret.GetName())
		return nil
	}

	requests := make([]ctrl.Request, 0, len(list.Items))
	for i := range list.Items {
		requests = append(requests, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(&list.Items[i])})
	}
	return requests
}

func (r *ExternalMonitorReconciler) externalMonitorSource(headerValues map[string]string) source.ExternalMonitorSource {
	return source.ExternalMonitorSource{
		OwnerID:      r.ownerID(),
		HashLength:   r.hashLength(),
		HeaderValues: headerValues,
	}
}

// externalMonitorAdapter connects ExternalMonitor to the shared reconcile logic.
type externalMonitorAdapter struct {
	reconciler *ExternalMonitorReconciler
}

var _ monitorAdapter[
	*mackerelv1alpha1.ExternalMonitor,
	monitor.DesiredExternalMonitor,
	monitor.ActualExternalMonitor,
] = new(externalMonitorAdapter)

func (a *externalMonitorAdapter) Label() string { return "external monitor" }

func (a *externalMonitorAdapter) Finalizer() string { return externalMonitorFinalizer }

func (a *externalMonitorAdapter) NewObject() *mackerelv1alpha1.ExternalMonitor {
	return &mackerelv1alpha1.ExternalMonitor{}
}

func (a *externalMonitorAdapter) Desired(ctx context.Context, cr *mackerelv1alpha1.ExternalMonitor) (monitor.DesiredExternalMonitor, error) {
	headerValues, err := a.reconciler.resolveHeaderValues(ctx, cr)
	if err != nil {
		// A missing Secret or key is a user-visible configuration problem, not a
		// transient failure, so the reconciliation stops here instead of writing
		// a monitor without the header. The Secret watch requeues the CR as soon
		// as the reference becomes resolvable.
		if isUnresolvableSecretRef(err) {
			return monitor.DesiredExternalMonitor{}, &inputError{reason: operatorstatus.ReasonSecretNotFound, blocked: true, err: err}
		}
		return monitor.DesiredExternalMonitor{}, &inputError{reason: operatorstatus.ReasonSecretError, err: err}
	}

	return a.reconciler.externalMonitorSource(headerValues).FromExternalMonitor(cr)
}

// DesiredForDeletion leaves HeaderValues nil on purpose: resolving Secrets here
// would turn a Secret deleted before its ExternalMonitor into a monitor orphaned
// in Mackerel, because a failure to build the desired state drops the finalizer.
func (a *externalMonitorAdapter) DesiredForDeletion(cr *mackerelv1alpha1.ExternalMonitor) (monitor.DesiredExternalMonitor, error) {
	return source.ExternalMonitorSource{
		OwnerID:    a.reconciler.ownerID(),
		HashLength: defaultHashLength,
	}.FromExternalMonitor(cr)
}

func (a *externalMonitorAdapter) Plan(desired monitor.DesiredExternalMonitor, actual *monitor.ActualExternalMonitor) planner.Decision {
	return planner.Plan(planner.PlanInput{Desired: desired, Actual: actual})
}

func (a *externalMonitorAdapter) SetStatus(cr *mackerelv1alpha1.ExternalMonitor, synced *monitor.ActualExternalMonitor) {
	cr.Status.URL = synced.URL
}

func (a *externalMonitorAdapter) Get(ctx context.Context, id string) (*monitor.ActualExternalMonitor, error) {
	return a.reconciler.Provider.GetExternalMonitor(ctx, id)
}

func (a *externalMonitorAdapter) List(ctx context.Context) ([]monitor.ActualExternalMonitor, error) {
	return a.reconciler.Provider.ListExternalMonitors(ctx)
}

func (a *externalMonitorAdapter) Create(ctx context.Context, desired monitor.DesiredExternalMonitor, memo string) (*monitor.ActualExternalMonitor, error) {
	return a.reconciler.Provider.CreateExternalMonitor(ctx, desired, memo)
}

func (a *externalMonitorAdapter) Update(ctx context.Context, id string, desired monitor.DesiredExternalMonitor, memo string) (*monitor.ActualExternalMonitor, error) {
	return a.reconciler.Provider.UpdateExternalMonitor(ctx, id, desired, memo)
}

func (a *externalMonitorAdapter) Delete(ctx context.Context, id string) error {
	return a.reconciler.Provider.DeleteExternalMonitor(ctx, id)
}
