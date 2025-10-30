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

package controller

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	appsv1alpha1 "github.com/csye7125-CloudJourney/openproject-mcp-operator/api/v1alpha1"
)

// Phase constants describe the high-level state of an OpenProjectMCP CR.
const (
	PhasePending = "Pending"
	PhaseReady   = "Ready"
	PhaseFailed  = "Failed"

	// ConditionAvailable signals that the Deployment is fully rolled out.
	ConditionAvailable = "Available"
	// ConditionProgressing signals that work is in flight.
	ConditionProgressing = "Progressing"
)

// OpenProjectMCPReconciler reconciles a OpenProjectMCP object
type OpenProjectMCPReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=apps.csye7125.cloud,resources=openprojectmcps,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps.csye7125.cloud,resources=openprojectmcps/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=apps.csye7125.cloud,resources=openprojectmcps/finalizers,verbs=update
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=services;serviceaccounts,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch

// Reconcile drives the OpenProjectMCP custom resource toward its desired state.
// Creates / updates a Deployment, Service and ServiceAccount per CR. Each
// child resource carries an ownerReference back to the CR so deletion cascades.
func (r *OpenProjectMCPReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx).WithValues("openprojectmcp", req.NamespacedName)

	var cr appsv1alpha1.OpenProjectMCP
	if err := r.Get(ctx, req.NamespacedName, &cr); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		log.Error(err, "failed to fetch OpenProjectMCP")
		return ctrl.Result{}, err
	}

	// Validate that the referenced API key secret exists before we spin
	// pods that would crashloop without it.
	if err := r.checkAPIKeySecret(ctx, &cr); err != nil {
		return r.fail(ctx, &cr, fmt.Errorf("api key secret: %w", err))
	}

	if err := r.ensureServiceAccount(ctx, &cr); err != nil {
		return r.fail(ctx, &cr, fmt.Errorf("ensure ServiceAccount: %w", err))
	}
	if err := r.ensureService(ctx, &cr); err != nil {
		return r.fail(ctx, &cr, fmt.Errorf("ensure Service: %w", err))
	}
	dep, err := r.ensureDeployment(ctx, &cr)
	if err != nil {
		return r.fail(ctx, &cr, fmt.Errorf("ensure Deployment: %w", err))
	}

	// Status. Mark Ready if the Deployment has reached desired replicas,
	// otherwise Pending while the rollout is in progress.
	cr.Status.ObservedGeneration = cr.Generation
	cr.Status.AvailableReplicas = dep.Status.AvailableReplicas

	if dep.Status.AvailableReplicas >= desiredReplicas(&cr) && dep.Status.AvailableReplicas > 0 {
		cr.Status.Phase = PhaseReady
		meta.SetStatusCondition(&cr.Status.Conditions, metav1.Condition{
			Type:    ConditionAvailable,
			Status:  metav1.ConditionTrue,
			Reason:  "DeploymentAvailable",
			Message: fmt.Sprintf("%d/%d replicas ready", dep.Status.AvailableReplicas, desiredReplicas(&cr)),
		})
		meta.SetStatusCondition(&cr.Status.Conditions, metav1.Condition{
			Type:    ConditionProgressing,
			Status:  metav1.ConditionFalse,
			Reason:  "RolloutComplete",
			Message: "rollout complete",
		})
	} else {
		cr.Status.Phase = PhasePending
		meta.SetStatusCondition(&cr.Status.Conditions, metav1.Condition{
			Type:    ConditionAvailable,
			Status:  metav1.ConditionFalse,
			Reason:  "DeploymentNotReady",
			Message: fmt.Sprintf("%d/%d replicas ready", dep.Status.AvailableReplicas, desiredReplicas(&cr)),
		})
		meta.SetStatusCondition(&cr.Status.Conditions, metav1.Condition{
			Type:    ConditionProgressing,
			Status:  metav1.ConditionTrue,
			Reason:  "RolloutInProgress",
			Message: "waiting for Deployment to become available",
		})
	}

	if err := r.Status().Update(ctx, &cr); err != nil {
		log.Error(err, "failed to update status")
		return ctrl.Result{}, err
	}

	log.Info("reconciled", "phase", cr.Status.Phase, "available", cr.Status.AvailableReplicas)
	return ctrl.Result{}, nil
}

