/*
Copyright 2026.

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
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// OpenProjectMCPSpec defines the desired state of OpenProjectMCP
type OpenProjectMCPSpec struct {
	// Replicas is the number of MCP server pods to run.
	// +kubebuilder:default=1
	// +kubebuilder:validation:Minimum=0
	// +optional
	Replicas int32 `json:"replicas,omitempty"`

	// Image is the full container image reference (repo:tag) for the MCP server.
	// +kubebuilder:validation:MinLength=1
	// +required
	Image string `json:"image"`

	// OpenProjectURL is the base URL of the OpenProject instance the MCP server talks to.
	// +kubebuilder:validation:MinLength=1
	// +required
	OpenProjectURL string `json:"openProjectURL"`

	// OpenProjectAPIKeySecretRef points at a Secret in the same namespace
	// containing a key "api-key" with the OpenProject API token.
	// +required
	OpenProjectAPIKeySecretRef corev1.LocalObjectReference `json:"openProjectAPIKeySecretRef"`

	// KafkaBootstrap is the bootstrap servers string for the Kafka cluster the
	// MCP server publishes webhook events to. Optional - if empty the server
	// runs without the Kafka producer.
	// +optional
	KafkaBootstrap string `json:"kafkaBootstrap,omitempty"`
}

// OpenProjectMCPStatus defines the observed state of OpenProjectMCP.
type OpenProjectMCPStatus struct {
	// Phase is a high-level summary of the resource state.
	// Possible values: Pending, Ready, Failed.
	// +optional
	Phase string `json:"phase,omitempty"`

	// AvailableReplicas is the number of pods reported ready by the underlying Deployment.
	// +optional
	AvailableReplicas int32 `json:"availableReplicas,omitempty"`

	// ObservedGeneration is the .metadata.generation last reconciled by the controller.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Conditions represent the current state of the OpenProjectMCP resource.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=opmcp,categories={apps}
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Replicas",type=integer,JSONPath=`.spec.replicas`
// +kubebuilder:printcolumn:name="Available",type=integer,JSONPath=`.status.availableReplicas`
// +kubebuilder:printcolumn:name="Image",type=string,JSONPath=`.spec.image`,priority=1
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// OpenProjectMCP is the Schema for the openprojectmcps API
type OpenProjectMCP struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of OpenProjectMCP
	// +required
	Spec OpenProjectMCPSpec `json:"spec"`

	// status defines the observed state of OpenProjectMCP
	// +optional
	Status OpenProjectMCPStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// OpenProjectMCPList contains a list of OpenProjectMCP
type OpenProjectMCPList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []OpenProjectMCP `json:"items"`
}

func init() {
	SchemeBuilder.Register(&OpenProjectMCP{}, &OpenProjectMCPList{})
}
