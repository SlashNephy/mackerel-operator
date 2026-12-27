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

// ServiceMetricMonitorSpec defines the desired state of ServiceMetricMonitor
// +kubebuilder:validation:XValidation:rule="has(self.warning) || has(self.critical) || has(self.missingDurationWarning) || has(self.missingDurationCritical)",message="at least one of warning, critical, missingDurationWarning, and missingDurationCritical must be set"
type ServiceMetricMonitorSpec struct {
	MonitorSpec   `json:",inline"`
	ThresholdSpec `json:",inline"`

	// service is the name of a service that exists in Mackerel.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	Service string `json:"service"`
	// metric is the name of the service metric. It cannot be changed later.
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
	// missingDurationWarning is the time in minutes without a new point after
	// which a warning alert is raised.
	// +kubebuilder:validation:Minimum=10
	// +kubebuilder:validation:Maximum=10080
	// +kubebuilder:validation:MultipleOf=10
	MissingDurationWarning *int `json:"missingDurationWarning,omitempty"`
	// missingDurationCritical is the time in minutes without a new point after
	// which a critical alert is raised.
	// +kubebuilder:validation:Minimum=10
	// +kubebuilder:validation:Maximum=10080
	// +kubebuilder:validation:MultipleOf=10
	MissingDurationCritical *int `json:"missingDurationCritical,omitempty"`
}

// ServiceMetricMonitorStatus defines the observed state of ServiceMetricMonitor.
type ServiceMetricMonitorStatus struct {
	MonitorStatus `json:",inline"`
}

// ServiceMetricMonitor is the Schema for the servicemetricmonitors API
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="MonitorID",type=string,JSONPath=`.status.monitorID`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type ServiceMetricMonitor struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of ServiceMetricMonitor
	// +required
	Spec ServiceMetricMonitorSpec `json:"spec"`

	// status defines the observed state of ServiceMetricMonitor
	// +optional
	Status ServiceMetricMonitorStatus `json:"status,omitzero"`
}

// GetMonitorStatus returns the status fields shared by every monitor Kind.
func (m *ServiceMetricMonitor) GetMonitorStatus() *MonitorStatus {
	return &m.Status.MonitorStatus
}

// ServiceMetricMonitorList contains a list of ServiceMetricMonitor
// +kubebuilder:object:root=true
type ServiceMetricMonitorList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []ServiceMetricMonitor `json:"items"`
}