// fail flips the CR into PhaseFailed, records the error on the Available
// condition, and returns the error so controller-runtime requeues with backoff.
func (r *OpenProjectMCPReconciler) fail(ctx context.Context, cr *appsv1alpha1.OpenProjectMCP, cause error) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Error(cause, "reconcile failed")

	cr.Status.Phase = PhaseFailed
	cr.Status.ObservedGeneration = cr.Generation
	meta.SetStatusCondition(&cr.Status.Conditions, metav1.Condition{
		Type:    ConditionAvailable,
		Status:  metav1.ConditionFalse,
		Reason:  "ReconcileError",
		Message: cause.Error(),
	})

	if updErr := r.Status().Update(ctx, cr); updErr != nil {
		log.Error(updErr, "failed to update status after reconcile error")
	}
	return ctrl.Result{}, cause
}

// checkAPIKeySecret verifies the Secret referenced by Spec.OpenProjectAPIKeySecretRef
// exists in the CR's namespace and contains the expected api-key field.
func (r *OpenProjectMCPReconciler) checkAPIKeySecret(ctx context.Context, cr *appsv1alpha1.OpenProjectMCP) error {
	name := cr.Spec.OpenProjectAPIKeySecretRef.Name
	if name == "" {
		return fmt.Errorf("spec.openProjectAPIKeySecretRef.name is empty")
	}

	secret := &corev1.Secret{}
	err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: cr.Namespace}, secret)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return fmt.Errorf("secret %q not found in namespace %q", name, cr.Namespace)
		}
		return err
	}
	if _, ok := secret.Data[apiKeySecretField]; !ok {
		return fmt.Errorf("secret %q missing required key %q", name, apiKeySecretField)
	}
	return nil
}

func (r *OpenProjectMCPReconciler) ensureServiceAccount(ctx context.Context, cr *appsv1alpha1.OpenProjectMCP) error {
	desired := buildServiceAccount(cr)
	sa := &corev1.ServiceAccount{}
	sa.Name = desired.Name
	sa.Namespace = desired.Namespace

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, sa, func() error {
		sa.Labels = desired.Labels
		return controllerutil.SetControllerReference(cr, sa, r.Scheme)
	})
	return err
}

func (r *OpenProjectMCPReconciler) ensureService(ctx context.Context, cr *appsv1alpha1.OpenProjectMCP) error {
	desired := buildService(cr)
	svc := &corev1.Service{}
	svc.Name = desired.Name
	svc.Namespace = desired.Namespace

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
		svc.Labels = desired.Labels
		// Preserve ClusterIP across updates (immutable field).
		clusterIP := svc.Spec.ClusterIP
		svc.Spec.Selector = desired.Spec.Selector
		svc.Spec.Type = desired.Spec.Type
		svc.Spec.Ports = desired.Spec.Ports
		if clusterIP != "" {
			svc.Spec.ClusterIP = clusterIP
		}
		return controllerutil.SetControllerReference(cr, svc, r.Scheme)
	})
	return err
}

func (r *OpenProjectMCPReconciler) ensureDeployment(ctx context.Context, cr *appsv1alpha1.OpenProjectMCP) (*appsv1.Deployment, error) {
	desired := buildDeployment(cr)
	dep := &appsv1.Deployment{}
	dep.Name = desired.Name
	dep.Namespace = desired.Namespace

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, dep, func() error {
		dep.Labels = desired.Labels
		dep.Spec.Replicas = desired.Spec.Replicas
		// The Deployment selector is immutable post-create, leave it alone if set.
		if dep.Spec.Selector == nil {
			dep.Spec.Selector = desired.Spec.Selector
		}
		dep.Spec.Template = desired.Spec.Template
		return controllerutil.SetControllerReference(cr, dep, r.Scheme)
	})
	if err != nil {
		return nil, err
	}
	// Re-fetch to get the latest .Status from the API server.
	got := &appsv1.Deployment{}
	if gerr := r.Get(ctx, types.NamespacedName{Name: dep.Name, Namespace: dep.Namespace}, got); gerr != nil {
		return nil, gerr
	}
	return got, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *OpenProjectMCPReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&appsv1alpha1.OpenProjectMCP{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.Service{}).
		Owns(&corev1.ServiceAccount{}).
		Named("openprojectmcp").
		Complete(r)
}
