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

// AnomalyDetectionMonitorSpec defines the desired state of AnomalyDetectionMonitor
// +kubebuilder:validation:XValidation:rule="has(self.warningSensitivity) || has(self.criticalSensitivity)",message="at least one of warningSensitivity and criticalSensitivity must be set"
type AnomalyDetectionMonitorSpec struct {
	MonitorSpec `json:",inline"`

	// scopes are the roles, such as "my-service:web", whose hosts are monitored.
	// Mackerel accepts only one anomaly detection monitor per role.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinItems=1
	// +listType=set
	// +kubebuilder:validation:items:Pattern=`^[A-Za-z0-9][A-Za-z0-9_-]*:[A-Za-z0-9][A-Za-z0-9_-]*$`
	Scopes []string `json:"scopes"`
	// warningSensitivity is the sensitivity for a warning alert.
	// +kubebuilder:validation:Enum=insensitive;normal;sensitive
	WarningSensitivity string `json:"warningSensitivity,omitempty"`
	// criticalSensitivity is the sensitivity for a critical alert.
	// +kubebuilder:validation:Enum=insensitive;normal;sensitive
	CriticalSensitivity string `json:"criticalSensitivity,omitempty"`
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=10
	// +kubebuilder:default=3
	MaxCheckAttempts int `json:"maxCheckAttempts,omitempty"`
	// trainingPeriodFrom is the time from which metrics are used for training. It
	// must not be in the future. The value in Mackerel is kept when it is omitted.
	// +kubebuilder:validation:XValidation:rule="self > timestamp('1970-01-01T00:00:00Z')",message="must be after 1970-01-01T00:00:00Z"
	TrainingPeriodFrom *metav1.Time `json:"trainingPeriodFrom,omitempty"`
}

// AnomalyDetectionMonitorStatus defines the observed state of AnomalyDetectionMonitor.
type AnomalyDetectionMonitorStatus struct {
	MonitorStatus `json:",inline"`
}

// AnomalyDetectionMonitor is the Schema for the anomalydetectionmonitors API
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="MonitorID",type=string,JSONPath=`.status.monitorID`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type AnomalyDetectionMonitor struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of AnomalyDetectionMonitor
	// +required
	Spec AnomalyDetectionMonitorSpec `json:"spec"`

	// status defines the observed state of AnomalyDetectionMonitor
	// +optional
	Status AnomalyDetectionMonitorStatus `json:"status,omitzero"`
}

// GetMonitorStatus returns the status fields shared by every monitor Kind.
func (m *AnomalyDetectionMonitor) GetMonitorStatus() *MonitorStatus {
	return &m.Status.MonitorStatus
}

// AnomalyDetectionMonitorList contains a list of AnomalyDetectionMonitor
// +kubebuilder:object:root=true
type AnomalyDetectionMonitorList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []AnomalyDetectionMonitor `json:"items"`
}
