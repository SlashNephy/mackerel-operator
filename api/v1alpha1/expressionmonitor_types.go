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

// ExpressionMonitorSpec defines the desired state of ExpressionMonitor
// +kubebuilder:validation:XValidation:rule="has(self.warning) || has(self.critical)",message="at least one of warning and critical must be set"
type ExpressionMonitorSpec struct {
	MonitorSpec   `json:",inline"`
	ThresholdSpec `json:",inline"`

	// expression is the Mackerel expression to evaluate. It has to produce a single
	// series.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	Expression string `json:"expression"`
	// evaluateBackwardMinutes delays the evaluation by this many minutes, so that
	// late metrics are included.
	// +kubebuilder:validation:Minimum=2
	// +kubebuilder:validation:Maximum=10
	// +kubebuilder:default=2
	EvaluateBackwardMinutes int `json:"evaluateBackwardMinutes,omitempty"`
}

// ExpressionMonitorStatus defines the observed state of ExpressionMonitor.
type ExpressionMonitorStatus struct {
	MonitorStatus `json:",inline"`
}

// ExpressionMonitor is the Schema for the expressionmonitors API
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="MonitorID",type=string,JSONPath=`.status.monitorID`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type ExpressionMonitor struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of ExpressionMonitor
	// +required
	Spec ExpressionMonitorSpec `json:"spec"`

	// status defines the observed state of ExpressionMonitor
	// +optional
	Status ExpressionMonitorStatus `json:"status,omitzero"`
}

// GetMonitorStatus returns the status fields shared by every monitor Kind.
func (m *ExpressionMonitor) GetMonitorStatus() *MonitorStatus {
	return &m.Status.MonitorStatus
}

// ExpressionMonitorList contains a list of ExpressionMonitor
// +kubebuilder:object:root=true
type ExpressionMonitorList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []ExpressionMonitor `json:"items"`
}
