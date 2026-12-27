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
	"fmt"

	"k8s.io/apimachinery/pkg/api/meta"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"

	"github.com/SlashNephy/mackerel-operator/internal/monitor"
	"github.com/SlashNephy/mackerel-operator/internal/planner"
	"github.com/SlashNephy/mackerel-operator/internal/provider"
	"github.com/SlashNephy/mackerel-operator/internal/source"
)

// SettingsReconciler reconciles a Kind whose desired state only depends on its
// spec. It is the reconciler of every Kind except ExternalMonitor, which also
// reads Secrets.
type SettingsReconciler[T monitorObject, S monitor.Settings[S]] struct {
	ReconcilerOptions
	adapter *settingsAdapter[T, S]
}

func newSettingsReconciler[T monitorObject, S monitor.Settings[S]](options ReconcilerOptions, adapter settingsAdapter[T, S]) *SettingsReconciler[T, S] {
	r := &SettingsReconciler[T, S]{ReconcilerOptions: options, adapter: &adapter}
	r.adapter.options = &r.ReconcilerOptions
	return r
}

func (r *SettingsReconciler[T, S]) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	reconciler := &monitorReconciler[T, monitor.DesiredMonitor[S], monitor.LiveMonitor[S]]{
		ReconcilerOptions: &r.ReconcilerOptions,
		adapter:           r.adapter,
	}
	return reconciler.Reconcile(ctx, req)
}

// SetupWithManager registers the controller, unless the CRD is not installed.
// Helm does not install new CRDs on upgrade, and watching a missing Kind would
// stop the whole manager, including the controllers of the installed Kinds.
func (r *SettingsReconciler[T, S]) SetupWithManager(mgr ctrl.Manager) error {
	object := r.adapter.newObject()
	gvk, err := apiutil.GVKForObject(object, mgr.GetScheme())
	if err != nil {
		return fmt.Errorf("find the kind of %s: %w", r.adapter.kind, err)
	}
	if _, err := mgr.GetRESTMapper().RESTMapping(gvk.GroupKind(), gvk.Version); err != nil {
		if meta.IsNoMatchError(err) {
			mgr.GetLogger().Info("The CRD is not installed, so the controller is disabled. Install the CRD and restart the operator to enable it", "kind", gvk.Kind)
			return nil
		}
		return fmt.Errorf("look up the resource of %s: %w", gvk.Kind, err)
	}

	return ctrl.NewControllerManagedBy(mgr).
		For(object).
		Named(r.adapter.kind).
		Complete(r)
}

// settingsAdapter connects a Kind to the shared reconcile logic by means of its
// settings.
type settingsAdapter[T monitorObject, S monitor.Settings[S]] struct {
	// kind is the lowercase name of the Kind.
	kind string
	// label names the monitor type in messages, such as "query monitor".
	label     string
	newObject func() T
	// settings converts the spec, and memo returns its memo.
	settings func(cr T) (S, error)
	memo     func(cr T) string
	provider provider.MonitorProvider[S]
	options  *ReconcilerOptions
}

func (a *settingsAdapter[T, S]) Label() string { return a.label }

func (a *settingsAdapter[T, S]) Finalizer() string {
	return a.kind + ".mackerel.starry.blue/finalizer"
}

func (a *settingsAdapter[T, S]) NewObject() T { return a.newObject() }

func (a *settingsAdapter[T, S]) Desired(_ context.Context, cr T) (monitor.DesiredMonitor[S], error) {
	return a.DesiredForDeletion(cr)
}

func (a *settingsAdapter[T, S]) DesiredForDeletion(cr T) (monitor.DesiredMonitor[S], error) {
	settings, err := a.settings(cr)
	if err != nil {
		return monitor.DesiredMonitor[S]{}, err
	}

	return source.BuildDesired(source.MonitorSource{
		OwnerID:    a.options.ownerID(),
		HashLength: a.options.hashLength(),
	}, a.kind, cr, a.memo(cr), settings)
}

func (a *settingsAdapter[T, S]) Plan(desired monitor.DesiredMonitor[S], actual *monitor.LiveMonitor[S]) planner.Decision {
	return planner.PlanSettings(desired, actual)
}

// SetStatus does nothing, because these Kinds only have the shared status.
func (a *settingsAdapter[T, S]) SetStatus(T, *monitor.LiveMonitor[S]) {}

func (a *settingsAdapter[T, S]) Get(ctx context.Context, id string) (*monitor.LiveMonitor[S], error) {
	return a.provider.Get(ctx, id)
}

func (a *settingsAdapter[T, S]) List(ctx context.Context) ([]monitor.LiveMonitor[S], error) {
	return a.provider.List(ctx)
}

func (a *settingsAdapter[T, S]) Create(ctx context.Context, desired monitor.DesiredMonitor[S], memo string) (*monitor.LiveMonitor[S], error) {
	return a.provider.Create(ctx, desired.Settings, memo)
}

func (a *settingsAdapter[T, S]) Update(ctx context.Context, id string, desired monitor.DesiredMonitor[S], memo string) (*monitor.LiveMonitor[S], error) {
	return a.provider.Update(ctx, id, desired.Settings, memo)
}

func (a *settingsAdapter[T, S]) Delete(ctx context.Context, id string) error {
	return a.provider.Delete(ctx, id)
}
