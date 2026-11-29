/*
Copyright 2026 The Kubernetes Authors.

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

package store

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	networking "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/tools/cache"
)

// Informer.Run must not return before the event handlers have processed the initial list. The initial sync of
// the configuration starts right after it, so a slow Ingress handler would otherwise leave Ingresses out of the
// first configuration while the pod already reports ready (#12206).
func TestInformerRunWaitsForEventHandlers(t *testing.T) {
	const ingresses = 20
	// The Secret handler takes longer than the fixed 1s pause in Run, so only the wait for it can explain a full count.
	const secrets = 50

	objects := make([]runtime.Object, 0, ingresses+secrets)
	for i := 0; i < ingresses; i++ {
		objects = append(objects, &networking.Ingress{
			ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("ingress-%d", i), Namespace: metav1.NamespaceDefault},
		})
	}
	for i := 0; i < secrets; i++ {
		objects = append(objects, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("secret-%d", i), Namespace: metav1.NamespaceDefault},
		})
	}

	factory := informers.NewSharedInformerFactory(fake.NewSimpleClientset(objects...), 0)
	i := &Informer{
		Ingress:       factory.Networking().V1().Ingresses().Informer(),
		EndpointSlice: factory.Discovery().V1().EndpointSlices().Informer(),
		Service:       factory.Core().V1().Services().Informer(),
		Secret:        factory.Core().V1().Secrets().Informer(),
		ConfigMap:     factory.Core().V1().ConfigMaps().Informer(),
	}

	var processed atomic.Int32
	reg, err := i.Ingress.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc: func(interface{}) {
			time.Sleep(20 * time.Millisecond)
			processed.Add(1)
		},
	})
	if err != nil {
		t.Fatalf("unexpected error adding the event handler: %v", err)
	}
	i.ingressHandlerSynced = reg.HasSynced

	// The Secret handler fills the certificate store that the Ingresses refer to, so the Ingress informer must
	// start only after it has processed every Secret.
	var secretsProcessed, secretsWhenIngressStarted atomic.Int32
	secretsWhenIngressStarted.Store(-1)
	reg, err = i.Secret.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc: func(interface{}) {
			time.Sleep(40 * time.Millisecond)
			secretsProcessed.Add(1)
		},
	})
	if err != nil {
		t.Fatalf("unexpected error adding the event handler: %v", err)
	}
	i.handlersSynced = append(i.handlersSynced, reg.HasSynced)
	if _, err := i.Ingress.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc: func(interface{}) {
			secretsWhenIngressStarted.CompareAndSwap(-1, secretsProcessed.Load())
		},
	}); err != nil {
		t.Fatalf("unexpected error adding the event handler: %v", err)
	}

	stopCh := make(chan struct{})
	defer close(stopCh)
	i.Run(stopCh)

	if got := processed.Load(); got != ingresses {
		t.Errorf("Run returned after the handler processed %d of %d ingresses", got, ingresses)
	}
	if got := secretsWhenIngressStarted.Load(); got != secrets {
		t.Errorf("the Ingress informer started after the handler processed %d of %d secrets", got, secrets)
	}
}
