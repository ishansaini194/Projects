package controller

import (
	"context"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	demov1 "github.com/ishansaini194/custom-operator/api/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// +kubebuilder:rbac:groups=demo.ishan.dev,resources=webapps,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=demo.ishan.dev,resources=webapps/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=demo.ishan.dev,resources=webapps/finalizers,verbs=update
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=services,verbs=get;list;watch;create;update;patch;delete

type WebAppReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *WebAppReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var webapp demov1.WebApp
	if err := r.Get(ctx, req.NamespacedName, &webapp); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	logger.Info("reconciling", "name", webapp.Name)

	labels := map[string]string{"app": webapp.Name}

	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      webapp.Name,
			Namespace: webapp.Namespace,
		},
	}

	if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, dep, func() error {
		dep.Spec.Replicas = &webapp.Spec.Replicas
		dep.Spec.Selector = &metav1.LabelSelector{MatchLabels: labels}
		dep.Spec.Template.Labels = labels
		dep.Spec.Template.Spec.Containers = []corev1.Container{
			{
				Name:  "app",
				Image: webapp.Spec.Image,
				Ports: []corev1.ContainerPort{
					{ContainerPort: webapp.Spec.Port},
				},
			},
		}
		return controllerutil.SetControllerReference(&webapp, dep, r.Scheme)
	}); err != nil {
		return ctrl.Result{}, err
	}

	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      webapp.Name,
			Namespace: webapp.Namespace,
		},
	}

	if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
		svc.Spec.Selector = labels
		svc.Spec.Ports = []corev1.ServicePort{
			{
				Port:       webapp.Spec.Port,
				TargetPort: intstr.FromInt32(webapp.Spec.Port),
			},
		}
		return controllerutil.SetControllerReference(&webapp, svc, r.Scheme)
	}); err != nil {
		return ctrl.Result{}, err
	}

	phase := "Progressing"
	if dep.Status.ReadyReplicas == webapp.Spec.Replicas {
		phase = "Ready"
	}

	if webapp.Status.ReadyReplicas != dep.Status.ReadyReplicas ||
		webapp.Status.Phase != phase {
		webapp.Status.ReadyReplicas = dep.Status.ReadyReplicas
		webapp.Status.Phase = phase

		if err := r.Status().Update(ctx, &webapp); err != nil {
			return ctrl.Result{}, err
		}
	}

	return ctrl.Result{}, nil
}

func (r *WebAppReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&demov1.WebApp{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.Service{}).
		Complete(r)
}
