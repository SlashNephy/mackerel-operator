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
	mackerelv1alpha1 "github.com/SlashNephy/mackerel-operator/api/v1alpha1"
	"github.com/SlashNephy/mackerel-operator/internal/monitor"
	"github.com/SlashNephy/mackerel-operator/internal/provider"
	"github.com/SlashNephy/mackerel-operator/internal/source"
)

// +kubebuilder:rbac:groups=mackerel.starry.blue,resources=hostmetricmonitors,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=mackerel.starry.blue,resources=hostmetricmonitors/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=mackerel.starry.blue,resources=hostmetricmonitors/finalizers,verbs=update

// NewHostMetricMonitorReconciler returns the reconciler of HostMetricMonitor.
func NewHostMetricMonitorReconciler(
	options ReconcilerOptions, monitors provider.MonitorProvider[monitor.HostMetricSettings],
) *SettingsReconciler[*mackerelv1alpha1.HostMetricMonitor, monitor.HostMetricSettings] {
	return newSettingsReconciler(options, settingsAdapter[*mackerelv1alpha1.HostMetricMonitor, monitor.HostMetricSettings]{
		kind:      "hostmetricmonitor",
		label:     "host metric monitor",
		newObject: func() *mackerelv1alpha1.HostMetricMonitor { return &mackerelv1alpha1.HostMetricMonitor{} },
		settings:  source.HostMetricSettings,
		memo:      func(cr *mackerelv1alpha1.HostMetricMonitor) string { return cr.Spec.Memo },
		provider:  monitors,
	})
}
