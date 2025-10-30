/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0
*/

package controller

import (
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	appsv1alpha1 "github.com/csye7125-CloudJourney/openproject-mcp-operator/api/v1alpha1"
)

const (
	defaultContainerName = "mcp-server"
	httpPort             = 8080
	apiKeyEnv            = "OPENPROJECT_API_KEY"
	apiKeySecretField    = "api-key"
)

// childLabels returns the standard labels applied to every resource the operator
// creates for a given OpenProjectMCP CR.
func childLabels(cr *appsv1alpha1.OpenProjectMCP) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":       "openproject-mcp",
		"app.kubernetes.io/instance":   cr.Name,
		"app.kubernetes.io/managed-by": "openproject-mcp-operator",
		"app.kubernetes.io/part-of":    "openproject-mcp",
	}
}

// desiredReplicas returns the spec replica count, defaulting to 1 when unset.
func desiredReplicas(cr *appsv1alpha1.OpenProjectMCP) int32 {
	if cr.Spec.Replicas <= 0 {
		return 1
	}
	return cr.Spec.Replicas
}

// buildServiceAccount returns the SA that the MCP server pods run as.
func buildServiceAccount(cr *appsv1alpha1.OpenProjectMCP) *corev1.ServiceAccount {
	return &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{
			Name:      cr.Name,
			Namespace: cr.Namespace,
			Labels:    childLabels(cr),
		},
	}
}

// buildService returns the ClusterIP Service fronting the MCP server pods.
func buildService(cr *appsv1alpha1.OpenProjectMCP) *corev1.Service {
	labels := childLabels(cr)
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      cr.Name,
			Namespace: cr.Namespace,
			Labels:    labels,
		},
		Spec: corev1.ServiceSpec{
			Selector: labels,
			Type:     corev1.ServiceTypeClusterIP,
			Ports: []corev1.ServicePort{
				{
					Name:       "http",
					Port:       int32(httpPort),
					TargetPort: intstr.FromInt(httpPort),
					Protocol:   corev1.ProtocolTCP,
				},
			},
		},
	}
}

// buildDeployment returns the Deployment running the MCP server image.
func buildDeployment(cr *appsv1alpha1.OpenProjectMCP) *appsv1.Deployment {
	labels := childLabels(cr)
	replicas := desiredReplicas(cr)

	env := []corev1.EnvVar{
		{Name: "OPENPROJECT_URL", Value: cr.Spec.OpenProjectURL},
		{Name: "MCP_TRANSPORT", Value: "http"},
		{
			Name: apiKeyEnv,
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: cr.Spec.OpenProjectAPIKeySecretRef,
					Key:                  apiKeySecretField,
				},
			},
		},
	}
	if cr.Spec.KafkaBootstrap != "" {
		env = append(env, corev1.EnvVar{Name: "KAFKA_BOOTSTRAP", Value: cr.Spec.KafkaBootstrap})
	}

	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      cr.Name,
			Namespace: cr.Namespace,
			Labels:    labels,
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					ServiceAccountName: cr.Name,
					Containers: []corev1.Container{
						{
							Name:  defaultContainerName,
							Image: cr.Spec.Image,
							Ports: []corev1.ContainerPort{
								{Name: "http", ContainerPort: int32(httpPort), Protocol: corev1.ProtocolTCP},
							},
							Env: env,
							ReadinessProbe: &corev1.Probe{
								ProbeHandler: corev1.ProbeHandler{
									HTTPGet: &corev1.HTTPGetAction{
										Path: "/readyz",
										Port: intstr.FromInt(httpPort),
									},
								},
								InitialDelaySeconds: 5,
								PeriodSeconds:       10,
							},
							LivenessProbe: &corev1.Probe{
								ProbeHandler: corev1.ProbeHandler{
									HTTPGet: &corev1.HTTPGetAction{
										Path: "/healthz",
										Port: intstr.FromInt(httpPort),
									},
								},
								InitialDelaySeconds: 15,
								PeriodSeconds:       20,
							},
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("100m"),
									corev1.ResourceMemory: resource.MustParse("128Mi"),
								},
								Limits: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("500m"),
									corev1.ResourceMemory: resource.MustParse("512Mi"),
								},
							},
						},
					},
				},
			},
		},
	}
}
