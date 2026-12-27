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

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// HostMetricMonitorSpec defines the desired state of HostMetricMonitor
// +kubebuilder:validation:XValidation:rule="has(self.warning) || has(self.critical)",message="at least one of warning and critical must be set"
type HostMetricMonitorSpec struct {
	MonitorSpec   `json:",inline"`
	ThresholdSpec `json:",inline"`
	ScopeSpec     `json:",inline"`

	// metric is the name of the host metric, such as "cpu%" or "custom.foo.bar".
	// It cannot be changed later.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="metric cannot be changed, because Mackerel does not allow it; create another resource instead"
	Metric string `json:"metric"`
	// duration is the number of latest points to average.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=10
	Duration int `json:"duration"`
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=10
	// +kubebuilder:default=1
	MaxCheckAttempts int `json:"maxCheckAttempts,omitempty"`
}

// HostMetricMonitorStatus defines the observed state of HostMetricMonitor.
type HostMetricMonitorStatus struct {
	MonitorStatus `json:",inline"`
}

// HostMetricMonitor is the Schema for the hostmetricmonitors API
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="MonitorID",type=string,JSONPath=`.status.monitorID`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type HostMetricMonitor struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of HostMetricMonitor
	// +required
	Spec HostMetricMonitorSpec `json:"spec"`

	// status defines the observed state of HostMetricMonitor
	// +optional
	Status HostMetricMonitorStatus `json:"status,omitzero"`
}

// GetMonitorStatus returns the status fields shared by every monitor Kind.
func (m *HostMetricMonitor) GetMonitorStatus() *MonitorStatus {
	return &m.Status.MonitorStatus
}

// HostMetricMonitorList contains a list of HostMetricMonitor
// +kubebuilder:object:root=true
type HostMetricMonitorList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []HostMetricMonitor `json:"items"`
}
