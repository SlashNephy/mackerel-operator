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

// ConnectivityMonitorSpec defines the desired state of ConnectivityMonitor
type ConnectivityMonitorSpec struct {
	MonitorSpec `json:",inline"`
	ScopeSpec   `json:",inline"`

	// alertStatusOnGone is the status of the alert that is raised when a host stops
	// posting metrics.
	// +kubebuilder:validation:Enum=CRITICAL;WARNING
	// +kubebuilder:default=CRITICAL
	AlertStatusOnGone string `json:"alertStatusOnGone,omitempty"`
}

// ConnectivityMonitorStatus defines the observed state of ConnectivityMonitor.
type ConnectivityMonitorStatus struct {
	MonitorStatus `json:",inline"`
}

// ConnectivityMonitor is the Schema for the connectivitymonitors API
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="MonitorID",type=string,JSONPath=`.status.monitorID`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type ConnectivityMonitor struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of ConnectivityMonitor
	// +required
	Spec ConnectivityMonitorSpec `json:"spec"`

	// status defines the observed state of ConnectivityMonitor
	// +optional
	Status ConnectivityMonitorStatus `json:"status,omitzero"`
}

// GetMonitorStatus returns the status fields shared by every monitor Kind.
func (m *ConnectivityMonitor) GetMonitorStatus() *MonitorStatus {
	return &m.Status.MonitorStatus
}

// ConnectivityMonitorList contains a list of ConnectivityMonitor
// +kubebuilder:object:root=true
type ConnectivityMonitorList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []ConnectivityMonitor `json:"items"`
}
