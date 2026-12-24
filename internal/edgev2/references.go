package edgev2

import (
	"fmt"
	"slices"
)

// ResourceReference describes an exact Resource UID reference in an Edge Form 2.0.0 spec.
type ResourceReference struct {
	Path          string
	ResourceUID   string
	AllowedForms  []string
	Immutable     bool
	MutatesTarget bool
}

// ExtractReferences validates spec and extracts all outgoing Resource references
// in deterministic order. All 11 Forms form a strict 3-layer DAG:
// Layer 0 (leaf): KVNamespace, SQLiteDatabase, ObjectBucket, Queue, ActorNamespace, Container
// Layer 1 (compute): Worker -> Layer 0 (and Worker services)
// Layer 2 (routing/triggers/migrations): CustomDomain, QueueConsumer, CronTrigger, SQLiteMigration
func ExtractReferences(formURL string, spec map[string]any) ([]ResourceReference, error) {
	norm, err := NormalizeSpec(formURL, spec)
	if err != nil {
		return nil, err
	}

	refs := []ResourceReference{}
	emit := func(path string, value any, allowedForms []string, immutable, mutatesTarget bool) {
		if value == nil {
			return
		}
		refs = append(refs, ResourceReference{
			Path:          path,
			ResourceUID:   objectValue(value)["resourceUid"].(string),
			AllowedForms:  slices.Clone(allowedForms),
			Immutable:     immutable,
			MutatesTarget: mutatesTarget,
		})
	}

	switch formURL {
	case CustomDomainURL:
		emit("target", norm["target"], []string{WorkerURL, ContainerURL}, false, false)
	case SQLiteMigrationURL:
		emit("database", norm["database"], []string{SQLiteDatabaseURL}, true, true)
	case QueueConsumerURL:
		emit("queue", norm["queue"], []string{QueueURL}, true, true)
		emit("worker", norm["worker"], []string{WorkerURL}, true, false)
		emit("deadLetterQueue", norm["deadLetterQueue"], []string{QueueURL}, false, true)
	case CronTriggerURL:
		emit("worker", norm["worker"], []string{WorkerURL}, true, false)
	case WorkerURL:
		if bindings := objectValue(norm["bindings"]); bindings != nil {
			for _, cat := range workerBindingCategories {
				catMap := objectValue(bindings[cat.field])
				if len(catMap) == 0 {
					continue
				}
				keys := make([]string, 0, len(catMap))
				for k := range catMap {
					keys = append(keys, k)
				}
				slices.Sort(keys)
				for _, k := range keys {
					emit(
						fmt.Sprintf("bindings.%s.%s", cat.field, k),
						catMap[k],
						cat.allowedForms,
						false,
						cat.mutatesTarget,
					)
				}
			}
		}
	}

	return refs, nil
}
