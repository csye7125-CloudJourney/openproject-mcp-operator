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

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	appsv1alpha1 "github.com/t3ja/openproject-mcp-operator/api/v1alpha1"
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

	if err := r.ensureServiceAccount(ctx, &cr); err != nil {
		log.Error(err, "ensure ServiceAccount")
		return ctrl.Result{}, err
	}
	if err := r.ensureService(ctx, &cr); err != nil {
		log.Error(err, "ensure Service")
		return ctrl.Result{}, err
	}
	if err := r.ensureDeployment(ctx, &cr); err != nil {
		log.Error(err, "ensure Deployment")
		return ctrl.Result{}, err
	}

	log.Info("reconciled", "replicas", desiredReplicas(&cr), "image", cr.Spec.Image)
	return ctrl.Result{}, nil
}

func (r *OpenProjectMCPReconciler) ensureServiceAccount(ctx context.Context, cr *appsv1alpha1.OpenProjectMCP) error {
	sa := buildServiceAccount(cr)
	if err := controllerutil.SetControllerReference(cr, sa, r.Scheme); err != nil {
		return err
	}

	existing := &corev1.ServiceAccount{}
	err := r.Get(ctx, types.NamespacedName{Name: sa.Name, Namespace: sa.Namespace}, existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, sa)
	}
	return err
}

func (r *OpenProjectMCPReconciler) ensureService(ctx context.Context, cr *appsv1alpha1.OpenProjectMCP) error {
	svc := buildService(cr)
	if err := controllerutil.SetControllerReference(cr, svc, r.Scheme); err != nil {
		return err
	}

	existing := &corev1.Service{}
	err := r.Get(ctx, types.NamespacedName{Name: svc.Name, Namespace: svc.Namespace}, existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, svc)
	}
	return err
}

func (r *OpenProjectMCPReconciler) ensureDeployment(ctx context.Context, cr *appsv1alpha1.OpenProjectMCP) error {
	dep := buildDeployment(cr)
	if err := controllerutil.SetControllerReference(cr, dep, r.Scheme); err != nil {
		return err
	}

	existing := &appsv1.Deployment{}
	err := r.Get(ctx, types.NamespacedName{Name: dep.Name, Namespace: dep.Namespace}, existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, dep)
	}
	return err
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
