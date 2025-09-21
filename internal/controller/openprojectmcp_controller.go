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

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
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

// Reconcile drives the OpenProjectMCP custom resource toward its desired state.
// First pass: just fetch the CR and log. Real Deployment/Service/SA work
// comes in follow-up commits.
func (r *OpenProjectMCPReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx).WithValues("openprojectmcp", req.NamespacedName)

	var cr appsv1alpha1.OpenProjectMCP
	if err := r.Get(ctx, req.NamespacedName, &cr); err != nil {
		if apierrors.IsNotFound(err) {
			log.Info("resource not found, probably deleted - nothing to do")
			return ctrl.Result{}, nil
		}
		log.Error(err, "failed to fetch OpenProjectMCP")
		return ctrl.Result{}, err
	}

	log.Info("reconciling",
		"replicas", cr.Spec.Replicas,
		"image", cr.Spec.Image,
		"openProjectURL", cr.Spec.OpenProjectURL,
		"kafkaBootstrap", cr.Spec.KafkaBootstrap,
	)

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *OpenProjectMCPReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&appsv1alpha1.OpenProjectMCP{}).
		Named("openprojectmcp").
		Complete(r)
}
