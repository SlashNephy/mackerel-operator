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
	"k8s.io/apimachinery/pkg/api/resource"
)

// MonitorSpec holds the spec fields shared by the monitor Kinds other than
// ExternalMonitor, which predates it.
type MonitorSpec struct {
	// name is the name of the monitor in Mackerel. It defaults to
	// <namespace>/<name> of the resource.
	Name string `json:"name,omitempty"`
	// memo is written only when the monitor is created. After that, the operator
	// keeps the text found in Mackerel and maintains only its ownership marker.
	// +kubebuilder:validation:MaxLength=1900
	Memo string `json:"memo,omitempty"`
	// +kubebuilder:default=false
	IsMute bool `json:"isMute,omitempty"`
	// notificationInterval is the interval in minutes at which a notification is
	// sent again. Notifications are not repeated when it is omitted.
	// +kubebuilder:validation:Minimum=10
	NotificationInterval *int `json:"notificationInterval,omitempty"`
}

// ThresholdSpec holds the condition shared by the Kinds that compare a value
// with thresholds. The rules are stricter than the pattern generated for a
// Quantity, which also accepts values such as "1e1.5" that cannot be parsed. A
// single stored resource with such a value would break the watch of the Kind.
type ThresholdSpec struct {
	// operator compares the observed value, on the left, with the thresholds.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Enum=">";"<"
	Operator string `json:"operator"`
	// warning is the threshold for a warning alert. Quote a decimal value, such
	// as "90.5".
	// +kubebuilder:validation:XValidation:rule="string(self).matches('^[+-]?([0-9]+([.][0-9]*)?|[.][0-9]+)([KMGTPE]i|[numkMGTPE]|[eE][+-]?[0-9]{1,2})?$')",message="must be a number, optionally with a suffix such as k, M, or Gi"
	Warning *resource.Quantity `json:"warning,omitempty"`
	// critical is the threshold for a critical alert. Quote a decimal value, such
	// as "90.5".
	// +kubebuilder:validation:XValidation:rule="string(self).matches('^[+-]?([0-9]+([.][0-9]*)?|[.][0-9]+)([KMGTPE]i|[numkMGTPE]|[eE][+-]?[0-9]{1,2})?$')",message="must be a number, optionally with a suffix such as k, M, or Gi"
	Critical *resource.Quantity `json:"critical,omitempty"`
}

// ScopeSpec limits a monitor to some of the hosts.
type ScopeSpec struct {
	// scopes are the services, such as "my-service", and the roles, such as
	// "my-service:web", whose hosts are monitored. All hosts are monitored when it
	// is omitted. The services and roles have to exist in Mackerel.
	// +listType=set
	// +kubebuilder:validation:items:Pattern=`^[A-Za-z0-9][A-Za-z0-9_-]*(:[A-Za-z0-9][A-Za-z0-9_-]*)?$`
	Scopes []string `json:"scopes,omitempty"`
	// excludeScopes are the services and roles whose hosts are not monitored.
	// +listType=set
	// +kubebuilder:validation:items:Pattern=`^[A-Za-z0-9][A-Za-z0-9_-]*(:[A-Za-z0-9][A-Za-z0-9_-]*)?$`
	ExcludeScopes []string `json:"excludeScopes,omitempty"`
}
